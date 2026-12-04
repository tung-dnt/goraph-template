// Package db is the repository: the golang-migrate migrations (migrations/), the SQL that sqlc reads (queries/),
// and the Go code sqlc generates from them (db.go, models.go and every *.sql.go: never edit those by hand, run
// `just sqlc`). Commands and queries take its *Queries; nothing else of an application touches the database.
//
// embed.go and errors.go are the hand-written sources. embed.go embeds the migrations so that they ship inside
// the binary; the queries are build-time input only.
package db

import "embed"

// Migrations holds migrations/*.sql, the same files the migrate-* just recipes apply.
//
//go:embed migrations/*.sql
var Migrations embed.FS
