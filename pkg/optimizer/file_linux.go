package optimizer

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// changeTime returns the inode's last status change time in nanoseconds since the Unix epoch.
func changeTime(st *syscall.Stat_t) int64 {
	return st.Ctim.Nano()
}

// noACL returns true because flistxattr already reports POSIX ACLs on Linux.
func noACL(*os.File) (bool, error) {
	return true, nil
}

// cloneFile creates a copy-on-write clone of the open file at the given temporary path.
func cloneFile(root *os.Root, from *os.File, tmp string) error {
	out, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}

	err = unix.IoctlFileClone(int(out.Fd()), int(from.Fd()))
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}

	if err != nil {
		root.Remove(tmp)
	}

	return err
}
