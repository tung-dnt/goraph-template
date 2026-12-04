package servertest

import (
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/stretchr/testify/require"
)

// AssertMatchesContract requires that the response is one that spec declares for the operation of its request: its
// status, its headers and its body, as they were serialized. The generated types make a handler return what the
// contract names, and say nothing of what the middleware and the central error handler write, which this does.
func AssertMatchesContract(t *testing.T, spec *openapi3.T, resp *Response) {
	t.Helper()

	req := resp.Request
	router, err := gorillamux.NewRouter(spec)
	require.NoError(t, err)
	route, params, err := router.FindRoute(req)
	require.NoError(t, err, "the request is on the contract")

	in := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route},
		Status:                 resp.StatusCode,
		Header:                 resp.Header,
		Options:                &openapi3filter.Options{IncludeResponseStatus: true},
	}
	require.NoError(t, openapi3filter.ValidateResponse(t.Context(), in.SetBodyBytes(resp.Body)), "%s %s answered %d: %s",
		req.Method, req.URL.Path, resp.StatusCode, resp.Body)
}
