package db

import "github.com/jackc/pgx/v5"

// ErrNotFound is what a :one query answers when no row matches. It is here so that a command or a query can tell
// a missing row from a failure without importing the driver.
var ErrNotFound = pgx.ErrNoRows
