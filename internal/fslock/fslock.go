// Package fslock wraps advisory whole-file locks that coordinate processes on
// one machine. A lock is held by a file that only one process owns at a
// time, so a second process can wait instead of writing the same state
// twice.
package fslock
