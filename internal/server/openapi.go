package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/labstack/echo/v5"
	oapimiddleware "github.com/oapi-codegen/echo-v5-middleware"

	"github.com/tung-dnt/goraph-template/internal/server/problem"
)

// openapiValidator checks every request against the contract before a handler sees it: the path, the method, the
// parameters, the content type and the body (a field the contract does not name is refused), and the security
// requirements of the operation. spec is loaded once, at startup, and only read here.
//
// DiscardValidatedValue stays false: the strict handler binds the value that was validated, not a second decode of
// the body, so a handler never receives what the validator did not see. Anything that wraps or limits the body
// (BodyLimit) is in front of this middleware, never behind it.
func openapiValidator(spec *openapi3.T) echo.MiddlewareFunc {
	return oapimiddleware.OapiRequestValidatorWithOptions(spec, &oapimiddleware.Options{
		Options:               openapi3filter.Options{AuthenticationFunc: authenticate},
		ErrorHandler:          invalid,
		DiscardValidatedValue: false,
	})
}

// authenticate is the check of every secured operation, and it refuses them all with a 401: this template ships no
// credential verifier, and a route that needs a principal must not be open for want of one. The note operations
// are public on purpose (`security: []` in api/note.openapi.yaml) and never come here.
//
// To open a secured operation, verify the credential of the scheme in.SecuritySchemeName here (for a bearer JWT: the
// signature, the algorithm, the issuer, the audience and the expiry, with the keys of your identity provider), put
// the principal in the context of the request for the strict handler, and return nil. A credential that is not valid
// is a 401, and a valid one that may not do this a 403. Do any I/O in the context of
// in.RequestValidationInput.Request: the ctx this function is given is not the request's, it has no deadline.
func authenticate(_ context.Context, in *openapi3filter.AuthenticationInput) error {
	return echo.ErrUnauthorized.Wrap(fmt.Errorf("no verifier is configured for the %q scheme", in.SecuritySchemeName))
}

// invalid gives the two refusals of the validator that have a status of their own their statuses. The validator
// reports everything else as a 400 whose text holds what the client sent, and that text is never public: the
// central error handler words the 400 itself, and says that the request does not match the contract, not where.
// Saying where means reading the JSON pointers and the keywords of the schema errors in err, and never their values.
func invalid(_ *echo.Context, err *echo.HTTPError) error {
	var reqErr *openapi3filter.RequestError

	switch {
	// The body limit is hit while the validator reads the body.
	case errors.Is(err, echo.ErrStatusRequestEntityTooLarge):
		return problem.New(http.StatusRequestEntityTooLarge, "").Wrap(err)
	// A request error about the body that has no cause is a Content-Type that the operation does not declare.
	case errors.As(err, &reqErr) && reqErr.RequestBody != nil && reqErr.Err == nil:
		return problem.New(http.StatusUnsupportedMediaType, "").Wrap(err)
	}

	// The router and the security check, 404, 405 and 401, have their statuses already.
	return err
}
