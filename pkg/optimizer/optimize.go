package optimizer

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/optimizer/sysfile"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/util"
	"golang.org/x/sync/errgroup"
)

// Optimize optimizes files under the given path.
func (o *Optimizer) Optimize() error {
	o.logger.Info("Aggregating file hashes")
	if err := o.buildFileHashMap(); err != nil {
		return fmt.Errorf("failed to build file hash map: %w", err)
	}

	o.logger.Info("Applying file links")
	if err := o.applyLinks(); err != nil {
		return fmt.Errorf("failed to apply links: %w", err)
	}

	dataFilePath := o.GetDataFilePath()

	o.logger.Info("Writing data file", "path", dataFilePath)

	if err := o.data.WriteToPath(dataFilePath); err != nil {
		return fmt.Errorf("failed to write data file to %s: %w", dataFilePath, err)
	}

	o.logger.Info("Validating results")

	if err := o.validateLinks(); err != nil {
		return fmt.Errorf("failed to validate file links: %w", err)
	}

	return nil
}

// buildFileHashMap builds a mapping between shared file hashes and their corresponding files.
func (o *Optimizer) buildFileHashMap() error {
	aggregateHashGroup := errgroup.Group{}
	aggregateHashGroup.SetLimit(o.parallelLimit)

	err := filepath.WalkDir(
		o.targetPath,
		func(filePath string, d fs.DirEntry, err error) error {
			relPath, err := filepath.Rel(o.targetPath, filePath)
			if err != nil {
				return fmt.Errorf("failed to get relative path of %s: %w", filePath, err)
			}

			// Ignore if this is a directory
			if d.IsDir() {
				return nil
			}

			if relPath == DataFileName {
				return nil
			}

			fileInfo, err := d.Info()
			if err != nil {
				return fmt.Errorf("failed to get file info: %w", err)
			}

			// Skip symlinks
			if fileInfo.Mode()&fs.ModeSymlink != 0 {
				return nil
			}

			// Exclude files that don't match the include patterns, if configured
			if o.includePatterns != nil && len(o.includePatterns) > 0 && !util.AtLeastOneMatch(o.includePatterns, relPath) {
				return nil
			}

			// Exclude files that match a pattern in the exclude patterns
			if util.AtLeastOneMatch(o.excludePatterns, relPath) {
				return nil
			}

			if !o.noCache {
				// Use the cached hash if possible
				o.data.FileCacheLock.RLock()
				cacheEntry, ok := o.data.FileCache[relPath]
				o.data.FileCacheLock.RUnlock()

				if ok && cacheEntry.MatchesFileInfo(fileInfo) {
					// This file probably hasn't changed; use the cached hash
					hash, err := FileHashFromString(cacheEntry.Hash)
					if err != nil {
						return fmt.Errorf("failed to get raw hash from string: %w", err)
					}

					o.data.RegisterSharedFile(hash, relPath)

					return nil
				}
			}

			// Hash all files and store them in data
			aggregateHashGroup.Go(func() error {
				o.logger.Debug("Hashing file", "file", filePath)

				file, err := os.Open(filePath)
				if err != nil {
					return fmt.Errorf("failed to open file for hashing: %w", err)
				}

				defer file.Close()

				hasher := sha256.New()

				if _, err := io.Copy(hasher, file); err != nil {
					return fmt.Errorf("failed to write file to sha256 hasher: %w", err)
				}

				hash := FileHash(hasher.Sum(nil))

				o.data.RegisterSharedFile(hash, relPath)

				if !o.noCache {
					// Register this file the cache
					o.data.FileCacheLock.Lock()
					o.data.FileCache[relPath] = fileCacheEntry{
						Hash:    hash.String(),
						Size:    fileInfo.Size(),
						Updated: fileInfo.ModTime(),
					}
					o.data.FileCacheLock.Unlock()
				}

				return nil
			})

			return nil
		},
	)
	if err != nil {
		return fmt.Errorf("failed to aggregate shared file hashes: %w", err)
	}

	if err := aggregateHashGroup.Wait(); err != nil {
		return fmt.Errorf("failed to wait for hash aggregation: %w", err)
	}

	// Purge any unnecessary shared files
	o.data.TidySharedFiles()

	return nil
}

// applyLinks populates the shared directory with all shared files and replaces the target files
// with their symlinks.
func (o *Optimizer) applyLinks() error {
	var linkerGroup errgroup.Group
	linkerGroup.SetLimit(o.parallelLimit)

	o.data.SharedFilesLock.RLock()

	// Create the shared files and link references
	for hash, filePaths := range o.data.SharedFiles {
		// This shouldn't happen, but just in case
		if len(filePaths) < 2 {
			continue
		}

		// Shadow to prevent values from changing before goroutine executes.
		// THis should be fixed in newer Go versions
		hash, filePaths := hash, filePaths

		linkerGroup.Go(func() error {
			hashString := hash.String()

			o.logger.Debug(
				"Handling shared file",
				"hash", hashString,
				"files", filePaths,
			)

			// The reference file is arbitrarily picked to be the first file in the iterator
			referenceFile, remainingFilesIter := util.IterFirst(
				util.IterMap(slices.Values(filePaths), o.relativeToTarget),
			)

			// Link divergent files
			divergentFileIter, err := sysfile.GetDivergentFiles(referenceFile, remainingFilesIter)
			if err != nil {
				return fmt.Errorf("failed to get divergent files")
			}

			for targetFile, err := range divergentFileIter {
				if err != nil {
					return fmt.Errorf("failed to check file divergence: %w", err)
				}

				o.logger.Debug(
					"Linking divergent file",
					"file", targetFile,
					"hash", hashString,
				)

				if err := os.Remove(targetFile); err != nil && !errors.Is(err, os.ErrNotExist) {
					return fmt.Errorf("failed to remove file %s: %w", targetFile, err)
				}

				if err := os.Link(referenceFile, targetFile); err != nil {
					return fmt.Errorf("failed to create link %s -> %s: %w", referenceFile, targetFile, err)
				}

				if !o.noCache {
					o.logger.Debug(
						"Caching file after link",
						"hash", hashString,
						"file", targetFile,
					)

					targetFileRel, err := filepath.Rel(o.targetPath, targetFile)
					if err != nil {
						return fmt.Errorf("failed to get %s relative to %s: %w", o.targetPath, targetFile, err)
					}

					targetFileInfo, err := os.Stat(targetFile)
					if err != nil {
						return fmt.Errorf("failed to stat %s: %w", targetFile, err)
					}

					o.data.FileCacheLock.Lock()
					o.data.FileCache[targetFileRel] = fileCacheEntry{
						Hash:    hashString,
						Size:    targetFileInfo.Size(),
						Updated: targetFileInfo.ModTime(),
					}
					o.data.FileCacheLock.Unlock()
					o.logger.Debug("DONE")
				}
			}

			return nil
		})
	}

	if err := linkerGroup.Wait(); err != nil {
		return fmt.Errorf("failed to wait for files to link: %w", err)
	}

	o.data.SharedFilesLock.RUnlock()

	return nil
}

// validateLinks ensures that all shared file links are correctly pointed
// at the appropriate underlying file IDs.
func (o *Optimizer) validateLinks() error {
	o.data.SharedFilesLock.RLock()

	for hash, filePaths := range o.data.SharedFiles {
		o.logger.Debug(
			"Validating linked filePaths",
			"hash", hash.String(),
			"filePaths", filePaths,
		)

		// The reference file is arbitrarily picked to be the first file in the iterator
		referenceFile, remainingFilesIter := util.IterFirst(
			util.IterMap(slices.Values(filePaths), o.relativeToTarget),
		)

		// Link divergent files
		divergentFileIter, err := sysfile.GetDivergentFiles(referenceFile, remainingFilesIter)
		if err != nil {
			return fmt.Errorf("failed to get divergent files")
		}

		for _, err := range divergentFileIter {
			if err != nil {
				return fmt.Errorf("failed to check file divergence: %w", err)
			}

			return fmt.Errorf("got divergent file paths: %s", strings.Join(filePaths, ", "))
		}
	}

	o.data.SharedFilesLock.RUnlock()

	return nil
}
