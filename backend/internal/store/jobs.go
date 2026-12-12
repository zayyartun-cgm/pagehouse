package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// Job kinds and statuses.
const (
	KindCrawl = "crawl"
	KindEpub  = "epub"

	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
)

// Job is a unit of background work. The worker updates progress here and the
// API streams it, so the database is the source of truth, not Redis.
type Job struct {
	ID         string         `json:"id"`
	Kind       string         `json:"kind" enum:"crawl,epub"`
	Status     string         `json:"status" enum:"queued,running,succeeded,failed"`
	URL        *string        `json:"url"`
	NovelID    *int64         `json:"novel_id"`
	Options    map[string]any `json:"options"`
	Progress   int            `json:"progress"`
	Total      int            `json:"total"`
	Message    *string        `json:"message"`
	Error      *string        `json:"error"`
	CreatedAt  time.Time      `json:"created_at"`
	StartedAt  *time.Time     `json:"started_at"`
	FinishedAt *time.Time     `json:"finished_at"`
}

func (j *Job) Finished() bool { return j.Status == StatusSucceeded || j.Status == StatusFailed }

const jobColumns = `id::text, kind, status, url, novel_id, options, progress, total,
	message, error, created_at, started_at, finished_at`

func scanJob(row pgx.Row) (*Job, error) {
	var j Job
	err := row.Scan(&j.ID, &j.Kind, &j.Status, &j.URL, &j.NovelID, &j.Options, &j.Progress,
		&j.Total, &j.Message, &j.Error, &j.CreatedAt, &j.StartedAt, &j.FinishedAt)
	if err != nil {
		return nil, notFound(err)
	}
	if j.Options == nil {
		j.Options = map[string]any{}
	}
	return &j, nil
}

func (s *Store) CreateJob(ctx context.Context, kind string, url *string, novelID *int64, options map[string]any) (*Job, error) {
	if options == nil {
		options = map[string]any{}
	}
	return scanJob(s.pool.QueryRow(ctx, `
		INSERT INTO jobs (kind, url, novel_id, options) VALUES ($1, $2, $3, $4)
		RETURNING `+jobColumns, kind, url, novelID, options))
}

func (s *Store) GetJob(ctx context.Context, id string) (*Job, error) {
	return scanJob(s.pool.QueryRow(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id = $1::uuid`, id))
}

func (s *Store) ListJobs(ctx context.Context, limit int) ([]*Job, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+jobColumns+` FROM jobs ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	jobs := []*Job{}
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}

func (s *Store) StartJob(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE jobs SET status = $2, started_at = now() WHERE id = $1::uuid`, id, StatusRunning)
	return err
}

func (s *Store) SetJobNovel(ctx context.Context, id string, novelID int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE jobs SET novel_id = $2 WHERE id = $1::uuid`, id, novelID)
	return err
}

func (s *Store) SetJobProgress(ctx context.Context, id string, progress, total int, message string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE jobs SET progress = $2, total = $3, message = $4 WHERE id = $1::uuid`,
		id, progress, total, nullIfEmpty(message))
	return err
}

// FinishJob marks a job succeeded (errMsg == "") or failed.
func (s *Store) FinishJob(ctx context.Context, id, message, errMsg string) error {
	status := StatusSucceeded
	if errMsg != "" {
		status = StatusFailed
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE jobs SET status = $2, message = COALESCE($3, message), error = $4, finished_at = now()
		WHERE id = $1::uuid`, id, status, nullIfEmpty(message), nullIfEmpty(errMsg))
	return err
}
