//go:build windows

package sysfile

import (
	"fmt"
	"syscall"
)

// UniqueID is the type of a file's unique ID.
type UniqueID = uint64

// GetUniqueID returns the unique ID for a given file.
func GetUniqueID(filePath string) (fileUniqueIDType, error) {
	pathPointer, err := syscall.UTF16PtrFromString(filePath)
	if err != nil {
		return 0, fmt.Errorf("failed to get utf16 point from path %s: %w", filePath, err)
	}

	handle, err := syscall.CreateFile(
		pathPointer,
		0,
		0,
		nil,
		syscall.OPEN_EXISTING,
		uint32(syscall.FILE_FLAG_BACKUP_SEMANTICS|syscall.FILE_FLAG_OPEN_REPARSE_POINT),
		0,
	)
	if err != nil {
		return 0, fmt.Errorf("failed to create file: %w", err)
	}

	defer syscall.CloseHandle(handle)

	var fileInformation syscall.ByHandleFileInformation

	if err := syscall.GetFileInformationByHandle(handle, &fileInformation); err != nil {
		return 0, fmt.Errorf("failed to get file information: %w", err)
	}

	return uint64(fileInformation.FileIndexHigh)<<32 | uint64(fileInformation.FileIndexLow), nil
}
