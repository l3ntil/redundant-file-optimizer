package optimizer

import (
	"fmt"
	"syscall"
)

// fileUniqueIDType represents the type of a file's unique ID.
type fileUniqueIDType = uint64

// getFileUniqueID returns the unique ID for a given file.
func getFileUniqueID(filePath string) (fileUniqueIDType, error) {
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

	fmt.Println(filePath, uint64(fileInformation.FileIndexHigh)<<32|uint64(fileInformation.FileIndexLow))

	return uint64(fileInformation.FileIndexHigh)<<32 | uint64(fileInformation.FileIndexLow), nil
}
