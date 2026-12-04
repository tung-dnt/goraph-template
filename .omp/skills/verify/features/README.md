# API verification map

Run the launch of [the skill](../SKILL.md) first: a built `./tmp/api` on `localhost:18000` over a disposable PostgreSQL.

| Operation | Request | Contract |
|---|---|---|
| `listNotes` | `GET /notes?limit=&offset=` | public; `limit` 1 to 100 (default 20), `offset` 0 to 100000; newest first |
| `createNote` | `POST /notes` | public; JSON `{"title","body"}`, no other field |
| `getNote` | `GET /notes/{id}` | public; `id` a positive int64 |
| liveness | `GET /healthz` | outside the contract; `ok` |
| readiness | `GET /readyz` | outside the contract; `ok` when the database answers, else the 503 problem |

The contract is `api/note.openapi.yaml`, and it secures every operation by default: the note operations opt out with
`security: []`. [notes](notes.md) has the requests. A secured operation, when you add one, answers `401` with `WWW-Authenticate:
Bearer` until a verifier is chosen (ARCHITECTURE.md, Authentication): verify that too.
