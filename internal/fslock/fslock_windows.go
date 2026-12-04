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

// OpenLockFile opens (or creates) a lock file so that it can be deleted while
// the lock is held. Windows refuses to remove a file that any handle has open
// without FILE_SHARE_DELETE, so the handle is opened with sharing on delete:
// the file becomes removable, and the byte-range lock still guards
// concurrent holders until the handle closes.
func OpenLockFile(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(
		name,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_ALWAYS,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(handle), path), nil
}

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
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) || errors.Is(err, windows.ERROR_IO_PENDING) {
		return true
	}
	// A sharing violation means the file is open elsewhere; treat it the same
	// way as a held lock so callers retry instead of failing hard.
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		if errors.Is(pathErr.Err, windows.ERROR_SHARING_VIOLATION) {
			return true
		}
	}
	return false
}
