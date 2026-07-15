package main

import (
	"errors"
	"fmt"
)

var (
	ErrBadRequest = errors.New("bad request")
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden = errors.New("forbidden")
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
)

type AppError struct {
	Kind error
	Msg  string
	Err  error
}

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

func (e *AppError) Unwrap() error {
	return e.Err
}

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
