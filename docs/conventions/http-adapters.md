# HTTP adapters

An adapter turns a request into one action and what comes back into the response the contract declares. The contract is
`api/<domain>.openapi.yaml`, the generated code `internal/<domain>/adapters/httpapi/api.gen.go`, and the mapping `handler.go`
beside it. [ARCHITECTURE.md](../../ARCHITECTURE.md) has the middleware order and the error contract; this file is how to write the
adapter.

## Add or change an endpoint

1. **Contract first.** In `api/<domain>.openapi.yaml`: a stable `operationId`; every parameter with its bounds; a request body
   schema with `additionalProperties: false` and the limits of each field (`minLength`, `maxLength`, ranges, enums); every
   response, success and failure, as `application/problem+json` referring to `Problem`; `security` stated (`security: []` only
   for a public operation, on purpose).
2. `just api-gen`, and commit the generated file. Never edit it.
3. The build breaks at `var _ StrictServerInterface = (*Handler)(nil)` in `handler.go` until the method exists.
4. Write the action in `commands/` or `queries/`, then the method: contract type → domain value, **one** action, domain result →
   contract type.
5. Test it through the real server ([testing](testing.md)): every response held to the contract.

## Do / Don't

**Do:** call one action per endpoint. Two independent actions in a row are a workflow, not an adapter. Map the errors the
contract declares to its typed responses with `errors.Is` (a missing note is the 404, a rule broken the 422) and write the
`detail` yourself, a static sentence or the rule of the domain error. Return every other error as it is: the central handler
answers 500 and logs the cause. Name each field when you map, in both directions, so that a field added to a row or a domain
value is not exposed until the contract and the mapping say so. Bound every list (a `limit` with a maximum, a deterministic
`ORDER BY` that breaks ties by id). Put limits in the contract and in the table (`CHECK`), and in the action for callers that
are not HTTP.

**Don't:** put a business rule, a second action, a transaction or a query in the adapter. Patch `*.gen.go`. Decode or validate the
body a second time, install a custom `Binder`, or add a middleware that replaces `Request.Body` after the validator: the strict
handler binds the value the validator saw, and that is what keeps them the same. Put what the client sent in a `detail`, a log
line or an error you wrap into a response. Pass an Echo type below the adapter: actions take `context.Context` and domain values.

## Pitfalls of the pinned versions

- A member named twice in a JSON body is refused with a 400 (the validator reads with `encoding/json/v2`); a member in another
  case is refused by the schema.
- A 400 does not say where (ARCHITECTURE.md, Errors); a test asserts the status and the problem, not a field.
- `/notes/1/comments` reaches the route of a note, because Echo lets a trailing parameter take the rest of the path; the validator
  answers 404. A method the route lacks on such a path answers 405.
- Echo's strict wrapper has no options: an error it returns reaches the central handler. Where you add a strict middleware, test
  its order: the last of the slice runs first, unlike `e.Use`.
- The validator builds the context of the security callback from `context.Background()`: derive deadlines for verifier I/O from
  the request in its input.
- The embedded contract is loaded and validated once, in `newEcho`; an invalid contract stops the server at startup.
