package optimizer

import (
	"errors"
	"fmt"
	"os"
)

// getDivergentFiles returns a subset of the given files with underlying unique
// IDs that diverge from the given reference file's unique ID.
//
// NOTE: We don't use os.SameFile(...) here because we only want to check if
// a file's underlying ID has changed.
func getDivergentFiles(referenceFile string, files ...string) ([]string, error) {
	// TODO: Add logic to recover a shared file if it was somehow removed.
	referenceFileINode, err := getFileUniqueID(referenceFile)
	if err != nil {
		return nil, fmt.Errorf("failed to get inode for reference file %s: %w", referenceFile, err)
	}

	result := make([]string, 0, len(files))
	for _, file := range files {
		// If the file doesn't exist we consider it divergent
		if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
			result = append(result, file)
			continue
		}

		fileINode, err := getFileUniqueID(file)
		if err != nil {
			return nil, fmt.Errorf("failed to get inode for file %s: %w", file, err)
		}

		if fileINode == referenceFileINode {
			continue
		}

		result = append(result, file)
	}

	return result, nil
}

// areFilesUnique returns whether each of the given files are unique.
func areFilesUnique(files ...string) (bool, error) {
	fileIDs := make(map[fileUniqueIDType]bool)

	for _, file := range files {
		fileUniqueID, err := getFileUniqueID(file)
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
