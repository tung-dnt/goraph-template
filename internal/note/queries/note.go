// Package queries is the read side of the note domain: each file is one action that reads and never writes. An
// action takes a context, domain values and the repository (*db.Queries), and answers with domain values and domain
// errors, never with a row, a status or a page. Commands may call these; these never call a command.
package queries

import (
	"github.com/tung-dnt/goraph-template/internal/external/db"
	"github.com/tung-dnt/goraph-template/internal/note/domain"
)

// NoteOf is the note a stored row holds. The commands that write a note answer with it too.
func NoteOf(row db.Note) domain.Note {
	return domain.Note{ID: row.ID, Title: row.Title, Body: row.Body, CreatedAt: row.CreatedAt}
}
