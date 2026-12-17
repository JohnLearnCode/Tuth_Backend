package store

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/tuth/backend/internal/apperror"
)

type scanner interface {
	Scan(dest ...any) error
}

func uniqueViolation(err error, constraints map[string]string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		if msg, ok := constraints[pgErr.ConstraintName]; ok {
			return apperror.Conflict(msg)
		}
		return apperror.Conflict("resource already exists")
	}
	return nil
}

func foreignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

func checkViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23514"
}
