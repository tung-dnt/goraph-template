// Package domain is what the note domain knows without a database or a transport: its values, the limits of a note
// and the errors its actions answer with. The goraph-native profile lets it import nothing but context, errors and
// time, so a rule that needs more lives in the command that applies it.
package domain

import (
	"errors"
	"time"
)

// Note is a stored note.
type Note struct {
	ID        int64
	Title     string
	Body      string
	CreatedAt time.Time
}

// NewNote is what a caller sets on a note that is not stored yet. Nothing else of a note is the caller's to set.
type NewNote struct {
	Title string
	Body  string
}

// Page asks for Limit notes after the first Offset ones. A Limit below one is DefaultLimit.
type Page struct {
	Limit  int64
	Offset int64
}

// NotePage is one page of the list, newest first, and how many notes there are in all.
type NotePage struct {
	Notes []Note
	Total int64
}

// The limits of a note, in characters. The table (migration 000001) and the API contract (api/note.openapi.yaml)
// hold a note to the same ones.
const (
	MaxTitle = 120
	MaxBody  = 5000
)

// How many notes a page holds: DefaultLimit when the caller does not say, and never more than MaxLimit.
const (
	DefaultLimit = 20
	MaxLimit     = 100
)

var (
	// ErrNotFound is the answer for an id that is no note's.
	ErrNotFound = errors.New("no such note")

	// ErrInvalid is wrapped by every error that says a note breaks a rule. The text of the error is the rule, and
	// is safe to show: it never holds what the caller sent.
	ErrInvalid = errors.New("invalid note")
)
