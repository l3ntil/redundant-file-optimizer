package optimizer

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// changeTime returns the inode's last status change time in nanoseconds since the Unix epoch.
func changeTime(st *syscall.Stat_t) int64 {
	return st.Ctimespec.Nano()
}

// noACL checks for the absence of an ACL, which macOS stores separately from extended attributes.
func noACL(f *os.File) (bool, error) {
	attributes := unix.Attrlist{
		Bitmapcount: 5,
		Commonattr:  unix.ATTR_CMN_RETURNED_ATTRS | unix.ATTR_CMN_EXTENDED_SECURITY,
	}

	var buf [8]uint32
	_, _, errno := syscall.Syscall6(
		syscall.SYS_FGETATTRLIST,
		f.Fd(),
		uintptr(unsafe.Pointer(&attributes)),
		uintptr(unsafe.Pointer(&buf)),
		unsafe.Sizeof(buf),
		0,
		0,
	)

	if errno != 0 {
		return false, errno
	}

	return buf[1]&unix.ATTR_CMN_EXTENDED_SECURITY == 0, nil
}

// cloneFile creates a copy-on-write clone of the open file at the given temporary path.
func cloneFile(root *os.Root, from *os.File, tmp string) error {
	dir, err := root.Open(filepath.Dir(tmp))
	if err != nil {
		return err
	}

	defer dir.Close()

	return unix.Fclonefileat(int(from.Fd()), int(dir.Fd()), filepath.Base(tmp), 0)
}
