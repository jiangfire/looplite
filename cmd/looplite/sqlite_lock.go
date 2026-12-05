package main

// The lock that guards the SQLite datastore. The one-node deployment has one
// state file, and two processes must not change it at the same time: the
// serving process holds the lock from the moment it opens the datastore, and
// the migration runner waits for it.

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"looplite/internal/fslock"
	"looplite/internal/repo"
)

// sqliteLockPath names the lock file next to the SQLite datastore. It is
// empty for MySQL and for an in-memory database: neither has a file to guard.
func sqliteLockPath(dsn string) (string, error) {
	if repo.IsMySQLDSN(dsn) {
		return "", nil
	}
	path := dsn
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	if path == "" || path == ":memory:" {
		return "", nil
	}
	if !filepath.IsAbs(path) {
		abs, err := filepath.Abs(path)
		if err != nil {
			return "", err
		}
		path = abs
	}
	return path + ".lock", nil
}

// holdSQLiteLock takes the lock of the SQLite datastore and keeps it until
// the returned function runs. When another process holds it, the call fails
// with a message that says so.
func holdSQLiteLock(dsn string) (func(), error) {
	path, err := sqliteLockPath(dsn)
	if err != nil {
		return nil, err
	}
	if path == "" {
		return func() {}, nil
	}
	file, err := fslock.OpenLockFile(path)
	if err != nil {
		return nil, fmt.Errorf("open lock file %s: %w", path, err)
	}
	if err := fslock.LockExclusive(file); err != nil {
		file.Close()
		if fslock.WouldBlock(err) {
			return nil, fmt.Errorf("the datastore is locked by another process (%s): stop it first", path)
		}
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	return func() {
		_ = fslock.UnlockExclusive(file)
		_ = file.Close()
	}, nil
}

// waitSQLiteLock waits until the lock of the SQLite datastore is free, then
// holds it. The migration runner uses it: it may run while the service is up,
// but it must not change the schema under the service.
func waitSQLiteLock(dsn string) (func(), error) {
	deadline := time.Now().Add(2 * time.Minute)
	for {
		release, err := holdSQLiteLock(dsn)
		if err == nil {
			return release, nil
		}
		if time.Now().After(deadline) {
			return nil, err
		}
		time.Sleep(200 * time.Millisecond)
	}
}
