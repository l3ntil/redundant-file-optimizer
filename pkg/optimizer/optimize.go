package optimizer

import (
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/util"

	"golang.org/x/sync/errgroup"
)

// Optimize optimizes files under the given path.
func (o *Optimizer) Optimize() error {
	if err := o.buildFileHashMap(); err != nil {
		return fmt.Errorf("failed to build file hash map: %w", err)
	}

	if err := o.applyLinks(); err != nil {
		return fmt.Errorf("failed to apply links: %w", err)
	}

	dataFilePath := o.getDataFilePath()

	if err := o.data.WriteToPath(dataFilePath); err != nil {
		return fmt.Errorf("failed to write data file to %s: %w", dataFilePath, err)
	}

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

			// Hash all files and store them in data
			aggregateHashGroup.Go(func() error {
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

				o.data.SharedFilesLock.Lock()
				defer o.data.SharedFilesLock.Unlock()

				if _, ok := o.data.SharedFiles[hash]; !ok {
					o.data.SharedFiles[hash] = make([]string, 0, 1)
				}

				// TODO: Implement a set type to make this more efficient
				if slices.Contains(o.data.SharedFiles[hash], relPath) {
					return nil
				}

				o.data.SharedFiles[hash] = append(o.data.SharedFiles[hash], relPath)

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

	// createSharedFile creates a new shared file at the given sharedFilePath
	// with the contents of the given sourceFilePath.
	createSharedFile := func(sharedFilePath, sourceFilePath string) error {
		// TODO: Respect permissions of source file
		sourceFile, err := os.Open(sourceFilePath)
		if err != nil {
			return fmt.Errorf("failed to open source file: %w", err)
		}

		defer sourceFile.Close()

		sharedFile, err := os.Create(sharedFilePath)
		if err != nil {
			return fmt.Errorf("failed to create shared file: %w", err)
		}

		defer sharedFile.Close()

		if _, err := io.Copy(sharedFile, sourceFile); err != nil {
			return fmt.Errorf("failed to copy from source file to shared file: %w", err)
		}

		return nil
	}

	o.data.SharedFilesLock.RLock()

	// Create the shared files and link references
	// TODO: Create links concurrently
	for hash, filePaths := range o.data.SharedFiles {
		slog.Debug(
			"Linking shared file",
			"hash", hash.String(),
			"files", filePaths,
		)

		if len(filePaths) < 1 {
			return fmt.Errorf("expected a non-zero number of file paths for hash %s", hash)
		}

		sharedFilePath := filepath.Join(sharedPath, hash.GetSharedFilePath())

		// Create the hash's shared directory if it doesn't already exist
		if err := os.MkdirAll(filepath.Dir(sharedFilePath), 0o777); err != nil {
			return fmt.Errorf("failed to create shared path: %w", err)
		}

		// We only want to create the shared file if it doesn't already exist.
		// This prevents cyclic links.
		if _, err := os.Stat(sharedFilePath); os.IsNotExist(err) {
			if err := createSharedFile(sharedFilePath, filepath.Join(o.targetPath, filePaths[0])); err != nil {
				return fmt.Errorf("failed to create shared file: %w", err)
			}
		}

		filePathsRel := make([]string, len(filePaths))
		for i, filePath := range filePaths {
			filePathsRel[i] = filepath.Join(o.targetPath, filePath)
		}

		divergentFiles, err := getDivergentFiles(sharedFilePath, filePathsRel...)
		if err != nil {
			return fmt.Errorf("failed to get divergent files: %w", err)
		}

		for _, targetFile := range divergentFiles {
			// TODO: Prevent potential data loss case here
			if err := os.Remove(targetFile); err != nil {
				return fmt.Errorf("failed to remove file %s: %w", targetFile, err)
			}

			if err := os.Link(sharedFilePath, targetFile); err != nil {
				return fmt.Errorf("failed to create link %s -> %s: %w", sharedFilePath, targetFile, err)
			}
		}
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

		slog.Debug(
			"Validating linked files",
			"hash", hash,
			"files", linkedFiles,
		)

		divergentFiles, err := getDivergentFiles(sharedFile, linkedFiles...)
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
