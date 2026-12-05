package fslock

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestExclusiveLockIsHeldUntilItIsReleased(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.lock")

	holder, err := OpenLockFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close()
	if err := LockExclusive(holder); err != nil {
		t.Fatalf("first lock: %v", err)
	}

	// A second handle on the same file stands for a second process: the lock
	// has to be refused instead of waiting.
	other, err := OpenLockFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if err := LockExclusive(other); err == nil {
		t.Fatal("the second lock succeeded while the first one was held")
	} else if !WouldBlock(err) {
		t.Fatalf("the second lock failed with %v, want a would-block error", err)
	}

	if err := UnlockExclusive(holder); err != nil {
		t.Fatalf("unlock: %v", err)
	}
	if err := LockExclusive(other); err != nil {
		t.Fatalf("lock after release: %v", err)
	}
	if err := UnlockExclusive(other); err != nil {
		t.Fatalf("unlock after the second lock: %v", err)
	}
}

func TestOpenLockFileCreatesTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.lock")
	file, err := OpenLockFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the lock file was not created: %v", err)
	}
}

func TestWouldBlockIgnoresUnrelatedErrors(t *testing.T) {
	if WouldBlock(errors.New("something else went wrong")) {
		t.Fatal("an unrelated error was read as a held lock")
	}
}
