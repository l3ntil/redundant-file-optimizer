package optimizer

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// identify reads the file's identity, link count, change time, attributes and security descriptor.
func identify(root *os.Root, path string, _ os.FileInfo) (metadata, error) {
	f, err := root.Open(path)
	if err != nil {
		return metadata{}, err
	}

	defer f.Close()

	handle := windows.Handle(f.Fd())

	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		return metadata{}, err
	}

	var basic [5]int64
	err = windows.GetFileInformationByHandleEx(
		handle,
		windows.FileBasicInfo,
		(*byte)(unsafe.Pointer(&basic)),
		uint32(unsafe.Sizeof(basic)),
	)
	if err != nil {
		return metadata{}, err
	}

	securityDescriptor, err := windows.GetSecurityInfo(
		handle,
		windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.GROUP_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION,
	)
	if err != nil {
		return metadata{}, err
	}

	return metadata{
		security: securityDescriptor.String(),
		id:       fileID{uint64(info.VolumeSerialNumber), uint64(info.FileIndexHigh)<<32 | uint64(info.FileIndexLow)},
		links:    uint64(info.NumberOfLinks),
		changed:  basic[3],
		owner:    uint64(info.FileAttributes),
	}, nil
}

// plainFile reports whether the file has no alternate data streams.
func plainFile(f *os.File) (bool, error) {
	// Extra streams would be lost when the unnamed stream is copied.
	var stream [128]uint32
	err := windows.GetFileInformationByHandleEx(
		windows.Handle(f.Fd()),
		windows.FileStreamInfo,
		(*byte)(unsafe.Pointer(&stream)),
		uint32(unsafe.Sizeof(stream)),
	)

	return stream[0] == 0, err
}

// lockRoot creates a named mutex for the directory and returns a function that closes it.
func lockRoot(root *os.Root) (func(), error) {
	digest := sha256.Sum256([]byte(strings.ToLower(root.Name())))
	name, err := windows.UTF16PtrFromString(fmt.Sprintf("Global\\rfo-%x", digest))
	if err != nil {
		return nil, err
	}

	h, err := windows.CreateMutex(nil, false, name)
	if err != nil {
		if h != 0 {
			windows.CloseHandle(h)
		}

		return nil, err
	}

	return func() {
		windows.CloseHandle(h)
	}, nil
}

// syncFile flushes the file buffers to disk.
func syncFile(f *os.File, _ bool) error {
	return f.Sync()
}

// syncDir returns without flushing the directory on Windows.
func syncDir(*os.Root, string, bool) error {
	return nil
}

// freeSpace returns the number of bytes available to the caller on the given file system.
func freeSpace(root *os.Root, path string) (uint64, error) {
	dir, err := windows.UTF16PtrFromString(filepath.Join(root.Name(), path))
	if err != nil {
		return 0, err
	}

	var free uint64
	err = windows.GetDiskFreeSpaceEx(dir, &free, nil, nil)

	return free, err
}

// cloneFile returns an error because RFO does not support copy-on-write clones on Windows.
func cloneFile(*os.Root, *os.File, string) error {
	return errors.New("copy-on-write cloning is unavailable on Windows")
}
