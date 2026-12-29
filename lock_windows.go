package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// lockFile reserves the first byte even when the shared lock file is empty.
// Windows releases the range when the management command closes the handle.
func lockFile(f *os.File) error {
	return windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, new(windows.Overlapped))
}
