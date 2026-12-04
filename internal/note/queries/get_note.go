package queries

import (
	"context"
	"errors"
	"fmt"

	"github.com/tung-dnt/goraph-template/internal/external/db"
	"github.com/tung-dnt/goraph-template/internal/note/domain"
)

// GetNote is the note with the id, or domain.ErrNotFound when no note has it.
func GetNote(ctx context.Context, q *db.Queries, id int64) (domain.Note, error) {
	row, err := q.GetNote(ctx, id)
	if errors.Is(err, db.ErrNotFound) {
		return domain.Note{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Note{}, fmt.Errorf("get note: %w", err)
	}

	return NoteOf(row), nil
}
