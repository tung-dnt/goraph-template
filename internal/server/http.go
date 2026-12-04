// Package server is the HTTP server: Run builds what it is made of and serves it, and newEcho (http.go) is the one
// place the HTTP side is assembled: the central error handler, the middleware in their order, the probes, and the
// routes that oapi-codegen generated from the contracts in api/. There is no container and nothing registers
// itself: a domain's handler is made of the repository it uses, here, and that is where the service is read from.
package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"github.com/tung-dnt/goraph-template/internal/external/db"
	"github.com/tung-dnt/goraph-template/internal/note/adapters/httpapi"
	"github.com/tung-dnt/goraph-template/internal/server/problem"
	"github.com/tung-dnt/goraph-template/pkg/config"
)

// readyTimeout is how long the readiness probe waits for the database.
const readyTimeout = 2 * time.Second

// deps is everything the routes are made of. newEcho hands each handler what it uses of it and nothing else, so a
// domain's routes are added there without changing the signature of newEcho.
type deps struct {
	cfg     *config.Config
	logger  *slog.Logger
	pool    *pgxpool.Pool
	queries *db.Queries
}

// newEcho is the Echo instance of the service. It fails when the embedded contract cannot be loaded or is not valid.
func newEcho(ctx context.Context, d deps) (*echo.Echo, error) {
	spec, err := httpapi.GetSpec()
	if err != nil {
		return nil, fmt.Errorf("load the embedded OpenAPI contract: %w", err)
	}
	if err := spec.Validate(ctx); err != nil {
		return nil, fmt.Errorf("the embedded OpenAPI contract is not valid: %w", err)
	}

	// The router alone answers a path that no route has with a 404, and a method that the path does not have with a
	// 405 that lists the ones it has. A group would otherwise catch those and run its validator on them.
	e := echo.NewWithConfig(echo.Config{Logger: d.logger, HTTPErrorHandler: problem.Handler(), NoGroupAutoRegister404Routes: true})

	// Every request goes through these, outermost first. The order matters, and each line says why.
	e.Use(
		// First: everything below, the log lines and the error bodies included, can name the request.
		requestID(d.logger),
		// Outside Recover, so that the line of a request that panicked says 500, the status the client got.
		accessLog(d.logger),
		// A panic below becomes an error that the central error handler answers with a 500.
		recoverPanics(),
		// On every response, the failures that come after this included.
		securityHeaders,
		// The budget of the request: what it calls, the database included, runs inside this context.
		middleware.ContextTimeout(d.cfg.HTTP.RequestTimeout),
		// Before the validator reads the body, so that it never reads more than the limit.
		middleware.BodyLimit(d.cfg.HTTP.MaxBodyBytes),
	)

	// The probes are outside the API contract: no validation, no security requirement.
	e.GET("/healthz", func(c *echo.Context) error { return c.String(http.StatusOK, "ok") })
	e.GET("/readyz", d.ready)

	// The API: its validator and the generated routes. The validator is last, so it sees the limited body; and it
	// is on this group only, so that nothing outside the contract is validated against it.
	api := e.Group("", openapiValidator(spec))
	httpapi.RegisterHandlers(api, httpapi.NewStrictHandler(httpapi.NewHandler(d.queries), nil))

	return e, nil
}

// ready answers whether the service can serve: it can when the database answers. A failure is the 503 problem, and
// its cause is in the log.
func (d deps) ready(c *echo.Context) error {
	ctx, cancel := context.WithTimeout(c.Request().Context(), readyTimeout)
	defer cancel()

	if err := d.pool.Ping(ctx); err != nil {
		return echo.ErrServiceUnavailable.Wrap(fmt.Errorf("the database does not answer: %w", err))
	}

	return c.String(http.StatusOK, "ok")
}
