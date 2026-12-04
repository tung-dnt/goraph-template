package server

import (
	"crypto/rand"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/tung-dnt/leanflow/log"

	"github.com/tung-dnt/goraph-template/internal/shared/requestid"
)

// requestID gives every request an id of its own, returns it in X-Request-Id, and puts it in the context of the
// request, together with a logger that carries it (leanflow log.Ctx), so everything a request touches can name it.
//
// An id that came with the request is never used: it would let a client write what it likes in the logs and the
// error bodies. Behind an edge that makes ids you trust, accept the one it sends, once it fits a bounded length and
// alphabet.
func requestID(logger *slog.Logger) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			id := rand.Text()
			c.Response().Header().Set(echo.HeaderXRequestID, id)
			c.SetRequest(withRequestID(c.Request(), logger, id))

			return next(c)
		}
	}
}

// withRequestID is req with the id in its context and in its header: whatever reads the header of the request, the
// access log of Echo included, reads ours.
func withRequestID(req *http.Request, logger *slog.Logger, id string) *http.Request {
	req.Header.Set(echo.HeaderXRequestID, id)
	ctx := requestid.NewContext(req.Context(), id)
	ctx = log.NewContext(ctx, logger.With("requestId", id))

	return req.WithContext(ctx)
}

// accessLog writes one line per request, when the response has been decided, as JSON. HandleError makes the logger
// run the central error handler itself, so that the status it logs is the one the client got, a recovered panic
// included. Only the fields of logRequest are logged: never the URI, the query, a header, a cookie or a body, which
// can hold what a client sent.
func accessLog(logger *slog.Logger) echo.MiddlewareFunc {
	return middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		HandleError:  true,
		LogMethod:    true,
		LogRoutePath: true,
		LogStatus:    true,
		LogLatency:   true,
		LogValuesFunc: func(c *echo.Context, v middleware.RequestLoggerValues) error {
			logRequest(logger, c.Request(), v, c.Response().Header().Get(echo.HeaderXRequestID))

			return nil
		},
	})
}

// logRequest is the access line of a request: its method, the route it matched (the pattern, not the URI), the
// status, how long it took, and its id. A 5xx is an error line.
func logRequest(logger *slog.Logger, req *http.Request, v middleware.RequestLoggerValues, id string) {
	level := slog.LevelInfo
	if v.Status >= http.StatusInternalServerError {
		level = slog.LevelError
	}
	logger.LogAttrs(req.Context(), level, "request",
		slog.String("method", v.Method),
		slog.String("route", v.RoutePath),
		slog.Int("status", v.Status),
		slog.Duration("duration", v.Latency),
		slog.String("requestId", id),
	)
}

// recoverPanics turns a panic below it into an error, which the central error handler answers with a 500 that says
// nothing of the panic. Only the stack of the goroutine that panicked is kept, for the log.
func recoverPanics() echo.MiddlewareFunc {
	return middleware.RecoverWithConfig(middleware.RecoverConfig{DisableStackAll: true})
}

// securityHeaders is the policy of a JSON API: the type of a body is not guessed, a response is not kept by any
// cache, and a link out of one sends no referrer. TLS and HSTS belong to the edge or the listener.
func securityHeaders(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		h := c.Response().Header()
		h.Set(echo.HeaderXContentTypeOptions, "nosniff")
		h.Set(echo.HeaderCacheControl, "no-store")
		h.Set(echo.HeaderReferrerPolicy, "no-referrer")

		return next(c)
	}
}
