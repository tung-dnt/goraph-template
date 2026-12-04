package httpapi_test

import (
	"crypto/rand"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tung-dnt/goraph-template/internal/external/db"
	"github.com/tung-dnt/goraph-template/internal/note/adapters/httpapi"
	"github.com/tung-dnt/goraph-template/internal/note/domain"
	"github.com/tung-dnt/goraph-template/pkg/servertest"
)

// srv is the real server that these tests drive: server.Run, over a real PostgreSQL, started once for all of them.
// spec is the contract that every response is held to.
var (
	srv  *servertest.Server
	spec *openapi3.T
)

func TestMain(m *testing.M) {
	var err error
	if spec, err = httpapi.GetSpec(); err != nil {
		fmt.Fprintln(os.Stderr, "the embedded contract:", err)
		os.Exit(1)
	}

	os.Exit(servertest.Main(m, func(s *servertest.Server) { srv = s }))
}

// unique is a title that no other note has: the tests share a database.
func unique(prefix string) string {
	return prefix + " " + strings.ToLower(rand.Text())
}

// send makes the request on s, and requires that the response is one the contract declares for it.
func send(t *testing.T, s *servertest.Server, method, path string, v any) *servertest.Response {
	t.Helper()

	resp := s.SendJSON(t, method, path, v)
	servertest.AssertMatchesContract(t, spec, resp)

	return resp
}

// post posts a note on s.
func post(t *testing.T, s *servertest.Server, title, body string) *servertest.Response {
	t.Helper()

	return send(t, s, http.MethodPost, "/notes", map[string]string{"title": title, "body": body})
}

// countNotes is how many notes the database of s holds: what a request that must change nothing leaves as it was.
func countNotes(t *testing.T, s *servertest.Server) int64 {
	t.Helper()

	n, err := s.Queries.CountNotes(t.Context())
	require.NoError(t, err)

	return n
}

func TestCreateNote__AValidNoteIsStoredAndFoundWhereTheResponseSays(t *testing.T) {
	title := unique("Groceries")

	created := post(t, srv, "  "+title+"  ", "milk\neggs 🛒")

	require.Equal(t, http.StatusCreated, created.StatusCode, created.String())
	assert.Equal(t, "application/json", created.Header.Get("Content-Type"))
	note := servertest.Decode[httpapi.Note](t, created.Body)
	assert.Equal(t, title, note.Title, "the title is kept without the spaces around it")
	assert.Equal(t, "milk\neggs 🛒", note.Body)
	assert.Positive(t, note.Id)
	assert.False(t, note.CreatedAt.IsZero())
	assert.Equal(t, fmt.Sprintf("/notes/%d", note.Id), created.Header.Get("Location"))

	found := send(t, srv, http.MethodGet, created.Header.Get("Location"), nil)

	require.Equal(t, http.StatusOK, found.StatusCode, found.String())
	got := servertest.Decode[httpapi.Note](t, found.Body)
	assert.Equal(t, note.Id, got.Id)
	assert.Equal(t, note.Title, got.Title)
	assert.Equal(t, note.Body, got.Body)
	assert.True(t, note.CreatedAt.Equal(got.CreatedAt), "what was stored is what was answered")
}

// What is posted is text: it is stored and given back as it is, never interpreted.
func TestCreateNote__TextIsStoredAsText(t *testing.T) {
	title := unique("<b>bold</b>")

	resp := post(t, srv, title, `<script>alert("x")</script>`)

	require.Equal(t, http.StatusCreated, resp.StatusCode, resp.String())
	got := servertest.Decode[httpapi.Note](t, resp.Body)
	assert.Equal(t, title, got.Title)
	assert.Equal(t, `<script>alert("x")</script>`, got.Body)
	assert.Equal(t, "nosniff", resp.Header.Get("X-Content-Type-Options"))
}

func TestCreateNote__ATitleOfSpacesIsUnprocessableAndStoresNothing(t *testing.T) {
	before := countNotes(t, srv)

	resp := post(t, srv, "   \t ", "a body")

	p := servertest.AssertProblem(t, resp, http.StatusUnprocessableEntity)
	assert.Contains(t, p.Detail, "title must not be blank", "the business rule is what the adapter says")
	assert.Equal(t, before, countNotes(t, srv))
}

func TestCreateNote__ALimitIsCountedInCharactersNotBytes(t *testing.T) {
	resp := post(t, srv, strings.Repeat("é", domain.MaxTitle), strings.Repeat("🛒", domain.MaxBody))
	require.Equal(t, http.StatusCreated, resp.StatusCode, resp.String())

	servertest.AssertProblem(t, post(t, srv, strings.Repeat("é", domain.MaxTitle+1), ""), http.StatusBadRequest)
	servertest.AssertProblem(t, post(t, srv, "t", strings.Repeat("🛒", domain.MaxBody+1)), http.StatusBadRequest)
}

// A request that does not match the contract never reaches the action: nothing is stored, and the answer is a problem
// that says that the request is wrong and never repeats what it held.
func TestCreateNote__ARequestThatBreaksTheContractIsRefusedBeforeTheAction(t *testing.T) {
	const canary = "canary-5b1d9e"

	for name, payload := range map[string]string{
		"malformed JSON":                     `{"title": "` + canary,
		"not an object":                      `["` + canary + `"]`,
		"a field the contract does not name": `{"title":"x","body":"","isAdmin":true,"note":"` + canary + `"}`,
		"fields the server owns":             `{"title":"x","body":"","id":7,"createdAt":"2000-01-01T00:00:00Z"}`,
		"a wrong type":                       `{"title":["` + canary + `"],"body":""}`,
		"a title over the limit":             `{"title":"` + strings.Repeat("x", domain.MaxTitle+1) + `","body":"` + canary + `"}`,
		"an empty title":                     `{"title":"","body":"` + canary + `"}`,
		"a missing field":                    `{"title":"` + canary + `"}`,
		"a member in another case":           `{"Title":"` + canary + `","body":""}`,
		"a null":                             `{"title":null,"body":"` + canary + `"}`,
		"an empty body":                      ``,
	} {
		before := countNotes(t, srv)

		resp := send(t, srv, http.MethodPost, "/notes", payload)

		p := servertest.AssertProblem(t, resp, http.StatusBadRequest)
		assert.NotContains(t, resp.String(), canary, "%s: what the client sent is not echoed", name)
		assert.NotContains(t, resp.String(), "isAdmin", "%s: nor is the name of a field it made up", name)
		assert.Contains(t, p.Detail, "API contract", name)
		assert.Equal(t, before, countNotes(t, srv), "%s: nothing is stored", name)
	}
}

// A member named twice is refused: this toolchain decodes JSON with encoding/json/v2, which the validator asks to
// reject duplicate names. Where the validator reads the last one instead, the handler binds the value the validator
// read, so either way the note that is stored is never one the validator did not see.
func TestCreateNote__ADuplicateMemberIsRefusedAndNothingIsStored(t *testing.T) {
	before := countNotes(t, srv)

	for _, payload := range []string{
		`{"title":"first","title":"` + unique("second") + `","body":""}`,
		`{"title":"` + unique("valid") + `","title":"","body":""}`,
		`{"title":"x","body":"a","body":"b"}`,
	} {
		resp := send(t, srv, http.MethodPost, "/notes", payload)

		servertest.AssertProblem(t, resp, http.StatusBadRequest)
		assert.Equal(t, before, countNotes(t, srv), payload)
	}
}

func TestCreateNote__AnotherContentTypeIsUnsupported(t *testing.T) {
	before := countNotes(t, srv)

	for name, contentType := range map[string]string{
		"text":            "text/plain",
		"a form":          "application/x-www-form-urlencoded",
		"no content type": "",
	} {
		req := srv.NewRequest(t, http.MethodPost, "/notes", strings.NewReader(`{"title":"x","body":""}`))
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}

		resp := srv.Do(t, req)
		servertest.AssertMatchesContract(t, spec, resp)

		servertest.AssertProblem(t, resp, http.StatusUnsupportedMediaType)
		assert.Equal(t, before, countNotes(t, srv), name)
	}
}

// A body over the limit is refused with a 413, and nothing is stored, whether the client says how long it is or
// sends it in chunks and the server finds out as it reads. The server of this test has a small limit, and the body a
// size that the server reads and drops before it answers, so the client always reads the answer.
func TestCreateNote__ABodyOverTheLimitIsRefusedBeforeTheAction(t *testing.T) {
	const limit = 4096
	own := servertest.Start(t, servertest.WithEnv("GO_HTTP_MAXBODYBYTES", fmt.Sprint(limit)))
	oversized := `{"title":"x","body":"` + strings.Repeat("a", 16*limit) + `"}`

	t.Run("by its length", func(t *testing.T) {
		resp := send(t, own, http.MethodPost, "/notes", oversized)

		servertest.AssertProblem(t, resp, http.StatusRequestEntityTooLarge)
		assert.Zero(t, countNotes(t, own))
	})

	t.Run("as it is read", func(t *testing.T) {
		// No length: the body is sent in chunks, and only reading it tells how much there is.
		req := own.NewRequest(t, http.MethodPost, "/notes", io.NopCloser(strings.NewReader(oversized)))
		req.Header.Set("Content-Type", "application/json")
		require.Equal(t, int64(0), req.ContentLength)

		resp := own.Do(t, req)
		servertest.AssertMatchesContract(t, spec, resp)

		servertest.AssertProblem(t, resp, http.StatusRequestEntityTooLarge)
		assert.Zero(t, countNotes(t, own))
	})

	t.Run("a body under the limit is served", func(t *testing.T) {
		resp := post(t, own, "x", strings.Repeat("a", limit/2))

		require.Equal(t, http.StatusCreated, resp.StatusCode, resp.String())
		assert.Equal(t, int64(1), countNotes(t, own))
	})
}

func TestGetNote__AMissingNoteIsANotFoundProblemOfTheAdapter(t *testing.T) {
	resp := send(t, srv, http.MethodGet, "/notes/9223372036854775807", nil)

	p := servertest.AssertProblem(t, resp, http.StatusNotFound)
	assert.Equal(t, "No note has that id.", p.Detail)
}

func TestGetNote__AnIdThatIsNoPositiveNumberIsABadRequest(t *testing.T) {
	for _, id := range []string{"0", "-1", "abc", "1.5", "99999999999999999999"} {
		servertest.AssertProblem(t, send(t, srv, http.MethodGet, "/notes/"+id, nil), http.StatusBadRequest)
	}
}

func TestListNotes__NewestFirstInPagesThatAreBounded(t *testing.T) {
	own := servertest.Start(t)
	var ids []int64
	for i := range domain.DefaultLimit + 1 {
		n, err := own.Queries.CreateNote(t.Context(), db.CreateNoteParams{Title: fmt.Sprintf("Note %02d", i), Body: ""})
		require.NoError(t, err)
		ids = append(ids, n.ID)
	}
	list := func(query string) httpapi.NoteList {
		t.Helper()

		resp := send(t, own, http.MethodGet, "/notes"+query, nil)
		require.Equal(t, http.StatusOK, resp.StatusCode, resp.String())

		return servertest.Decode[httpapi.NoteList](t, resp.Body)
	}
	idsOf := func(l httpapi.NoteList) []int64 {
		out := []int64{}
		for _, n := range l.Items {
			out = append(out, n.Id)
		}

		return out
	}

	first := list("")
	assert.Len(t, first.Items, domain.DefaultLimit, "a page is domain.DefaultLimit notes when the client does not say")
	assert.Equal(t, int64(len(ids)), first.Total, "the total is how many there are, not how many the page holds")
	assert.Equal(t, ids[len(ids)-1], first.Items[0].Id, "the newest is first")

	assert.Equal(t, []int64{ids[2], ids[1]}, idsOf(list("?limit=2&offset=18")), "a page of two, from the nineteenth")
	assert.Equal(t, []int64{ids[0]}, idsOf(list("?offset=20")), "the oldest is alone on the last page")
	past := list("?offset=1000")
	assert.Equal(t, []int64{}, idsOf(past), "a page past the end is empty, and an empty list, not null")
	assert.Equal(t, int64(len(ids)), past.Total)
	assert.Len(t, list("?limit=100").Items, len(ids))
}

func TestListNotes__APageOutsideItsBoundsIsABadRequest(t *testing.T) {
	for _, query := range []string{
		"?limit=0", "?limit=101", "?limit=-5", "?limit=many", "?limit=",
		"?offset=-1", "?offset=100001", "?offset=1.5",
	} {
		servertest.AssertProblem(t, send(t, srv, http.MethodGet, "/notes"+query, nil), http.StatusBadRequest)
	}
}
