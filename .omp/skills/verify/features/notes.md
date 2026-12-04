# Notes

Anyone may post a note, list the notes, and read one. Set `B=localhost:18000` and `J='-H Content-Type:application/json'`.

## Success

| Request | Must answer |
|---|---|
| `curl -si -X POST $B/notes $J -d '{"title":"  Groceries  ","body":"milk"}'` | `201`, `Location: /notes/<id>`, body with the title trimmed (`Groceries`), `id`, `createdAt` |
| `curl -si $B/notes/<id>` | `200`, the same note |
| `curl -si "$B/notes?limit=2"` | `200`, `items` newest first (at most 2), `total` of all notes |
| `curl -si "$B/notes?offset=1000"` | `200`, `"items":[]` (never `null`), the same `total` |
| `curl -si $B/readyz`, `curl -si $B/healthz` | `200 ok` |

## Failures: each is `application/problem+json`

| Request | Status | Also |
|---|---|---|
| `GET /notes/9223372036854775807` | `404` | typed by the adapter: detail `No note has that id.` |
| `POST /notes` with `{"title":"   ","body":""}` | `422` | detail names the rule (the title must not be blank); nothing stored |
| `POST /notes` with `{"title":` | `400` | malformed JSON; detail does not repeat it |
| `POST /notes` with `{"title":"x","body":"","isAdmin":true}` | `400` | a field the contract does not name; detail does not repeat `isAdmin` |
| `POST /notes` with a title of 121 characters, or `{"title":"x"}` | `400` | over a limit, or a field missing |
| `POST /notes` with `Content-Type: text/plain` | `415` | |
| `POST /notes` with a body over `GO_HTTP_MAXBODYBYTES` (2 MiB by default: `head -c 3000000 /dev/zero \| tr '\0' a`) | `413` | nothing stored |
| `GET /notes?limit=0`, `?limit=101`, `?limit=x`, `?offset=-1` | `400` | |
| `GET /notes/0`, `/notes/abc` | `400` | |
| `GET /there-is-no-such-route` | `404` | the detail does not repeat the path |
| `DELETE /notes` | `405` | `Allow` lists `GET` and `POST` |

## Gotchas

A note is only text: a title like `<b>x</b>` comes back as it was sent, never interpreted. There is no update or delete endpoint in
the template: do not invent one for verification. A `200` or `201` alone does not prove persistence: read the note back, and for
a refused request, list again and count.
