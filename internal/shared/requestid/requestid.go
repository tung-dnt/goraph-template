// Package requestid carries the id of the request being served in its context, so that an adapter can name the
// request in what it answers without being handed an HTTP type. It is a small technical contract shared by the
// server, which makes the id, and the adapters, which quote it.
package requestid

import "context"

type ctxKey struct{}

// NewContext returns a copy of ctx that carries id, for FromContext.
func NewContext(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// FromContext is the id NewContext put in ctx, or "" when the context did not come through the server.
func FromContext(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)

	return id
}
