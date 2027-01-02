// Package pgxerr maps PostgreSQL and pgx errors to repository sentinel errors.
package pgxerr

import (
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/edulink/academic/internal/shared/repoerr"
)

// Map translates pgx/PostgreSQL errors into repository sentinel errors,
// preserving unknown errors for callers to surface as internal errors.
func Map(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return repoerr.ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505", "23503":
			return repoerr.ErrConflict
		case "22P02":
			// Invalid text representation, e.g. malformed UUID.
			return repoerr.ErrNotFound
		}
	}
	return err
}
