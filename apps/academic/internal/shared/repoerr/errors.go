// Package repoerr defines storage-level sentinel errors shared by memory and
// PostgreSQL repositories. Usecases translate these into application errors.
package repoerr

import "errors"

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
)
