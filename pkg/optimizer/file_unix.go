//go:build linux || darwin

package optimizer

import (
	"errors"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// identify returns the file's device, inode, ownership, link count and change time.
func identify(_ *os.Root, _ string, info os.FileInfo) (metadata, error) {
	stat := info.Sys().(*syscall.Stat_t)

	return metadata{
		id:      fileID{uint64(stat.Dev), stat.Ino},
		links:   uint64(stat.Nlink),
		changed: changeTime(stat),
		owner:   uint64(stat.Uid)<<32 | uint64(stat.Gid),
	}, nil
}

// plainFile reports whether the file can be linked without losing extended metadata.
func plainFile(f *os.File) (bool, error) {
	n, err := unix.Flistxattr(int(f.Fd()), nil)
	if err != nil && !errors.Is(err, unix.ENOTSUP) {
		return false, err
	}

	if n > 0 {
		names := make([]byte, n)
		n, err = unix.Flistxattr(int(f.Fd()), names)
		if err != nil {
			return false, err
		}

		if string(names[:n]) != "com.apple.provenance\x00" {
			return false, nil
		}
	}

	return noACL(f)
}

// lockRoot tries to lock the directory exclusively and returns a function that releases the lock.
func lockRoot(root *os.Root) (func(), error) {
	dir, err := root.Open(".")
	if err != nil {
		return nil, err
	}

	if err := unix.Flock(int(dir.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		dir.Close()
		return nil, err
	}

	return func() {
		dir.Close()
	}, nil
}

// syncDir flushes pending directory changes to disk.
func syncDir(root *os.Root, path string, full bool) error {
	dir, err := root.Open(path)
	if err != nil {
		return err
	}

	defer dir.Close()

	return syncFile(dir, full)
}

// syncFile submits pending writes and optionally flushes the drive cache on macOS.
func syncFile(f *os.File, full bool) error {
	if full {
		return f.Sync()
	}

	for {
		err := unix.Fsync(int(f.Fd()))
		if err != unix.EINTR {
			return os.NewSyscallError("fsync", err)
		}
	}
}

// freeSpace returns the number of bytes available to the caller on the given file system.
func freeSpace(root *os.Root, path string) (uint64, error) {
	dir, err := root.Open(path)
	if err != nil {
		return 0, err
	}

	defer dir.Close()

	var stat unix.Statfs_t
	if err := unix.Fstatfs(int(dir.Fd()), &stat); err != nil {
		return 0, err
	}

	return uint64(stat.Bavail) * uint64(stat.Bsize), nil
}
