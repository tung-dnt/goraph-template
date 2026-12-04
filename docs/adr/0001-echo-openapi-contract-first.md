# 0001. Echo v5 and an OpenAPI contract that the code is generated from

Status: accepted

- **Context:** An HTTP API needs one place that says what it accepts and answers, a router, and a uniform error body. Hand-written
  handlers, a hand-maintained spec and per-handler validation drift apart, and an adapter that decodes a body a second time can read
  something other than what was validated.
- **Decision:**
  - **Contract:** `api/<domain>.openapi.yaml` (OpenAPI 3.1.0) is the only authority for paths, schemas, statuses and security.
    oapi-codegen v2.9.0 generates the models, the server interface, the strict wrapper and the embedded spec (`echo5-server`,
    `strict-server`, `models`, `embedded-spec`); CI fails on generated drift (`just api-verify`).
  - **Transport:** Echo v5.4.7. Requests are validated against the embedded contract by echo-v5-middleware v0.3.0 with
    `DiscardValidatedValue` false, so the strict handler binds the value that was validated. Security is declared in the contract
    and enforced by one `AuthenticationFunc` that refuses every secured operation until a verifier is chosen.
  - **Errors:** one RFC 9457 `application/problem+json` body, written by the adapters for the failures their contract declares and
    by one central error handler for everything else. Nothing a client sent, and no error text, is ever in it.
  - **Order:** request id, access log, recover, security headers, context timeout, body limit, then the validator. CORS, CSRF,
    rate limiting, compression and telemetry are left out until a condition asks for them (ARCHITECTURE.md).
  - **Data:** PostgreSQL through pgx, sqlc generating typed Go from hand-written SQL, golang-migrate migrations embedded in the
    binary. No ORM.
  - **Tests:** behavior runs end to end through the real router, the generated code and PostgreSQL; faults are injected at one named
    sqlc query. Responses are held to the contract. No interface exists only so a test can fake it.
  - **Logging:** no global logger. `Run` builds a JSON `slog` logger, and the request middleware carries it, with the request id, in
    the context (`leanflow/log`), so several servers in one test process do not share it.
- **Why:** The contract, the validation and the typed handlers come from one document, so they cannot disagree, and the three
  pinned libraries were released as a compatible set.
- **Limits:** the validator is a pre-v1 module; upgrade the generator, runtime, middleware and kin-openapi together, regenerate and
  rerun the HTTP tests. Echo's router lets a trailing path parameter take the rest of the path; the validator is what answers 404.
- **Revisit if:** a second API needs a different transport, or a contract outgrows one file per domain.
