# ARCHITECTURE

A Go HTTP API on [Echo](https://echo.labstack.com) v5, contract-first with OpenAPI and oapi-codegen, PostgreSQL through
sqlc, laid out the way [goraph](https://github.com/tung-dnt/goraph) judges it. This file is the map. The quality bar is
[CONSTRAINTS.md](CONSTRAINTS.md); how to write each part is in [docs/conventions](docs/conventions/), chosen by
[AGENTS.md](AGENTS.md).

## Layout

```text
api/<domain>.openapi.yaml           the HTTP contract: the one authority for paths, schemas, statuses and security
api/<domain>.oapi-codegen.yaml      its generator config
cmd/api/                            entrypoint: calls server.Run
internal/<domain>/domain/           pure values, limits and errors
internal/<domain>/commands/         one file per business action that may write
internal/<domain>/queries/          one file per read-only action
internal/<domain>/workflows/        multi-step orchestration of actions, only when a domain needs one
internal/<domain>/adapters/httpapi/ api.gen.go (generated) and handler.go: the endpoints, each mapped to one action
internal/external/db/               migrations, SQL queries and the sqlc output: the repository
internal/server/                    Echo instance, middleware order, routes, lifecycle
internal/server/problem/            RFC 9457 errors: the central error handler
internal/shared/                    small pure helpers that every layer may import (requestid)
pkg/                                domain-independent mechanisms: config, postgres, testdb, servertest
.goraph/                            what goraph generates: policy, IR, lock, ownership (committed, never edited)
```

## Import rules

`just graph` has goraph judge these. `goraph.yaml` lists `note` as a hand-written domain, so it is judged like a generated one;
`cmd/` and `pkg/` are left out of the check.

| Package | May import | Effects |
|---|---|---|
| `domain` | `context`, `errors`, `time`, `internal/shared` | none: values and errors |
| `commands` | `context errors fmt maps math slices sort strconv strings time unicode unicode/utf8`, its `domain` and `queries`, `internal/shared`, `internal/external/db` | reads and writes through `*db.Queries`; no goroutine |
| `queries` | the same, but only its `domain`: never `commands` | reads only; no goroutine |
| `workflows` | its `domain`, `commands` and `queries`, `internal/shared`, `internal/external/db`, any standard or third-party package | moves its own state, sets the transaction |
| `adapters/**` | its `domain`, `commands`, `queries` and `workflows`, `internal/shared`, `internal/external/db`, any standard or third-party package | takes requests and dispatches one action; writes nothing itself |
| `internal/server/**` | any adapters, `internal/server/**`, `internal/external`, `internal/shared`, third-party packages | owns the process: listens, starts goroutines |
| `internal/external/db` | standard library, third-party packages | the database |

A domain never imports another domain; what two need goes in `internal/shared`, as pure code.

**Commands and queries are one processing layer** ([ADR 0003](docs/adr/0003-commands-queries-workflows.md)). An action
takes `context.Context`, domain values and `*db.Queries`, and answers with domain values and domain errors: never a row, a
status or an Echo type. A command may call a query for a supporting read; a query never calls a command. Several SQL
statements, validation and local helpers belong in one action; two independent business actions in a row belong in a
workflow. `commands` and `queries` have no `init` and no package-level `var`, which `just lint` enforces (goraph's ARC-021
and CON-008).

## A request

Echo runs the middleware of `internal/server/http.go`, outermost first, then the validator of the contract on the contract's
routes, then the generated strict wrapper, then `adapters/httpapi/handler.go`, which calls one action.

| # | Middleware | Why here |
|---|---|---|
| 1 | request id | made by the server, never taken from the client; in `X-Request-Id`, the context and every log line |
| 2 | access log | one JSON line per request: method, route pattern, status, duration, id. It runs the error handler itself, so it logs the status the client got |
| 3 | recover | a panic becomes an error; it is answered with a 500 whatever it panicked with |
| 4 | security headers | `nosniff`, `no-store`, `no-referrer`, on every response, failures included |
| 5 | context timeout | the budget of the request (`http.requestTimeout`): the database call runs inside it, and running out is a 503 |
| 6 | body limit | `http.maxBodyBytes`, on `Content-Length` and on the bytes read; in front of the validator, so that it never reads more |
| 7 | OpenAPI validator | path, method, parameters, content type, body (a field the contract does not name is refused) and the security requirements |

`/healthz` (liveness) and `/readyz` (readiness: the database answers) are outside the contract, behind 1 to 6. The router
answers an unknown path with a 404, and a method the path does not have with a 405 and `Allow`. Echo lets a parameter at the
end of a path take the rest of it, so `/notes/1/comments` reaches the route of a note and the validator, which knows the
contract, answers 404.

## Errors

Every error body is one shape, RFC 9457 `application/problem+json`: `type` (`about:blank`), `title`, `status`, a `detail` that
is a sentence of the server's, and `requestId`; it is `components.schemas.Problem` of the contract. Two things write it:

- the **adapter**, for the failures its contract declares, as typed responses: a missing note is the 404, a note that breaks a
  rule the contract cannot say (a title of spaces) is the 422 with the rule as its detail;
- the **central error handler** (`internal/server/problem`), for the rest: the router's 404 and 405, the validator's 400, 413
  and 415, the 401 of a secured route, the 503 of a request that ran out of time, and any unexpected error as a 500.

The text of an error is never public: the handler words each status itself, and logs the cause of a 5xx once, with the request
id. A 400 says that the request does not match the contract, and not where, because the validator's text holds what the
client sent. To say where, read the JSON pointers and keywords of its schema errors, never their values.

## Authentication

The contract declares one `bearerAuth` scheme and secures every operation by default. The note operations opt out with
`security: []`, on purpose. **No credential verifier ships**: `authenticate` in `internal/server/openapi.go` answers 401 with
`WWW-Authenticate: Bearer` to every secured operation, so a route that needs a principal is never open for want of one.

To secure an operation, drop its `security: []`, then make `authenticate` verify the credential with your identity provider (for
a JWT: signature, algorithm, issuer, audience, expiry, keys with a bounded refresh), put the typed principal in the request
context and return nil. Do any I/O in the context of `in.RequestValidationInput.Request`: the `ctx` that function is given has
no deadline. Commands and queries check resource and tenant permissions themselves, since a worker enters below HTTP.

## Limits

In `config/config.yaml`, each overridable as `GO_HTTP_<KEY>`; a zero is refused at startup, because `http.Server` reads it as no
limit. `readHeaderTimeout` 5s, `readTimeout` 15s, `writeTimeout` 20s, `idleTimeout` 60s, `maxHeaderBytes` 32 KiB, `maxBodyBytes`
2 MiB, `requestTimeout` 10s, `shutdownTimeout` 15s. They suit a short JSON API: tune them against the gateway and the payloads.

## OpenAPI 3.1

The contract is OpenAPI 3.1.0, which the pinned oapi-codegen v2.9.0, kin-openapi and echo-v5-middleware v0.3.0 load, validate
against and generate from. Two things of that toolchain show: the validator hands its 3.1 schema failures to the middleware as
a bare list, so a 400 cannot name the parameter or field; and the `encoding/json/v2` of the Go in `go.mod` makes it refuse an
object that names a member twice. Change the dialect only by an ADR.

## Left out on purpose

None of these is on by default. Add one when its condition holds, where the table says, with a test.

| Add | When | Where |
|---|---|---|
| CORS | a browser calls the API from another origin | after the security headers, before the timeout, so a preflight is answered before validation; exact origins |
| CSRF | browsers send credentials by themselves (a session cookie) | before the validator, on the mutating routes |
| Rate limit | abuse protection, or a quota per principal | coarse before the body limit; per principal after `authenticate`; shared storage across replicas |
| Compression | a measured benefit | after the security headers; set thresholds; leave errors alone |
| OpenTelemetry | a collector exists | `echo-otel/v5`, right after the request id; one metrics path |
| Idempotency | a client retries a mutation | in the command or workflow, with a stored key |

Behind a proxy, set the client IP and scheme extraction of the `echo.Config` for the real topology: forwarded headers are not
believed because they are present.

## Add a domain, remove the example

`internal/note` is the example, and the only domain. To add one: `api/<d>.openapi.yaml` and `.oapi-codegen.yaml`, the packages
above under `internal/<d>/`, its tables in `internal/external/db`, the domain in `architecture.domains` of `goraph.yaml` (or a spec
under `specs/`), its contract mounted in `internal/server/http.go` in a group of its own (with the validator's `Prefix` if its
paths are relative), and tests through `pkg/servertest`. To remove `note`, see the [README](README.md#remove-the-note-example).
