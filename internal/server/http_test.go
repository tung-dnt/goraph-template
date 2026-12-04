package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tung-dnt/goraph-template/internal/external/db"
	"github.com/tung-dnt/goraph-template/pkg/config"
)

// secret is what a panic or an error holds that no client may ever read.
const secret = "pq: password authentication failed for user admin"

// testEcho is the Echo instance of the service, with no database behind it: the routes that these tests add, and
// the ones of the contract that never reach it, are all they call. env overrides keys of config.yaml. What the
// instance logs is in the returned buffer.
func testEcho(t *testing.T, env map[string]string) (*echo.Echo, *bytes.Buffer) {
	t.Helper()

	cfg, err := config.Load(func(key string) string { return env[key] }, "../../config")
	require.NoError(t, err)
	var logs bytes.Buffer
	e, err := newEcho(t.Context(), deps{cfg: cfg, logger: slog.New(slog.NewJSONHandler(&logs, nil)), queries: db.New(nil)})
	require.NoError(t, err)

	return e, &logs
}

func get(e *echo.Echo, path string, headers ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	return rec
}

// A panic anywhere below the middleware is a 500 problem that says nothing of it, and the log says what it was. What
// the value that was panicked with looks like does not change that.
func TestAPanicIsASanitized500Problem(t *testing.T) {
	for name, tc := range map[string]struct {
		panicked any
		logged   string // what the cause in the log has of it
	}{
		"a string":                      {secret, secret},
		"an error":                      {errors.New(secret), secret},
		"a value that looks like a 400": {echo.ErrBadRequest, "Bad Request"},
		"a value that looks like a 404": {echo.NewHTTPError(http.StatusNotFound, secret), secret},
		"a value that is not an error":  {map[string]string{"password": secret}, secret},
	} {
		e, logs := testEcho(t, nil)
		e.GET("/test/panic", func(*echo.Context) error { panic(tc.panicked) })

		rec := get(e, "/test/panic")

		require.Equal(t, http.StatusInternalServerError, rec.Code, name)
		assert.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"), name)
		assert.NotContains(t, rec.Body.String(), "password", name)
		assert.NotContains(t, rec.Body.String(), "goroutine", "%s: no stack trace", name)
		var p map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &p), name)
		assert.Equal(t, "Internal Server Error", p["title"], name)
		assert.Equal(t, rec.Header().Get("X-Request-Id"), p["requestId"], name)
		assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"), "%s: the failure has the headers of the service", name)

		assert.Contains(t, logs.String(), tc.logged, "%s: the cause is for the log", name)
		assert.Equal(t, 1, strings.Count(logs.String(), `"msg":"request failed"`), "%s: and is logged once", name)
		assert.Equal(t, 1, strings.Count(logs.String(), `"msg":"request"`), "%s: with one access line", name)
		assert.Contains(t, logs.String(), `"status":500`, name)
	}
}

// What a request calls runs inside the budget of its context, and when that runs out the answer is a 503 problem.
func TestARequestThatRunsOutOfBudgetIsA503Problem(t *testing.T) {
	e, _ := testEcho(t, map[string]string{"GO_HTTP_REQUESTTIMEOUT": "20ms"})
	e.GET("/test/slow", func(c *echo.Context) error {
		<-c.Request().Context().Done()

		return c.Request().Context().Err()
	})

	rec := get(e, "/test/slow")

	require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
	assert.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
	assert.NotContains(t, rec.Body.String(), "deadline")
}

// Every request has an id of the service's making: the one a client sends is not used.
func TestTheRequestIdIsTheServicesNotTheClients(t *testing.T) {
	e, logs := testEcho(t, nil)
	e.GET("/test/id", func(c *echo.Context) error { return c.String(http.StatusOK, "ok") })

	rec := get(e, "/test/id", "X-Request-Id", "forged\nid: 1")

	id := rec.Header().Get("X-Request-Id")
	assert.Len(t, id, 26)
	assert.Contains(t, logs.String(), `"requestId":"`+id+`"`)
	assert.NotContains(t, logs.String(), "forged")
}

// The secured operations of a contract are refused until a verifier is chosen, with a 401 and the challenge to
// authenticate, whatever credential comes with them; and the public ones of the same contract are not. A contract
// that is not the note's stands in for one with a secured operation, on the same middleware and error handler.
func TestASecuredOperationIsRefusedUntilAVerifierIsChosen(t *testing.T) {
	const contract = `
openapi: 3.1.0
info: {title: secured, version: "1"}
security: [{bearerAuth: []}]
paths:
  /test/secret:
    get:
      operationId: secret
      responses: {"200": {description: ok}}
  /test/open:
    get:
      operationId: open
      security: []
      responses: {"200": {description: ok}}
components:
  securitySchemes:
    bearerAuth: {type: http, scheme: bearer}
`
	spec, err := openapi3.NewLoader().LoadFromData([]byte(contract))
	require.NoError(t, err)
	e, _ := testEcho(t, nil)
	var ran []string
	handler := func(name string) echo.HandlerFunc {
		return func(c *echo.Context) error {
			ran = append(ran, name)

			return c.String(http.StatusOK, name)
		}
	}
	api := e.Group("/test", openapiValidator(spec))
	api.GET("/secret", handler("secret"))
	api.GET("/open", handler("open"))

	for name, headers := range map[string][]string{
		"no credentials": nil,
		"a bearer token": {"Authorization", "Bearer eyJhbGciOiJub25lIn0.e30."},
		"credentials of a scheme that is not declared": {"Authorization", "Basic dXNlcjpwYXNz"},
	} {
		rec := get(e, "/test/secret", headers...)

		require.Equal(t, http.StatusUnauthorized, rec.Code, "%s: %s", name, rec.Body.String())
		assert.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"), name)
		assert.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"), name)
		assert.NotContains(t, rec.Body.String(), "verifier", "%s: what is wrong inside is not public", name)
	}
	assert.Empty(t, ran, "the handler of a secured operation never ran")

	rec := get(e, "/test/open")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, []string{"open"}, ran, "a public operation is open")
}
