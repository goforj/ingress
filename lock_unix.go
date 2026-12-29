//go:build unix

package main

import (
	"os"
	"syscall"
)

// lockFile serializes route updates until the management command closes the file.
func lockFile(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
}
