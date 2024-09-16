package optimizer

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/optimizer/sysfile"

	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/util"

	"golang.org/x/sync/errgroup"
)

// Optimize optimizes files under the given path.
func (o *Optimizer) Optimize() error {
	sharedPath := o.GetSharedPath()

	o.logger.Info("Creating shared file path", "path", sharedPath)

	if err := os.MkdirAll(sharedPath, 0o700); err != nil {
		return fmt.Errorf("failed to create path %s: %w", sharedPath, err)
	}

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

			// Ignore all files under the shared directory
			if d.IsDir() && filePath == filepath.Join(o.targetPath, o.sharedDirectory) {
				return filepath.SkipDir
			}

			// Ignore if this is a directory
			if d.IsDir() {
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

				if ok && cacheEntry.Updated.Equal(fileInfo.ModTime()) {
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
					o.data.FileCacheLock.RLock()
					o.data.FileCache[relPath] = fileCacheEntry{
						Updated: fileInfo.ModTime(),
						Hash:    hash.String(),
					}
					o.data.FileCacheLock.RUnlock()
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
	sharedPath := filepath.Join(o.targetPath, o.sharedDirectory)

	var linkerGroup errgroup.Group
	linkerGroup.SetLimit(o.parallelLimit)

	o.data.SharedFilesLock.RLock()

	// Create the shared files and link references
	for hash, filePaths := range o.data.SharedFiles {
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

			if len(filePaths) < 1 {
				return fmt.Errorf("expected a non-zero number of file paths for hash %s", hash)
			}

			sharedFilePath := filepath.Join(sharedPath, hash.GetSharedFilePath())

			// Create the hash's shared directory if it doesn't already exist
			if err := os.MkdirAll(filepath.Dir(sharedFilePath), 0o700); err != nil {
				return fmt.Errorf("failed to create shared path: %w", err)
			}

			filePathsRel := make([]string, len(filePaths))
			for i, filePath := range filePaths {
				filePathsRel[i] = filepath.Join(o.targetPath, filePath)
			}

			// Link from the first file to the shared file path.
			// This has the same effect as a copy since we're using hard links.
			if _, err := os.Stat(sharedFilePath); os.IsNotExist(err) {
				o.logger.Debug(
					"Indexing shared file",
					"hash", hashString,
					"from", filePathsRel[0],
					"to", sharedFilePath,
				)

				if err := os.Link(filePathsRel[0], sharedFilePath); err != nil {
					return fmt.Errorf("failed to move source file to shared file: %w", err)
				}
			}

			divergentFiles, err := sysfile.GetDivergentFiles(sharedFilePath, filePathsRel...)
			if err != nil {
				return fmt.Errorf("failed to get divergent files: %w", err)
			}

			for _, targetFile := range divergentFiles {
				o.logger.Debug(
					"Linking divergent file",
					"file", targetFile,
					"hash", hashString,
				)

				if err := os.Remove(targetFile); err != nil && !errors.Is(err, os.ErrNotExist) {
					return fmt.Errorf("failed to remove file %s: %w", targetFile, err)
				}

				if err := os.Link(sharedFilePath, targetFile); err != nil {
					return fmt.Errorf("failed to create link %s -> %s: %w", sharedFilePath, targetFile, err)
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

					o.data.FileCacheLock.RLock()
					o.data.FileCache[targetFileRel] = fileCacheEntry{
						Updated: targetFileInfo.ModTime(),
						Hash:    hashString,
					}
					o.data.FileCacheLock.RUnlock()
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

	for hash, files := range o.data.SharedFiles {
		sharedFile := filepath.Join(o.targetPath, o.sharedDirectory, hash.GetSharedFilePath())

		linkedFiles := make([]string, len(files))
		for i, file := range files {
			linkedFiles[i] = filepath.Join(o.targetPath, file)
		}

		o.logger.Debug(
			"Validating linked files",
			"hash", hash.String(),
			"files", linkedFiles,
		)

		divergentFiles, err := sysfile.GetDivergentFiles(sharedFile, linkedFiles...)
		if err != nil {
			return fmt.Errorf("failed to get divergent files: %w", err)
		}

		if len(divergentFiles) > 0 {
			return fmt.Errorf("got divergent files: %s", strings.Join(divergentFiles, ", "))
		}
	}

	o.data.SharedFilesLock.RUnlock()

	return nil
}
