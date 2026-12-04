# _(project name)_

_(One paragraph: what this service does, for whom, and what it is not.)_

Built on the [goraph-template](https://github.com/tung-dnt/goraph-template): a Go HTTP API (Echo v5, OpenAPI, sqlc) that is a
[goraph](https://github.com/tung-dnt/goraph) workspace. Architecture and layout: [ARCHITECTURE.md](ARCHITECTURE.md). Quality
gates: [CONSTRAINTS.md](CONSTRAINTS.md).

## Start a project

The template is for goraph workspaces: let goraph clone it, instead of using GitHub's **Use this template** by hand.

```bash
go run github.com/tung-dnt/goraph/cmd/goraph@latest init github.com/acme/hrm ./hrm
cd hrm
```

`init` clones the template, renames its module (`go.mod`, every `*.go`, `goraph.yaml`) and its app word `goraphtemplate` (database,
Docker Compose, `justfile`, CI) to the last segment of your module, records the template commit in `goraph.yaml`, pins goraph as a
Go tool, and generates `.goraph/`. It leaves the example `note` domain in place; [remove it](#remove-the-note-example) once your
own domain exists. Then set the owner and date in `CONSTRAINTS.md` and fill in the sections of this file marked with parentheses.

## Implementation recipes

| Change | Guide |
|---|---|
| Layout, import rules, the request path, errors, authentication | [ARCHITECTURE](ARCHITECTURE.md) |
| An endpoint: contract, generated code, adapter | [HTTP adapters](docs/conventions/http-adapters.md) |
| Migrations, queries, the repository | [Data](docs/conventions/data.md) |
| Multi-step state, approval, retries or recovery | [Workflows](docs/conventions/workflow.md) · [`leanflow/workflow`](https://github.com/tung-dnt/leanflow/tree/main/workflow) |
| Background callbacks, wake/deadline/tick and shutdown | [Background work](docs/conventions/background-work.md) · [`leanflow/worker`](https://github.com/tung-dnt/leanflow/tree/main/worker) |
| Tests | [Testing](docs/conventions/testing.md) |
| A feature from a spec | the [goraph skill](.omp/skills/goraph/SKILL.md) |

Inspect `pkg/` before implementing a reusable mechanism. The template supplies the runtimes, not an application-specific job queue
or persistence adapter; the example note API is plain commands and queries.

## Getting started

You need Go (the version of `go.mod`), Docker, [just](https://github.com/casey/just) and golangci-lint v2.14.0 on your `PATH`
(`brew install just golangci-lint`): `just lint` builds goraph's copy of golangci-lint with it.

```bash
just install     # Go modules + the tools pinned in go.mod (sqlc, air, oapi-codegen, goraph, govulncheck) + the golangci-lint with goraph's rules
just db-up       # start PostgreSQL for `just run` (not needed for `just test`)
just migrate-up  # apply the schema migrations
just run         # run the API on :8000
just watch       # run with air, rebuilding on change
just             # every recipe
```

```bash
curl -s localhost:8000/readyz
curl -s -X POST localhost:8000/notes -H 'Content-Type: application/json' -d '{"title":"Groceries","body":"milk, eggs"}'
curl -s 'localhost:8000/notes?limit=10'
curl -s localhost:8000/notes/1
```

```bash
just test    # go test -race ./... (PostgreSQL comes from testcontainers, so Docker must be running)
just check   # SQL, API contract, lint, vulnerabilities, secrets, dependencies, graph, tests and build
```

`just lint` builds `./tmp/golangci-lint-goraph` the first time (and when `.custom-gcl.yml` or golangci-lint changes). Plain
`golangci-lint run` cannot read `.golangci.yml`: the config names goraph's linter, which only that binary has.

## Domains

_(One row per domain under `internal/`, and what it owns. Which package may import which is held by goraph (`just graph`), not here.)_

| Domain | Owns |
|---|---|
| `note` | the template's example domain: post, read and list notes |

## Remove the note example

Add your first real domain by copying the shape of `internal/note` ([ARCHITECTURE](ARCHITECTURE.md#add-a-domain-remove-the-example)),
then remove the example's pieces in the same change:

- `internal/note/`, `api/note.openapi.yaml` and `api/note.oapi-codegen.yaml`;
- `note` from `architecture.domains` in `goraph.yaml`, or the whole list when none is left; then `go tool goraph generate`;
- the migration `000001_notes`, `internal/external/db/queries/notes.sql`, `internal/external/db/notes_test.go` and the generated
  `notes.sql.go`; your own migration and queries bring `models.go` and the rest back with `just sqlc-gen`;
- the `note` lines of `internal/server/http.go`: the contract, the validator group and the registration, which become your own;
- the tests that name notes: the failing-query test of `internal/server/server_test.go` needs a table and a query of yours.

Then `just check`.

## Configuration

Configuration is `config/config.yaml`, and every key is overridable as `GO_<SECTION>_<KEY>` (`GO_HTTP_PORT`,
`GO_HTTP_MAXBODYBYTES`, `GO_DATABASE_CONNECTION`, ...). Secrets go in an untracked `.env` (`cp .env.example .env`): `just` exports
every variable in it to the commands it runs. In production, set the same variables in the deploy platform's environment instead;
`.env` is excluded from the Docker build context. The limits of the server, with their defaults, are in
[ARCHITECTURE](ARCHITECTURE.md#limits).

_(The project's own keys and third-party services: name, what it is for, where its secret lives.)_

## Deploying

`Dockerfile` builds a static binary of `cmd/api` into a `scratch` image (non-root, CA certificates and zoneinfo included, no assets).
Run it with `GO_APP_ENVIRONMENT=prod` and `GO_DATABASE_CONNECTION`. `/healthz` is liveness and `/readyz` readiness: it asks the
database. Behind a reverse proxy, keep the app's port reachable from the proxy alone, and set the IP and scheme extraction of the
Echo instance for it: forwarded headers are not believed because they are present.

_(Where it runs, how a release goes out, how the schema is migrated there (`just migrate-up` or the `migrate/migrate` image, never on
startup), and who to call.)_

## Runbooks

_(What to do when it breaks: one heading per alert or known failure.)_

## Decisions

Architecture decisions are in [docs/adr](docs/adr/). Add one per decision that someone would otherwise undo.
