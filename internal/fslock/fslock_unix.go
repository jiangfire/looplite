//go:build unix

package fslock

import (
	"errors"
	"os"
	"syscall"
)

// ErrWouldBlock is the sentinel for a lock held by another process.
var ErrWouldBlock = errors.New("file is locked by another process")

// OpenLockFile opens (or creates) a lock file. On unix an open file can be
// unlinked, so no extra sharing rules are needed.
func OpenLockFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
}

// LockExclusive takes an exclusive advisory flock on f without blocking. It
// fails with ErrWouldBlock (wrapped in the OS error) when another process
// holds the lock. The lock lives on the open file description and disappears
// when f is closed.
func LockExclusive(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
}

// UnlockExclusive releases a lock taken by LockExclusive.
func UnlockExclusive(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}

// WouldBlock reports whether err came from a lock that was already held.
func WouldBlock(err error) bool {
	return errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN)
}
