# Tests

Test behavior end to end first: exercise the real Echo router, the generated code and PostgreSQL with the request a client
makes, then implement the change. `internal/note/adapters/httpapi/handler_test.go` is the worked example.

## End-to-end tests

Tests of a domain live in the external test package of its adapter (`package httpapi_test`), and use `pkg/servertest`. The server
imports every adapter, so an in-package test that imports the server would be an import cycle. One `TestMain` starts the shared
real server, and loads the contract that every response is held to:

```go
var srv *servertest.Server

func TestMain(m *testing.M) {
    os.Exit(servertest.Main(m, func(s *servertest.Server) { srv = s }))
}
```

Drive the API with `srv.Get`, `srv.SendJSON(t, method, path, v)` (a string or `[]byte` is sent as it is, so a test can send
malformed JSON) and `srv.NewRequest` plus `srv.Do` for custom headers or a body of no known length. A `*servertest.Response` is
read whole: status, headers and body. `servertest.Decode[T]` reads a body; `servertest.AssertProblem(t, resp, status)` requires the
error shape every error has; `servertest.AssertMatchesContract(t, spec, resp)` requires that the response is one the contract
declares for its operation, as it was serialized. `srv.Queries` and `srv.DB` prepare or inspect rows. The tests of a package share
a database, so create uniquely named fixtures and compare counts only on a server of your own.

Use `servertest.Start(t, servertest.WithEnv(...))` for an isolated server and schema when a test must change the configuration
(`GO_HTTP_MAXBODYBYTES` for a body limit that a small body can hit), count all rows, or break the database. `srv.FailQuery(t, table,
query)` makes one real sqlc-named query fail with `"boom"`; `srv.HideRows(t, table, query)` makes it return no rows; `srv.Heal(t)`
removes the fault and `srv.Log()` exposes the server log. Prefer these faults to replacing the database or mocking handlers.

What a domain's tests cover: a valid request and the state it leaves; every way a request can break the contract (malformed JSON,
a field the contract does not name, a wrong type, a limit, a content type) is refused **before** the action, with nothing stored,
and the body of the problem never holds what the client sent; a body over the limit, by length and in chunks; a missing resource;
a business rule broken; a failing query is a sanitized 500 whose cause is in the log.

Tests of the server itself are in `internal/server`: `server_test.go` drives the real server (probes, unknown routes, 405,
headers, a failing query), and `http_test.go` builds the Echo instance without a database and adds a route of its own, to panic,
to wait out its budget, or to stand for a secured operation (a test contract with a secured and a public operation).

Tests need Docker for the process's first `postgres:17-alpine` testcontainer (`pkg/testdb`); each process uses a random schema.
Set `GO_DATABASE_TESTCONNECTION` to use an existing PostgreSQL test database instead (CI does).

## Unit tests and database behavior

Keep unit tests for pure functions and SQL-specific behavior in `internal/external/db`. The generic contract tests of the workflow
runtime and the worker live in leanflow. A query with a rule of its own (ordering, locking, a limit) needs a test proving that rule,
and the tests of a workflow's persistence need real PostgreSQL transactions and restarts, not a fake that echoes its inputs.

**Don't:** make tests pass by weakening assertions, replace real persistence with a fake, or assert only a status: assert the shape
of the body, the stored state and the log where they are the behavior.
