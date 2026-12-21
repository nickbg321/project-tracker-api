package service

import (
	"errors"
	"io"
	"net"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// NotFoundError reports that a project or task does not exist.
type NotFoundError struct {
	Resource string // "project" or "task"
}

func (e *NotFoundError) Error() string { return e.Resource + " not found" }

// CodeProjectNameTaken means another project already has the name.
const CodeProjectNameTaken = "project_name_taken"

// ConflictError reports input that clashes with existing data. Code tells
// clients which conflict it is, and Message is safe to show to users.
type ConflictError struct {
	Code, Message string
}

func (e *ConflictError) Error() string { return e.Message }

// ValidationError reports input that breaks one or more rules. Its text and
// fields are safe to show to users.
type ValidationError struct {
	Fields []FieldError
}

// FieldError describes one rejected value.
type FieldError struct {
	Field, Message string
}

func (e *ValidationError) Error() string { return "one or more values are not allowed" }

// IsUnavailable reports whether err means that the database could not be
// reached or did not answer in time, so the same call may work later.
func IsUnavailable(err error) bool {
	var connectErr *pgconn.ConnectError
	var netErr net.Error // includes context.DeadlineExceeded
	if errors.As(err, &connectErr) || errors.As(err, &netErr) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var pgErr *pgconn.PgError
	// Class 08 is a connection failure; 57P01 to 57P03 are a server that is
	// shutting down or starting; 53300 is too many connections.
	return errors.As(err, &pgErr) &&
		(strings.HasPrefix(pgErr.Code, "08") || strings.HasPrefix(pgErr.Code, "57P0") || pgErr.Code == "53300")
}

// violates reports whether err is the database rejecting a broken constraint.
func violates(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.ConstraintName == constraint
}

// orNotFound turns "no rows" into a NotFoundError and passes on other errors.
func orNotFound(err error, resource string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return &NotFoundError{Resource: resource}
	}
	return err
}
