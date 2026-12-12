// Package testdb gives integration tests a migrated Postgres pool.
//
// Tests that use it are skipped unless TEST_DATABASE_URL is set; `make test`
// sets it to the dev database. Each test creates its own uniquely named rows
// and deletes them afterwards, so it is safe to run against a dev database.
package testdb

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"pagehouse/backend/internal/db"
)

func Pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database integration test")
	}
	ctx := context.Background()
	if err := db.Migrate(ctx, url); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// DeleteJobs removes the given job rows when the test ends.
func DeleteJobs(t *testing.T, pool *pgxpool.Pool, ids *[]string) {
	t.Cleanup(func() {
		if len(*ids) > 0 {
			_, _ = pool.Exec(context.Background(), `DELETE FROM jobs WHERE id = ANY($1::uuid[])`, *ids)
		}
	})
}
