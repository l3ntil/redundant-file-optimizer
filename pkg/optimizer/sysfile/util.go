package sysfile

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
)

// GetDivergentFiles returns a subset of the given files with underlying unique
// IDs that diverge from the given reference file's unique ID.
//
// NOTE: We don't use os.SameFile(...) here because we only want to check if
// a file's underlying ID has changed.
func GetDivergentFiles(referenceFile string, files ...string) ([]string, error) {
	// TODO: Add logic to recover a shared file if it was somehow removed.
	referenceFileINode, err := GetUniqueID(referenceFile)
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

		fileINode, err := GetUniqueID(file)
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

// AreFilesUnique returns whether each of the given files are unique.
func AreFilesUnique(files ...string) (bool, error) {
	fileIDs := make(map[UniqueID]bool)

	for _, file := range files {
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

// GetMinimumPermissions returns the chmod permissions with the least access
// for a set of file paths.
func GetMinimumPermissions(files ...string) (fs.FileMode, error) {
	permissions := make([]fs.FileMode, len(files))

	for i, file := range files {
		fileStat, err := os.Stat(file)
		if err != nil {
			return 0, fmt.Errorf("failed to stat file %s: %w", file, err)
		}

		permissions[i] = fileStat.Mode()
	}

	return slices.MinFunc(permissions, func(a, b fs.FileMode) int {
		return cmp.Compare(a.Perm(), b.Perm())
	}), nil
}
