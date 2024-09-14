//go:build linux || darwin

package optimizer

import (
	"fmt"
	"os"
	"syscall"
)

// fileUniqueIDType represents the type of a file's unique ID.
type fileUniqueIDType = uint64

// getFileUniqueID returns the INode for a given file (UNIX-only).
func getFileUniqueID(filePath string) (fileUniqueIDType, error) {
	fileInfo, err := os.Stat(filePath)
	if err != nil {
		return 0, fmt.Errorf("failed to stat file: %w", err)
	}

	fileStat, ok := fileInfo.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, fmt.Errorf("fileInfo.Sys() is not of type *syscall.Stat_t")
	}

	return fileStat.Ino, nil
}
