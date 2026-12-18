package util

import (
	"errors"
	"fmt"
	"io"
	"os"
)

// PathIsEmpty returns whether the given path is empty.
func PathIsEmpty(path string) (bool, error) {
	dir, err := os.Open(path)
	if err != nil {
		return false, fmt.Errorf("failed to read path %s: %w", path, err)
	}

	defer dir.Close()

	_, err = dir.Readdirnames(1)
	if errors.Is(err, io.EOF) {
		return true, nil
	}

	return false, err
}
