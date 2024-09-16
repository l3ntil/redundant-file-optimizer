package optimizer

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/optimizer/sysfile"

	"golang.org/x/sync/errgroup"
)

// Restore restores a path to its pre-optimized state.
func (o *Optimizer) Restore() error {
	o.logger.Info("Restoring files from links")

	var restoreGroup errgroup.Group
	restoreGroup.SetLimit(o.parallelLimit)

	o.data.SharedFilesLock.RLock()

	for hash, files := range o.data.SharedFiles {
		sharedFilePath := filepath.Join(o.targetPath, o.sharedDirectory, hash.GetSharedFilePath())

		for _, file := range files {
			filePath := filepath.Join(o.targetPath, file)

			restoreGroup.Go(func() error {
				o.logger.Debug(
					"Restoring file",
					"file", filePath,
				)

				if err := os.Remove(filePath); err != nil {
					return fmt.Errorf("failed to remove link %s: %w", filePath, err)
				}

				sharedFile, err := os.Open(sharedFilePath)
				if err != nil {
					return fmt.Errorf("failed to open shared file at %s: %w", sharedFilePath, err)
				}
				defer sharedFile.Close()

				newFile, err := os.Create(filePath)
				if err != nil {
					return fmt.Errorf("failed to create file %s: %w", filePath, err)
				}
				defer newFile.Close()

				if _, err := io.Copy(newFile, sharedFile); err != nil {
					return fmt.Errorf(
						"failed to copy from shared file (%s) to new file (%s): %w",
						sharedFilePath,
						filePath,
						err,
					)
				}

				return nil
			})
		}
	}

	o.data.SharedFilesLock.RUnlock()

	if err := restoreGroup.Wait(); err != nil {
		return fmt.Errorf("failed to wait for restore operations: %w", err)
	}

	sharedPath := filepath.Join(o.targetPath, o.sharedDirectory)

	// The shared directory doesn't exist, nothing to do here
	if _, err := os.Stat(sharedPath); errors.Is(err, os.ErrNotExist) {
		return nil
	}

	o.logger.Debug(
		"Removing shared directory",
		"path", sharedPath,
	)
	if err := os.RemoveAll(sharedPath); err != nil {
		return fmt.Errorf("failed to remove shared directory %s: %w", sharedPath, err)
	}

	// Make sure the restore was successful
	if err := o.validateRestore(); err != nil {
		return fmt.Errorf("post-restore validation failed: %w", err)
	}

	o.data.SharedFilesLock.Lock()

	o.data.SharedFiles = make(SharedFileMap)

	o.data.SharedFilesLock.Unlock()

	return nil
}

// validateRestore validates that all files in data have been properly restored.
func (o *Optimizer) validateRestore() error {
	toValidate := make([]string, 0)

	o.data.SharedFilesLock.RLock()

	for _, files := range o.data.SharedFiles {
		for _, file := range files {
			toValidate = append(toValidate, filepath.Join(o.targetPath, file))
		}
	}

	o.data.SharedFilesLock.RUnlock()

	unique, err := sysfile.AreFilesUnique(toValidate...)
	if err != nil {
		return fmt.Errorf("failed to check if files are unique: %w", err)
	}

	if !unique {
		return fmt.Errorf("files are not unique")
	}

	return nil
}
