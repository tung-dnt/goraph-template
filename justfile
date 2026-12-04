# Local secrets live in an untracked .env, see .env.example. Every variable in it is exported to the
# commands just runs (run, watch, test...), so the app picks them up as GO_* overrides. An absent file
# is fine: config/config.yaml holds a working local configuration.
set dotenv-load

# Comment lines inside a recipe are notes for the reader, not commands to echo.
set ignore-comments

# Where the golang-migrate migration files live. sqlc reads the same directory as its schema source.
migrations_dir := "internal/external/db/migrations"

# Where sqlc writes the generated Go code (sqlc.yaml `out`). Generated, committed, never hand-edited.
sqlc_out := "internal/external/db"

# Connection string used by the golang-migrate CLI recipes. Override to point at another environment,
# ie: DATABASE_URL="postgres://..." just migrate-up
database_url := env("DATABASE_URL", "postgres://goraphtemplate:goraphtemplate@localhost:5432/goraphtemplate?sslmode=disable")

# The golang-migrate CLI needs its database driver selected at compile time via a build tag, which
# `go tool` cannot pass. It is therefore run with `go run -tags pgx5` instead — still pinned to the
# github.com/golang-migrate/migrate/v4 version in go.mod, and using the same pgx/v5 driver the app
# itself registers in pkg/postgres/migrate.go. That driver is registered under the `pgx5://` scheme.
migrate := "go run -tags pgx5 github.com/golang-migrate/migrate/v4/cmd/migrate"
migrate_url := replace(database_url, "postgres://", "pgx5://")

# golangci-lint with goraph's rules, built from .custom-gcl.yml by `golangci-lint custom`. Plain golangci-lint cannot
# read .golangci.yml: the config names the `goraph` linter, which only this binary has.
golangci := "./tmp/golangci-lint-goraph"

# Scanners are pinned and run with go run, so nothing has to be installed first.
gitleaks := "go run github.com/zricethezav/gitleaks/v8@v8.30.1"
osv_scanner := "go run github.com/google/osv-scanner/v2/cmd/osv-scanner@v2.7.0"

# Print the recipes
help:
    @just --list --unsorted

# Install all dependencies
install: deps-install lint-build

# Download the Go modules and pre-build the tools pinned in go.mod
deps-install:
    go mod download
    go build -o ./tmp/tools/ tool

# Start PostgreSQL via Docker
db-up:
    docker compose up -d postgres

# Stop PostgreSQL
db-down:
    docker compose down

# Alias of sqlc-gen
sqlc: sqlc-gen

# Generate type-safe Go code from the SQL queries
sqlc-gen:
    go tool sqlc generate

# Lint the SQL queries
sqlc-vet:
    go tool sqlc vet

# Fail if the committed sqlc output is stale (sqlc verify needs sqlc Cloud, so regenerate and diff instead)
sqlc-verify: sqlc-gen
    # internal/external/db also holds the migrations, the queries, embed.go, errors.go and hand-written tests, so only the generated Go is checked.
    git diff --exit-code -- '{{sqlc_out}}/*.go' ':(exclude){{sqlc_out}}/*_test.go' ':(exclude){{sqlc_out}}/embed.go' ':(exclude){{sqlc_out}}/errors.go'
    # A generated file that is not committed yet is drift too, and git diff does not see it.
    test -z "$(git status --porcelain -- '{{sqlc_out}}/*.go' ':(exclude){{sqlc_out}}/*_test.go' ':(exclude){{sqlc_out}}/embed.go' ':(exclude){{sqlc_out}}/errors.go')"

# Generate the HTTP models, the strict server and the embedded contract of every api/*.openapi.yaml with oapi-codegen
api-gen:
    #!/bin/sh
    set -eu
    for spec in api/*.openapi.yaml; do
        go tool oapi-codegen -config "${spec%.openapi.yaml}.oapi-codegen.yaml" "$spec"
    done

# Fail if the committed oapi-codegen output is stale: regenerate it and diff, untracked output included
api-verify: api-gen
    git diff --exit-code -- 'internal/*/adapters/*/*.gen.go'
    test -z "$(git status --porcelain -- 'internal/*/adapters/*/*.gen.go')"

# Create a new migration (ie, just migrate-new add_posts)
migrate-new name:
    {{migrate}} create -ext sql -dir {{migrations_dir}} -seq {{name}}

# Apply all pending migrations
migrate-up:
    {{migrate}} -path {{migrations_dir}} -database "{{migrate_url}}" up

# Roll back the most recent migration
migrate-down:
    {{migrate}} -path {{migrations_dir}} -database "{{migrate_url}}" down 1

# Clear a dirty migration state (ie, just migrate-force 1)
migrate-force version:
    {{migrate}} -path {{migrations_dir}} -database "{{migrate_url}}" force {{version}}

# Run the application
run:
    go run ./cmd/api

# Run the application and watch for changes with air to automatically rebuild
watch:
    go tool air

# Run all tests with the race detector (PostgreSQL comes from testcontainers, so Docker must be running)
test:
    go test -race ./...

# Build the golangci-lint that carries goraph's rules, unless it is there and newer than .custom-gcl.yml and golangci-lint
lint-build:
    #!/bin/sh
    set -eu
    if [ ! -x {{golangci}} ] || [ .custom-gcl.yml -nt {{golangci}} ] || [ "$(command -v golangci-lint)" -nt {{golangci}} ]; then
        golangci-lint custom
    fi

# Lint the Go code with golangci-lint and goraph's rules (see .golangci.yml)
lint: lint-build
    {{golangci}} run

# Scan the Go dependencies and the code paths that reach them for known vulnerabilities
vuln:
    go tool govulncheck ./...

# Scan the repository and its history for secrets
secrets:
    {{gitleaks}} git --redact --no-banner

# Scan the Go dependencies for known vulnerabilities
deps:
    {{osv_scanner}} scan source -r .

# Validate the graph, check that its generated files are what it generates, and judge the architecture
graph:
    go tool goraph validate
    go tool goraph generate --check
    go tool goraph report

# Everything CI and a finished task must pass
check: sqlc-verify sqlc-vet api-verify lint vuln secrets deps graph test build

# Check for direct dependency updates
check-updates:
    go list -u -m -f '{{{{if not .Indirect}}{{{{.}}{{{{end}}' all | grep "\["

# Compile the application binary
build:
    go build -o ./tmp/api ./cmd/api
