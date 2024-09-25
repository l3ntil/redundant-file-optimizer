package optimizer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/util"

	"golang.org/x/sync/errgroup"
)

// Copy copies this optimizer to a new path and returns a new corresponding optimizer.
// This is useful for situations where you want to use another drive as a buffer, etc.
func (o *Optimizer) Copy(toPath string) (*Optimizer, error) {
	copyLogger := o.logger.With("path", toPath)

	copyLogger.Info("Ensuring copy target path exists")
	if err := os.MkdirAll(toPath, 0o700); err != nil {
		return nil, fmt.Errorf("failed to create copy target path %s: %w", toPath, err)
	}

	pathEmpty, err := util.PathIsEmpty(toPath)
	if err != nil {
		return nil, fmt.Errorf("failed to check if path %s is empty: %w", toPath, err)
	}

	if !pathEmpty {
		return nil, fmt.Errorf("path %s is not empty", toPath)
	}

	copyLogger.Info("Copying shared files to copy target path")
	if err := o.copySharedFiles(toPath); err != nil {
		return nil, fmt.Errorf("failed to copy shared files: %w", err)
	}

	copyLogger.Info("Copying non-shared files to copy target path")
	if err := o.copyNonSharedFiles(toPath); err != nil {
		return nil, fmt.Errorf("failed to copy non-shared files: %w", err)
	}

	result := o.Clone()
	result.targetPath = toPath

	copyLogger.Info("Applying copied file information to new optimizer")

	result.data.FileCacheLock.Lock()

	for filePath, cacheEntry := range result.data.FileCache {
		fileInfo, err := os.Stat(filepath.Join(toPath, filePath))
		if err != nil {
			return nil, fmt.Errorf("failed to stat file %s: %w", filePath, err)
		}

		cacheEntry.Updated = fileInfo.ModTime()

		// This is probably undefined behavior :)
		result.data.FileCache[filePath] = cacheEntry
	}

	result.data.FileCacheLock.Unlock()

	copyLogger.Info("Writing data file to copied directory")

	if err := result.data.WriteToPath(result.GetDataFilePath()); err != nil {
		return nil, fmt.Errorf("failed to write data file to copied directory")
	}

	copyLogger.Info("Validating copied links")

	if err := result.validateLinks(); err != nil {
		return nil, fmt.Errorf("failed to validate links: %w", err)
	}

	return result, nil
}

// copySharedFiles copies all shared files to the given path, avoiding writing
// duplicate file data multiple times.
func (o *Optimizer) copySharedFiles(toPath string) error {
	var copyGroup errgroup.Group
	copyGroup.SetLimit(o.parallelLimit)

	o.data.SharedFilesLock.RLock()
	for _, sharedFiles := range o.data.SharedFiles {
		// Shadow to prevent variable from changing in goroutine
		// This shouldn't be necessary as of Go 1.23 but better safe than sorry :)
		sharedFiles := sharedFiles

		copyGroup.Go(func() error {
			referenceFile := sharedFiles[0]
			oldReferenceFile := filepath.Join(o.targetPath, referenceFile)
			newReferenceFile := filepath.Join(toPath, referenceFile)

			// First, copy the reference file to the new path
			o.logger.Debug(
				"Copying reference file",
				"from", oldReferenceFile,
				"to", newReferenceFile,
			)

			if err := util.CopyFile(oldReferenceFile, newReferenceFile); err != nil {
				return fmt.Errorf("failed to copy file %s to %s: %w", referenceFile, newReferenceFile, err)
			}

			// Next, link the rest of the files to from the copied reference file
			for _, file := range sharedFiles[1:] {
				newFile := filepath.Join(toPath, file)
				newFileParent := filepath.Dir(newFile)
				oldFileParent := filepath.Dir(filepath.Join(o.targetPath, file))

				oldFileParentInfo, err := os.Stat(oldFileParent)
				if err != nil {
					return fmt.Errorf("failed to stat %s: %w", oldFileParent, err)
				}

				o.logger.Debug(
					"Ensuring path exists",
					"path", newFileParent,
				)

				if err := os.MkdirAll(newFileParent, oldFileParentInfo.Mode()); err != nil {
					return fmt.Errorf("failed to make directory %s: %w", newFileParent, err)
				}

				o.logger.Debug(
					"Linking from new reference file",
					"from", newReferenceFile,
					"to", newFile,
				)

				if err := os.Link(newReferenceFile, newFile); err != nil {
					return fmt.Errorf("failed to link %s to %s: %w", newReferenceFile, newFile, err)
				}
			}

			return nil
		})
	}

	if err := copyGroup.Wait(); err != nil {
		return fmt.Errorf("failed to wait for copy completion: %w", err)
	}

	o.data.SharedFilesLock.RUnlock()

	return nil
}

func (o *Optimizer) copyNonSharedFiles(toPath string) error {
	var copyGroup errgroup.Group
	copyGroup.SetLimit(o.parallelLimit)

	err := filepath.Walk(o.targetPath, func(path string, info fs.FileInfo, err error) error {
		if info.IsDir() {
			return nil
		}

		copyGroup.Go(func() error {
			pathRelative, err := filepath.Rel(o.targetPath, path)
			if err != nil {
				return fmt.Errorf("failed to get relative path between %s and %s: %w", o.targetPath, path, err)
			}

			newPath := filepath.Join(toPath, pathRelative)

			// This file already exists; assume it's a shared file
			if _, err := os.Stat(newPath); !errors.Is(err, os.ErrNotExist) {
				return nil
			}

			o.logger.Debug(
				"Copying non-shared file",
				"from", path,
				"to", newPath,
			)

			if err := util.CopyFile(path, newPath); err != nil {
				return fmt.Errorf("failed to copy file %s to %s: %w", path, newPath, err)
			}

			return nil
		})

		return nil
	})
	if err != nil {
		return fmt.Errorf("failed to walk directory %s: %w", o.targetPath, err)
	}

	if err := copyGroup.Wait(); err != nil {
		return fmt.Errorf("failed to wait for copy operation to finish: %w", err)
	}

	return nil
}
