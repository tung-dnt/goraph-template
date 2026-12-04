---
name: verify
description: Verify this service's HTTP API by hand against a real server and a disposable PostgreSQL; use after a change to a contract, an adapter, the middleware, the error handling, a query or the config.
---

# Verify the API

`just test` already drives the real router, the generated code and PostgreSQL. This skill is the same check by hand, from outside
the process, for a change that touches what a client sees: the contract, an adapter, the middleware order, the problem responses,
a limit. It uses a throwaway database and its own port, never a development database.

## Launch

From the repository root, with Docker running. The server is the built binary, so that the PID you stop is the server's.

```sh
docker info --format '{{.ServerVersion}}'                      # doctor: Docker answers
DB=$(docker run -d --rm -e POSTGRES_USER=verify -e POSTGRES_PASSWORD=verify -e POSTGRES_DB=verify -p 5432 postgres:17-alpine)
ADDR=$(docker port "$DB" 5432/tcp | head -1)   # where Docker published it: not localhost when the daemon is remote
URL="postgres://verify:verify@$ADDR/verify?sslmode=disable"
until docker exec "$DB" pg_isready -h 127.0.0.1 -U verify -d verify >/dev/null 2>&1; do sleep 1; done   # TCP: the image first runs a socket-only server
DATABASE_URL="$URL" just migrate-up
just build
GO_DATABASE_CONNECTION="$URL" GO_HTTP_PORT=18000 ./tmp/api >/tmp/verify-api.log 2>&1 &
SERVER=$!
until curl -fsS localhost:18000/readyz >/dev/null 2>&1; do kill -0 "$SERVER" || exit 1; sleep 1; done
```

A server that stops before `/readyz` answers has failed: read `/tmp/verify-api.log`.

## Drive

Read [the feature map](features/README.md) for the endpoints and [notes](features/notes.md) for the requests and what each must
answer. Use `curl -si` so that the status line and the headers are in what you read. Check the happy path first, then every kind of
failure: each one must be an `application/problem+json` body with the `requestId` of its `X-Request-Id`, no text of what you sent,
no text of any error, and the headers of the service (`X-Content-Type-Options: nosniff`, `Cache-Control: no-store`,
`Referrer-Policy: no-referrer`).

## Evidence

Quote the status line, the headers that matter and the body of each request you made. Then read the server log: one JSON `request`
line per request, with the route **pattern** (`/notes/:id`) and never the URI, a header or a body, and, for a 5xx only, one
`request failed` line with the cause. A `500` you did not provoke is a failure, whatever else passed. When the change touched the
contract, also run `just api-verify`; when it touched a limit, restart with the override
(`GO_HTTP_MAXBODYBYTES=4096 GO_DATABASE_CONNECTION="$URL" GO_HTTP_PORT=18000 ./tmp/api`) and repeat the request that hits it.

## Cleanup

```sh
kill "$SERVER"; wait "$SERVER" 2>/dev/null
docker stop "$DB"
rm -f /tmp/verify-api.log
```

Do not kill processes by name, and do not touch the development database (`just db-up`): this run had its own.
