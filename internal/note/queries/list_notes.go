package queries

import (
	"context"
	"fmt"

	"github.com/tung-dnt/goraph-template/internal/external/db"
	"github.com/tung-dnt/goraph-template/internal/note/domain"
)

// ListNotes is the page of notes that page asks for, newest first. The page is bounded here, whatever the caller asks
// for: a Limit below one is domain.DefaultLimit and one over domain.MaxLimit is domain.MaxLimit. A page past the end
// is empty.
func ListNotes(ctx context.Context, q *db.Queries, page domain.Page) (domain.NotePage, error) {
	limit := page.Limit
	if limit < 1 {
		limit = domain.DefaultLimit
	}
	limit = min(limit, domain.MaxLimit)

	total, err := q.CountNotes(ctx)
	if err != nil {
		return domain.NotePage{}, fmt.Errorf("count notes: %w", err)
	}

	rows, err := q.ListNotes(ctx, db.ListNotesParams{PageLimit: limit, PageOffset: max(page.Offset, 0)})
	if err != nil {
		return domain.NotePage{}, fmt.Errorf("list notes: %w", err)
	}

	notes := make([]domain.Note, len(rows))
	for i, row := range rows {
		notes[i] = NoteOf(row)
	}

	return domain.NotePage{Notes: notes, Total: total}, nil
}
