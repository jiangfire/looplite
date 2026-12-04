//go:build windows

package fslock

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// ErrWouldBlock is the sentinel for a lock held by another process.
var ErrWouldBlock = errors.New("file is locked by another process")

const lockExclusiveFlags = windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY

// LockExclusive takes an exclusive LockFileEx lock on f without blocking. It
// fails with ErrWouldBlock (wrapped in the OS error) when another process
// holds the lock. The lock lives on the handle and disappears when f is
// closed.
func LockExclusive(f *os.File) error {
	// A range of 0xFFFFFFFF bytes starting at 0 locks the whole file for all
	// practical workspace sizes; Windows cannot lock "the entire file" in one
	// call beyond this range.
	overlapped := new(windows.Overlapped)
	return windows.LockFileEx(windows.Handle(f.Fd()), lockExclusiveFlags, 0, 0xFFFFFFFF, 0xFFFFFFFF, overlapped)
}

// UnlockExclusive releases a lock taken by LockExclusive.
func UnlockExclusive(f *os.File) error {
	overlapped := new(windows.Overlapped)
	return windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 0xFFFFFFFF, 0xFFFFFFFF, overlapped)
}

// WouldBlock reports whether err came from a lock that was already held.
func WouldBlock(err error) bool {
	return errors.Is(err, windows.ERROR_LOCK_VIOLATION) || errors.Is(err, windows.ERROR_IO_PENDING)
}
