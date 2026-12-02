package db

import (
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func asPgErr(err error, target **pgconn.PgError) bool { return errors.As(err, target) }

// IsNoRows reports whether err means the query found no row.
func IsNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
