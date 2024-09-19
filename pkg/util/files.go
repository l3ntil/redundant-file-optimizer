package util

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// CopyFile copies the given file from the given path to the other given path.
func CopyFile(fromPath string, toPath string) error {
	fromPathParent := filepath.Dir(fromPath)
	toPathParent := filepath.Dir(toPath)

	fromFileParentInfo, err := os.Stat(filepath.Dir(fromPathParent))
	if err != nil {
		return fmt.Errorf("failed to stat file %s: %w", fromPathParent, err)
	}

	fromFileInfo, err := os.Stat(fromPath)
	if err != nil {
		return fmt.Errorf("failed to stat file %s: %w", fromPath, err)
	}

	if err := os.MkdirAll(toPathParent, fromFileParentInfo.Mode()); err != nil {
		return fmt.Errorf("failed to ensure path %s exists: %w", toPathParent, err)
	}

	toFile, err := os.OpenFile(toPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, fromFileInfo.Mode())
	if err != nil {
		return fmt.Errorf("failed to open file %s for writing: %w", toPath, err)
	}
	defer toFile.Close()

	fromFile, err := os.Open(fromPath)
	if err != nil {
		return fmt.Errorf("failed to open file %s: %w", fromPath, err)
	}
	defer fromFile.Close()

	if _, err := io.Copy(toFile, fromFile); err != nil {
		return fmt.Errorf("failed to contents from file %s to file %s: %w", fromPath, toPath, err)
	}

	return nil
}

// PathIsEmpty returns whether the given path is empty.
func PathIsEmpty(path string) (bool, error) {
	result, err := os.ReadDir(path)
	if err != nil {
		return false, fmt.Errorf("failed to read path %s: %w", path, err)
	}

	return len(result) == 0, nil
}
