package profile

import (
	"os"

	"golang.org/x/sys/unix"
)

func openLocked(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_RDWR|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, errNotWritable
	}
	if err = unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		file.Close()
		return nil, errInUse
	}
	return file, nil
}

func replaceFile(replacement, path string) error { return os.Rename(replacement, path) }

func matchPermissions(replacement *os.File, path string, mode os.FileMode) error {
	return replacement.Chmod(mode)
}
