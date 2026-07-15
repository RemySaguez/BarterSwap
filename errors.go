package main

import (
	"errors"
	"fmt"
)

var (
	// ErrBadRequest signale une requête ou une transition métier invalide.
	ErrBadRequest = errors.New("bad request")
	// ErrUnauthorized signale l'absence d'identité dans la requête.
	ErrUnauthorized = errors.New("unauthorized")
	// ErrForbidden signale que l'utilisateur n'a pas le droit d'agir.
	ErrForbidden = errors.New("forbidden")
	// ErrNotFound signale qu'une ressource demandée n'existe pas.
	ErrNotFound = errors.New("not found")
	// ErrConflict signale un conflit avec l'état courant des données.
	ErrConflict = errors.New("conflict")
)

// AppError associe une catégorie HTTP/métier, un message public et une cause.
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

// Unwrap expose la cause technique sans perdre la catégorie applicative.
func (e *AppError) Unwrap() error {
	return e.Err
}

// Is permet à errors.Is de reconnaître la catégorie et la cause de l'erreur.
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
