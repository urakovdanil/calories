// Package entity holds the errors every layer branches on. Its subpackages
// hold the domain types and their rules.
package entity

import "errors"

var (
	// ErrInvalidInput: a value the user entered breaks a rule. The error's
	// text is the message for the user.
	ErrInvalidInput = errors.New("invalid input")
	// ErrConflict: the data changed since the version the caller based its
	// write on (another window saved first).
	ErrConflict = errors.New("conflict")
	// ErrNotFound: the row asked for does not exist.
	ErrNotFound = errors.New("not found")
	// ErrAlreadyExists: a row with the same key is already there.
	ErrAlreadyExists = errors.New("already exists")
)

// ValidationError is an ErrInvalidInput whose text is shown to the user as is.
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

// Is makes errors.Is(err, ErrInvalidInput) true.
func (e *ValidationError) Is(target error) bool { return target == ErrInvalidInput }

// Invalid returns a ValidationError with msg.
func Invalid(msg string) error { return &ValidationError{Msg: msg} }
