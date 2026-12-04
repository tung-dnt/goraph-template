// Package commands is the write side of the note domain: each file is one business action that may change data. An
// action takes a context, domain values and the repository (*db.Queries), and answers with domain values and domain
// errors, never with a row, a status or a page. It may call the queries of the domain for a supporting read.
package commands

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/tung-dnt/goraph-template/internal/external/db"
	"github.com/tung-dnt/goraph-template/internal/note/domain"
	"github.com/tung-dnt/goraph-template/internal/note/queries"
)

// CreateNote stores a note and answers with it. The title is kept without the spaces around it. A note that breaks a
// rule that the API contract cannot say (a title of spaces) or that does not come through the contract (a caller that
// is not HTTP) is refused with an error that wraps domain.ErrInvalid, and nothing is stored.
func CreateNote(ctx context.Context, q *db.Queries, in domain.NewNote) (domain.Note, error) {
	title := strings.TrimSpace(in.Title)
	switch {
	case title == "":
		return domain.Note{}, fmt.Errorf("%w: the title must not be blank", domain.ErrInvalid)
	case utf8.RuneCountInString(title) > domain.MaxTitle:
		return domain.Note{}, fmt.Errorf("%w: the title is over %d characters", domain.ErrInvalid, domain.MaxTitle)
	case utf8.RuneCountInString(in.Body) > domain.MaxBody:
		return domain.Note{}, fmt.Errorf("%w: the body is over %d characters", domain.ErrInvalid, domain.MaxBody)
	}

	row, err := q.CreateNote(ctx, db.CreateNoteParams{Title: title, Body: in.Body})
	if err != nil {
		return domain.Note{}, fmt.Errorf("create note: %w", err)
	}

	return queries.NoteOf(row), nil
}
