package postgres

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

const (
	codeForeignKeyViolation       = "23503"
	codeUniqueViolation           = "23505"
	codeInvalidTextRepresentation = "22P02"
)

// violates reports whether err is Postgres refusing a statement with code over the constraint or index named name.
func violates(err error, code, name string) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	return ok && pgErr.Code == code && pgErr.ConstraintName == name
}

// malformedID reports whether err is Postgres refusing an ID that is not a UUID.
func malformedID(err error) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	return ok && pgErr.Code == codeInvalidTextRepresentation
}
