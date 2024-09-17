package optimizer

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/optimizer/sysfile"
	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/util"
	"golang.org/x/sync/errgroup"
)

const (
	// restorePath is the name of a path where files should temporarily be linked during restoration.
	restorePath = ".rfo-restore"
)

// Restore restores a path to its pre-optimized state.
func (o *Optimizer) Restore() error {
	o.logger.Info("Restoring filePaths from links")

	var restoreGroup errgroup.Group
	restoreGroup.SetLimit(o.parallelLimit)

	restorePathRel := filepath.Join(o.targetPath, restorePath)

	o.logger.Debug("Creating restore directory", "path", restorePathRel)

	if err := os.MkdirAll(restorePathRel, 0o700); err != nil {
		return fmt.Errorf("failed to create restore directory %s: %w", restorePathRel, err)
	}

	o.data.SharedFilesLock.RLock()

	for _, filePaths := range o.data.SharedFiles {
		// This shouldn't happen, but just in case
		if len(filePaths) < 2 {
			continue
		}

		referenceFile, remainingFilesIter := util.IterFirst(
			util.IterMap(slices.Values(filePaths), o.relativeToTarget),
		)

		for filePath := range remainingFilesIter {
			restoreGroup.Go(func() error {
				o.logger.Debug(
					"Restoring file",
					"file", filePath,
				)

				if err := os.Remove(filePath); err != nil {
					return fmt.Errorf("failed to remove link %s: %w", filePath, err)
				}

				sharedFile, err := os.Open(referenceFile)
				if err != nil {
					return fmt.Errorf("failed to open shared file at %s: %w", referenceFile, err)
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
						referenceFile,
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

	// Make sure the restore was successful
	if err := o.validateRestore(); err != nil {
		return fmt.Errorf("post-restore validation failed: %w", err)
	}

	o.data.SharedFilesLock.Lock()

	o.data.SharedFiles = make(SharedFileMap)

	o.data.SharedFilesLock.Unlock()

	// We don't defer this to reduce the chances of data loss in the event of an error
	if err := os.RemoveAll(restorePathRel); err != nil {
		return fmt.Errorf("failed to remove restore directory %s: %w", restorePathRel, err)
	}

	return nil
}

// validateRestore validates that all files in data have been properly restored.
func (o *Optimizer) validateRestore() error {
	o.data.SharedFilesLock.RLock()
	defer o.data.SharedFilesLock.RUnlock()

	for _, filePaths := range o.data.SharedFiles {
		filePathsRel := util.IterMap(slices.Values(filePaths), o.relativeToTarget)

		unique, err := sysfile.AreFilesUnique(filePathsRel)
		if err != nil {
			return fmt.Errorf("failed to check if files are unique: %w", err)
		}

		if !unique {
			return fmt.Errorf("files are not unique")
		}

	}

	return nil
}
