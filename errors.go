package main

import (
	"errors"
	"fmt"
)

var (
	// ErrBadRequest identifies invalid input or a violated business rule.
	ErrBadRequest = errors.New("bad request")
	// ErrUnauthorized identifies a missing actor identity.
	ErrUnauthorized = errors.New("unauthorized")
	// ErrForbidden identifies an authenticated actor without permission.
	ErrForbidden = errors.New("forbidden")
	// ErrNotFound identifies a missing resource.
	ErrNotFound = errors.New("not found")
	// ErrConflict identifies a conflict with current persisted state.
	ErrConflict = errors.New("conflict")
)

// AppError carries a safe public message and an errors.Is-compatible kind.
type AppError struct {
	Kind error
	Msg  string
	Err  error
}

// Error returns the safe application error message.
func (e *AppError) Error() string {
	if e.Msg != "" {
		return e.Msg
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	if e.Kind != nil {
		return e.Kind.Error()
	}
	return "application error"
}

// Unwrap exposes the underlying cause to errors.Is and errors.As.
func (e *AppError) Unwrap() error {
	return e.Err
}

// Is reports whether the error matches its kind or wrapped cause.
func (e *AppError) Is(target error) bool {
	return target == e.Kind || (e.Err != nil && errors.Is(e.Err, target))
}

func badRequest(format string, args ...any) error {
	return &AppError{Kind: ErrBadRequest, Msg: fmt.Sprintf(format, args...)}
}

func unauthorized(msg string) error {
	return &AppError{Kind: ErrUnauthorized, Msg: msg}
}

func forbidden(msg string) error {
	return &AppError{Kind: ErrForbidden, Msg: msg}
}

func notFound(msg string) error {
	return &AppError{Kind: ErrNotFound, Msg: msg}
}

func conflict(msg string) error {
	return &AppError{Kind: ErrConflict, Msg: msg}
}

func badRequestCause(msg string, err error) error {
	return &AppError{Kind: ErrBadRequest, Msg: msg, Err: err}
}

func conflictCause(msg string, err error) error {
	return &AppError{Kind: ErrConflict, Msg: msg, Err: err}
}
