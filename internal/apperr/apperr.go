// Package apperr lets the service layer name the category of a failure
// without pulling in a transport. A handler turns the category into whatever
// status code its own protocol uses, so one service error can travel over
// HTTP, over MCP or over the command line without the service caring which
// way it leaves.
package apperr

import (
	"errors"
	"fmt"
)

// Kind says why an operation did not succeed. The numbers are part of the
// contract with the transports, which map them onto their own status codes.
type Kind int

const (
	// Invalid: the request was malformed or asked for something impossible.
	Invalid Kind = 1 + iota
	// NotFound: no row carries the identity that was asked for.
	NotFound
	// Conflict: the row exists, but the change collides with its current
	// state.
	Conflict
	// Forbidden: the caller is known but is not allowed to do this.
	Forbidden
	// Unavailable: the request needs a dependency that nobody configured.
	Unavailable
	// Upstream: the dependency is configured but failed to answer.
	Upstream
	// Unauthorized: the request carries no identity that may do this.
	Unauthorized
	// TooManyRequests: the caller tried too often.
	TooManyRequests
)

// Error is what the service layer returns when it refuses to do the work.
// Message is written for the operator and may be shown as-is. Fields carries
// machine-readable extras, for instance the id of the row that clashed.
type Error struct {
	Kind    Kind
	Message string
	Fields  map[string]any
}

// Error implements the error interface, so an *Error can travel inside an
// ordinary error chain.
func (e *Error) Error() string { return e.Message }

// New builds a classified error around a ready made message.
func New(kind Kind, message string) *Error {
	return &Error{Kind: kind, Message: message}
}

// Newf builds a classified error around a formatted message.
func Newf(kind Kind, format string, args ...any) *Error {
	return &Error{Kind: kind, Message: fmt.Sprintf(format, args...)}
}

// With attaches one extra field to the error and hands the error back, so the
// call can be chained onto New or Newf.
func (e *Error) With(key string, value any) *Error {
	if e.Fields == nil {
		e.Fields = make(map[string]any, 1)
	}
	e.Fields[key] = value
	return e
}

// As digs a classified error out of an error chain. It reports false when
// the chain holds no classified error.
func As(err error) (*Error, bool) {
	var classified *Error
	if errors.As(err, &classified) {
		return classified, true
	}
	return nil, false
}
