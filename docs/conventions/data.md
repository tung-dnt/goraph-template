# Data access and schema

Use PostgreSQL through sqlc and golang-migrate; there is no ORM. SQL is the source of query behavior, and the generated Go is
committed output: `internal/external/db` is the repository, and commands and queries take its `*db.Queries`.

## Do / Don't

**Do:** add versioned schema changes under `internal/external/db/migrations` and SQL queries under
`internal/external/db/queries`; regenerate with `just sqlc-gen` and commit the generated code (`just sqlc-verify` fails on a
stale one). Test queries whose behavior depends on ordering, locking, or limits.

```bash
just migrate-new add_notes_index
# Edit the up/down migration and add any required query under internal/external/db/queries.
just sqlc-gen
just migrate-up
```

**Don't:** hand-edit generated files, change schema outside a migration, or assume SQL defaults encode application-level
validation. Migrations are embedded for test schemas; production schema changes are applied by the `migrate-*` recipes or the
`migrate/migrate` image, never automatically on application startup.

sqlc reads migrations as its schema source, keeping generated types aligned with the migrated schema. Keep constraints in the
database as well as in the contract and the action: a limit of the API also needs a `CHECK`, so a write that does not come
through HTTP cannot bypass it. Make transformations explicit in SQL or in the action.

A `:one` query that finds no row answers `db.ErrNotFound`, so an action tells a missing row from a failure without importing the
driver. Several statements that must be atomic are one SQL statement, or a hand-written function of the repository that owns the
transaction (`embed.go` and `errors.go` are the hand-written files of that package): an action only has `*db.Queries`.
