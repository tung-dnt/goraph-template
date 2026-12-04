// Package problem is the one error contract of the HTTP API: RFC 9457 application/problem+json. Handler is the
// central error handler of the Echo instance, so every error that leaves a handler or a middleware, the ones of the
// router and of the OpenAPI validator included, reaches the client as the same small body, with the request id to
// quote and a detail that is a sentence of ours. Nothing the client sent, and nothing of what went wrong inside,
// is ever in it: the cause of a 5xx is for the log.
//
// The adapters answer the failures their contract declares with typed responses of the same shape
// (components.schemas.Problem); an error they return instead lands here.
package problem

import (
	"context"
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/tung-dnt/leanflow/log"
)

// challenge is what a 401 asks the client for: the one scheme the contracts declare (bearerAuth).
const challenge = "Bearer"

// Error is a failure that says what its response is: the status, and the detail the client may read. Whoever builds
// one decides what a client may read, which is why the detail is never taken from a cause. Err is the cause, for the
// log.
type Error struct {
	Status int
	Detail string
	Err    error
}

// New is an Error with the status and the public detail. A cause is added with Wrap.
func New(status int, detail string) *Error {
	return &Error{Status: status, Detail: detail}
}

// Wrap is the same Error with a cause.
func (e *Error) Wrap(cause error) *Error {
	return &Error{Status: e.Status, Detail: e.Detail, Err: cause}
}

func (e *Error) Error() string {
	if e.Err == nil {
		return http.StatusText(e.Status) + ": " + e.Detail
	}

	return http.StatusText(e.Status) + ": " + e.Detail + ": " + e.Err.Error()
}

// StatusCode makes the status of the Error the one of its response, for what reads it from an error (Echo, the
// request logger).
func (e *Error) StatusCode() int { return e.Status }

func (e *Error) Unwrap() error { return e.Err }

// body is the problem as it is written. It mirrors components.schemas.Problem of the API contracts.
type body struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Detail    string `json:"detail,omitempty"`
	RequestID string `json:"requestId,omitempty"`
}

// details is the public sentence of each status the API answers with, for an error that did not bring its own.
var details = map[int]string{
	http.StatusBadRequest:            "The request is malformed or does not match the API contract.",
	http.StatusUnauthorized:          "Valid credentials are required.",
	http.StatusForbidden:             "The credentials do not allow this request.",
	http.StatusNotFound:              "No such resource.",
	http.StatusMethodNotAllowed:      "The method is not allowed for this resource.",
	http.StatusConflict:              "The request conflicts with the current state of the resource.",
	http.StatusRequestEntityTooLarge: "The request body is too large.",
	http.StatusUnsupportedMediaType:  "The content type of the request body is not supported.",
	http.StatusUnprocessableEntity:   "The request is well formed but cannot be processed.",
	http.StatusInternalServerError:   "The server failed to process the request.",
	http.StatusServiceUnavailable:    "The service is temporarily unavailable. Retry later.",
}

// Handler is the HTTPErrorHandler of the Echo instance. It writes nothing when the response has been sent, as it is
// when the request logger, which runs the handler itself to see the final status, hands the same error up the chain
// again. A 4xx is the client's business and is not logged here; the cause of a 5xx is, once, with the request id.
func Handler() echo.HTTPErrorHandler {
	return func(c *echo.Context, err error) {
		if r, _ := echo.UnwrapResponse(c.Response()); r != nil && r.Committed {
			return
		}

		status, detail := resolve(err)
		if status >= http.StatusInternalServerError {
			log.Ctx(c.Request().Context()).Error("request failed", "status", status, "error", err)
		}

		write(c, status, detail)
	}
}

// resolve is the status of the response to err, and its public detail, which is "" when the status says it.
func resolve(err error) (status int, detail string) {
	// A panic is a 500 whatever it panicked with: a value that looks like a status-bearing error is still a bug.
	var panicked *middleware.PanicStackError
	if errors.As(err, &panicked) {
		return http.StatusInternalServerError, ""
	}

	var p *Error
	if errors.As(err, &p) {
		return p.Status, p.Detail
	}

	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusServiceUnavailable, ""
	// The body limit, when it was hit under another error: the OpenAPI validator wraps a failed read in a 400.
	case errors.Is(err, echo.ErrStatusRequestEntityTooLarge):
		return http.StatusRequestEntityTooLarge, ""
	}

	if s := echo.StatusCode(err); s >= http.StatusBadRequest && s < 600 {
		return s, ""
	}

	return http.StatusInternalServerError, ""
}

// write sends the problem. The headers that described the body that the error replaced go, and the ones that belong
// to the failure stay: the request id, Allow of a 405 and the security headers were set before the error was.
func write(c *echo.Context, status int, detail string) {
	h := c.Response().Header()
	h.Del(echo.HeaderContentEncoding)
	h.Del(echo.HeaderContentLength)
	h.Del(echo.HeaderContentDisposition)
	h.Set(echo.HeaderContentType, echo.MIMEApplicationProblemJSON)
	if status == http.StatusUnauthorized {
		h.Set(echo.HeaderWWWAuthenticate, challenge)
	}

	var err error
	if c.Request().Method == http.MethodHead {
		err = c.NoContent(status)
	} else {
		if detail == "" {
			if detail = details[status]; detail == "" {
				detail = http.StatusText(status)
			}
		}
		err = c.JSON(status, body{
			Type:      "about:blank",
			Title:     http.StatusText(status),
			Status:    status,
			Detail:    detail,
			RequestID: h.Get(echo.HeaderXRequestID),
		})
	}
	if err != nil {
		// The client has gone, or the body could not be encoded: there is nobody to tell.
		log.Ctx(c.Request().Context()).Debug("cannot write the problem", "status", status, "error", err)
	}
}
