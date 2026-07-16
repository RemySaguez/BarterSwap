package main

import (
	"errors"
	"fmt"
)

var (
	// ErrBadRequest indique une requête invalide ou une règle métier non respectée.
	ErrBadRequest = errors.New("bad request")
	// ErrUnauthorized indique l'absence d'identification utilisateur.
	ErrUnauthorized = errors.New("unauthorized")
	// ErrForbidden indique un accès refusé à la ressource demandée.
	ErrForbidden = errors.New("forbidden")
	// ErrNotFound indique qu'une ressource est introuvable.
	ErrNotFound = errors.New("not found")
	// ErrConflict indique un conflit avec l'état actuel de la ressource.
	ErrConflict = errors.New("conflict")
)

// AppError transporte un message applicatif et une erreur sentinel compatible avec errors.Is.
type AppError struct {
	Kind error
	Msg  string
	Err  error
}

// Error retourne le message d'erreur applicatif.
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

// Unwrap expose l'erreur enveloppée pour errors.Is et errors.As.
func (e *AppError) Unwrap() error {
	return e.Err
}

// Is indique si l'erreur correspond à une sentinel Kind ou à une cause enveloppée.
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
