package sysfile

import (
	"errors"
	"fmt"
	"iter"
	"os"

	"gitlab.com/l3ntil/redundant-file-optimizer/pkg/util"
)

// GetDivergentFiles returns a subset of the given files with underlying unique
// IDs that diverge from the given reference file's unique ID.
//
// NOTE: We don't use os.SameFile(...) here because we only want to check if
// a file's underlying ID has changed.
func GetDivergentFiles(referenceFile string, files iter.Seq[string]) (iter.Seq2[string, error], error) {
	// TODO: Add logic to recover a shared file if it was somehow removed.
	referenceFileUniqueID, err := GetUniqueID(referenceFile)
	if err != nil {
		return nil, fmt.Errorf("failed to get inode for reference file %s: %w", referenceFile, err)
	}

	return util.IterFilterErr(files, func(file string) (bool, error) {
		// If the file doesn't exist we consider it divergent
		if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
			return true, nil
		}

		fileUniqueID, err := GetUniqueID(file)
		if err != nil {
			return false, fmt.Errorf("failed to get inode for file %s: %w", file, err)
		}

		return fileUniqueID != referenceFileUniqueID, nil
	}), nil
}

// AreFilesUnique returns whether each of the given files are unique.
func AreFilesUnique(files iter.Seq[string]) (bool, error) {
	fileIDs := make(map[UniqueID]bool)

	for file := range files {
		fileUniqueID, err := GetUniqueID(file)
		if err != nil {
			return false, fmt.Errorf("failed to get unique id for file %s: %w", file, err)
		}

		// We found a duplicate
		if _, ok := fileIDs[fileUniqueID]; ok {
			fmt.Println(fileIDs)
			fmt.Println("\nOffender:", fileUniqueID)
			return false, nil
		}

		fileIDs[fileUniqueID] = true
	}

	return true, nil
}
