package servertest

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// client is what the helpers send with: no cookies, and a redirect is shown and not followed, because where a request
// is sent is often what a test is about.
var client = &http.Client{
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// ProblemJSON is the media type of every error body of the API.
const ProblemJSON = "application/problem+json"

// Response is what came back, read whole: its body is already read and closed, so a test has nothing to close.
type Response struct {
	StatusCode int
	Header     http.Header
	Body       []byte

	// Request is the request that was sent, which the operation of the contract is found by.
	Request *http.Request
}

// String is the body, for the message of an assertion.
func (r *Response) String() string { return string(r.Body) }

// Problem is an error body, as a client reads it.
type Problem struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Detail    string `json:"detail"`
	RequestID string `json:"requestId"`
}

// NewRequest is a request for a path of the server, with the context of the test. body may be nil.
func (s *Server) NewRequest(t *testing.T, method, path string, body io.Reader) *http.Request {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, s.URL+path, body)
	require.NoError(t, err)

	return req
}

// Do sends the request and returns the response with its body read.
func (s *Server) Do(t *testing.T, req *http.Request) *Response {
	t.Helper()

	resp, err := client.Do(req)
	require.NoError(t, err)
	body, readErr := io.ReadAll(resp.Body)
	closeErr := resp.Body.Close()
	require.NoError(t, readErr)
	require.NoError(t, closeErr)

	return &Response{StatusCode: resp.StatusCode, Header: resp.Header, Body: body, Request: resp.Request}
}

// Get makes a GET of the path.
func (s *Server) Get(t *testing.T, path string) *Response {
	t.Helper()

	return s.Do(t, s.NewRequest(t, http.MethodGet, path, nil))
}

// SendJSON makes a request of the method and path whose body is the JSON of v, or no body when v is nil. A body that
// is a string or a []byte is sent as it is, so that a test can send what is not JSON.
func (s *Server) SendJSON(t *testing.T, method, path string, v any) *Response {
	t.Helper()

	var body io.Reader
	switch b := v.(type) {
	case nil:
	case string:
		body = bytes.NewReader([]byte(b))
	case []byte:
		body = bytes.NewReader(b)
	default:
		raw, err := json.Marshal(v)
		require.NoError(t, err)
		body = bytes.NewReader(raw)
	}

	req := s.NewRequest(t, method, path, body)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	return s.Do(t, req)
}

// Decode reads body as JSON into a T.
func Decode[T any](t *testing.T, body []byte) T {
	t.Helper()

	var v T
	require.NoError(t, json.Unmarshal(body, &v), string(body))

	return v
}

// AssertProblem requires that the response is an error body of the status, in the media type of one and in the
// shape every error of the API has, with the request id that the response carries in its header; it returns the body.
// The title and the detail are the sentences of the server, never what the client sent, so a test asserts what is in
// them and not the whole of them.
func AssertProblem(t *testing.T, resp *Response, status int) Problem {
	t.Helper()

	require.Equal(t, status, resp.StatusCode, resp.String())
	assert.Equal(t, ProblemJSON, resp.Header.Get("Content-Type"))

	p := Decode[Problem](t, resp.Body)
	assert.Equal(t, status, p.Status)
	assert.Equal(t, http.StatusText(status), p.Title)
	assert.Equal(t, "about:blank", p.Type)
	assert.NotEmpty(t, p.Detail)
	assert.NotEmpty(t, p.RequestID, "an error names its request")
	assert.Equal(t, resp.Header.Get("X-Request-Id"), p.RequestID)

	return p
}
