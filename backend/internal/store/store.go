// Package store holds all SQL. API handlers and worker tasks share it.
package store

import (
	"context"
	"errors"
	"os"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

type Store struct {
	pool     *pgxpool.Pool
	epubPath func(novelID int64) string
}

// New returns a Store. epubPath tells it where EPUB files live, to fill Novel.HasEpub.
func New(pool *pgxpool.Pool, epubPath func(int64) string) *Store {
	return &Store{pool: pool, epubPath: epubPath}
}

func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

func (s *Store) hasEpub(novelID int64) bool {
	_, err := os.Stat(s.epubPath(novelID))
	return err == nil
}

// notFound maps "no rows" and invalid-UUID errors to ErrNotFound.
func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "22P02" { // invalid_text_representation
		return ErrNotFound
	}
	return err
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
