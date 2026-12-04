package problem_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tung-dnt/goraph-template/internal/server/problem"
)

// secret is what an error holds that no client may ever read.
const secret = "pq: password authentication failed for user admin"

// serve runs a request, whose handler returns err after prepare has set what it likes on the response, through an
// Echo instance with the central error handler.
func serve(method string, prepare func(c *echo.Context), err error) *httptest.ResponseRecorder {
	e := echo.NewWithConfig(echo.Config{HTTPErrorHandler: problem.Handler()})
	e.Any("/x", func(c *echo.Context) error {
		c.Response().Header().Set(echo.HeaderXRequestID, "req-1")
		if prepare != nil {
			prepare(c)
		}

		return err
	})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(method, "/x", nil))

	return rec
}

func TestHandler__EveryErrorIsTheProblemOfItsStatus(t *testing.T) {
	for name, tc := range map[string]struct {
		err    error
		status int
		detail string // "" when the sentence of the status
	}{
		"bad request":                  {echo.ErrBadRequest, 400, ""},
		"unauthorized":                 {echo.ErrUnauthorized, 401, ""},
		"forbidden":                    {echo.ErrForbidden, 403, ""},
		"not found":                    {echo.ErrNotFound, 404, ""},
		"method not allowed":           {echo.ErrMethodNotAllowed, 405, ""},
		"a conflict of the business":   {problem.New(http.StatusConflict, "That name is taken."), 409, "That name is taken."},
		"too large":                    {echo.ErrStatusRequestEntityTooLarge, 413, ""},
		"unsupported media type":       {echo.ErrUnsupportedMediaType, 415, ""},
		"a rule broken":                {problem.New(http.StatusUnprocessableEntity, "The title must not be blank."), 422, "The title must not be blank."},
		"anything else":                {errors.New(secret), 500, ""},
		"a status of Echo's with text": {echo.NewHTTPError(http.StatusBadRequest, secret), 400, ""},
		"a budget that ran out":        {fmt.Errorf("get note: %w", context.DeadlineExceeded), 503, ""},
		"the service is unavailable":   {echo.ErrServiceUnavailable.Wrap(errors.New(secret)), 503, ""},
		"a limit hit under a 400":      {echo.NewHTTPError(http.StatusBadRequest, secret).Wrap(echo.ErrStatusRequestEntityTooLarge), 413, ""},
		"a status with no sentence":    {echo.NewHTTPError(http.StatusTeapot, secret), http.StatusTeapot, http.StatusText(http.StatusTeapot)},
		"a status that is no failure":  {echo.NewHTTPError(http.StatusFound, secret), 500, ""},
	} {
		t.Run(name, func(t *testing.T) {
			rec := serve(http.MethodGet, nil, tc.err)

			require.Equal(t, tc.status, rec.Code, rec.Body.String())
			assert.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
			assert.NotContains(t, rec.Body.String(), "password", "the text of an error is never public")
			assert.NotContains(t, rec.Body.String(), "pq:")

			var got map[string]any
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
			assert.Equal(t, "about:blank", got["type"])
			assert.Equal(t, http.StatusText(tc.status), got["title"])
			assert.EqualValues(t, tc.status, got["status"])
			assert.Equal(t, "req-1", got["requestId"], "the id of the response is in the body")
			if tc.detail != "" {
				assert.Equal(t, tc.detail, got["detail"])
			} else {
				assert.NotEmpty(t, got["detail"])
			}
		})
	}
}

func TestHandler__AUnauthorizedResponseSaysHowToAuthenticate(t *testing.T) {
	rec := serve(http.MethodGet, nil, echo.ErrUnauthorized)

	assert.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"))
}

// A panic is a bug, whatever the value that it panicked with looks like.
func TestHandler__APanicIsAlwaysA500(t *testing.T) {
	for name, panicked := range map[string]error{
		"an error":                      errors.New(secret),
		"a value that looks like a 400": echo.ErrBadRequest,
		"a value that looks like a 404": echo.NewHTTPError(http.StatusNotFound, secret),
		"a value that looks like ours":  problem.New(http.StatusConflict, "That name is taken."),
		"a value that looks like a 413": echo.ErrStatusRequestEntityTooLarge,
	} {
		wrapped := &middleware.PanicStackError{Err: panicked, Stack: []byte("goroutine 1 [running]")}

		rec := serve(http.MethodGet, nil, wrapped)

		assert.Equal(t, http.StatusInternalServerError, rec.Code, name)
		assert.NotContains(t, rec.Body.String(), "goroutine", name)
		assert.NotContains(t, rec.Body.String(), "password", name)
	}
}

func TestHandler__ARouterErrorKeepsTheHeadersOfItsFailure(t *testing.T) {
	rec := serve(http.MethodGet, func(c *echo.Context) {
		c.Response().Header().Set("Allow", "GET, POST")
	}, echo.ErrMethodNotAllowed)

	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	assert.Equal(t, "GET, POST", rec.Header().Get("Allow"))
	assert.Equal(t, "req-1", rec.Header().Get("X-Request-Id"))
}

func TestHandler__TheHeadersOfTheBodyThatTheErrorReplacedAreDropped(t *testing.T) {
	rec := serve(http.MethodGet, func(c *echo.Context) {
		h := c.Response().Header()
		h.Set("Content-Encoding", "gzip")
		h.Set("Content-Length", "99")
		h.Set("Content-Disposition", `attachment; filename="export.csv"`)
		h.Set("Content-Type", "text/csv")
	}, errors.New(secret))

	assert.Empty(t, rec.Header().Get("Content-Encoding"))
	assert.Empty(t, rec.Header().Get("Content-Disposition"))
	assert.NotEqual(t, "99", rec.Header().Get("Content-Length"))
	assert.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
}

func TestHandler__AHeadRequestGetsTheStatusAndNoBody(t *testing.T) {
	rec := serve(http.MethodHead, nil, echo.ErrNotFound)

	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
	assert.Empty(t, rec.Body.String())
}

// The request logger runs the handler to see the final status, and hands the same error up the chain: the second
// call finds the response sent, and writes nothing.
func TestHandler__AResponseThatWasSentIsLeftAlone(t *testing.T) {
	rec := serve(http.MethodGet, func(c *echo.Context) {
		_ = c.String(http.StatusAccepted, "already sent")
	}, errors.New(secret))

	assert.Equal(t, http.StatusAccepted, rec.Code)
	assert.Equal(t, "already sent", rec.Body.String())
}
