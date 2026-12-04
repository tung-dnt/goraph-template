package server_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tung-dnt/goraph-template/internal/external/db"
	"github.com/tung-dnt/goraph-template/internal/note/adapters/httpapi"
	"github.com/tung-dnt/goraph-template/pkg/servertest"
)

func TestProbes(t *testing.T) {
	for _, path := range []string{"/healthz", "/readyz"} {
		resp := srv.Get(t, path)

		assert.Equal(t, http.StatusOK, resp.StatusCode, path)
		assert.Equal(t, "ok", resp.String(), path)
		assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"), path)
	}
}

// A route that no operation of the contract has is a 404 problem, whatever the method, and what it says is a
// sentence of the server's, never the path that was asked for.
func TestUnknownRoutesAreNotFoundProblems(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete} {
		for _, path := range []string{"/there-is-no-such-route", "/", "/admin/..%2f..%2fetc/passwd"} {
			p := servertest.AssertProblem(t, srv.SendJSON(t, method, path, nil), http.StatusNotFound)

			assert.NotContains(t, p.Detail, "there-is-no-such-route", "%s %s", method, path)
		}
	}

	// Echo's router lets a parameter at the end of a path take the rest of it, so these reach the route of a note,
	// and the validator, which knows the contract, is what answers that there is no such operation.
	for _, path := range []string{"/notes/", "/notes/1/comments"} {
		servertest.AssertProblem(t, srv.Get(t, path), http.StatusNotFound)
	}
}

// A method that the path does not have is a 405 problem, and the response says which ones it has.
func TestAWrongMethodIsAMethodNotAllowedProblem(t *testing.T) {
	for _, tc := range []struct{ method, path, allowed string }{
		{http.MethodDelete, "/notes", "GET"},
		{http.MethodPut, "/notes", "POST"},
		{http.MethodPatch, "/notes/1", "GET"},
		{http.MethodPost, "/notes/1", "GET"},
		{http.MethodPost, "/healthz", "GET"},
	} {
		resp := srv.SendJSON(t, tc.method, tc.path, nil)

		servertest.AssertProblem(t, resp, http.StatusMethodNotAllowed)
		assert.Contains(t, resp.Header.Get("Allow"), tc.allowed, "%s %s", tc.method, tc.path)
	}
}

// What the service puts on every response, the failures included, and the id of the request, which is the service's
// own and not the one a client sends.
func TestEveryResponseHasTheHeadersOfTheService(t *testing.T) {
	for _, path := range []string{"/notes", "/notes/9223372036854775807", "/notes?limit=0", "/there-is-no-such-route", "/healthz"} {
		req := srv.NewRequest(t, http.MethodGet, path, nil)
		req.Header.Set("X-Request-Id", "from-the-client")

		resp := srv.Do(t, req)

		assert.Len(t, resp.Header.Get("X-Request-Id"), 26, path)
		assert.NotEqual(t, "from-the-client", resp.Header.Get("X-Request-Id"), path)
		assert.Equal(t, "nosniff", resp.Header.Get("X-Content-Type-Options"), path)
		assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"), path)
		assert.Equal(t, "no-referrer", resp.Header.Get("Referrer-Policy"), path)
	}
}

// A query that fails is a 500 problem that says nothing of the failure, and the log says what it was, once, with the
// id of the request that the client was given.
func TestAFailingQueryIsASanitizedProblemAndTheLogSaysWhy(t *testing.T) {
	own := servertest.Start(t)
	spec, err := httpapi.GetSpec()
	require.NoError(t, err)
	_, err = own.Queries.CreateNote(t.Context(), db.CreateNoteParams{Title: "a row for the query to read", Body: ""})
	require.NoError(t, err)
	own.FailQuery(t, "notes", "ListNotes")

	logged := len(own.Log())
	resp := own.Get(t, "/notes")

	servertest.AssertMatchesContract(t, spec, resp)
	p := servertest.AssertProblem(t, resp, http.StatusInternalServerError)
	assert.NotContains(t, resp.String(), "boom", "the failure is for the log, not the client")
	assert.NotContains(t, resp.String(), "list notes")
	log := own.Log()[logged:]
	assert.Contains(t, log, "list notes")
	assert.Contains(t, log, "boom")
	assert.Equal(t, 1, strings.Count(log, `"msg":"request failed"`))
	assert.Contains(t, log, `"requestId":"`+p.RequestID+`"`)
	assert.Contains(t, log, `"route":"/notes"`, "the access line names the route, not the URI")
	assert.Contains(t, log, `"status":500`)
}
