// Package worker runs background jobs from the asynq queue. Each task carries
// a job id and records its progress on the jobs row.
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/hibiken/asynq"

	"pagehouse/backend/internal/config"
	"pagehouse/backend/internal/epub"
	"pagehouse/backend/internal/queue"
	"pagehouse/backend/internal/store"
	"pagehouse/scraper"
)

type Worker struct {
	cfg     config.Config
	store   *store.Store
	scraper *scraper.Client // shared, so per-site rate limits apply across all jobs
}

// Run processes tasks until ctx is cancelled.
func Run(ctx context.Context, cfg config.Config, st *store.Store) error {
	opt, err := asynq.ParseRedisURI(cfg.RedisURL)
	if err != nil {
		return fmt.Errorf("parse REDIS_URL: %w", err)
	}
	w := &Worker{cfg: cfg, store: st, scraper: scraper.NewClient()}

	srv := asynq.NewServer(opt, asynq.Config{
		Concurrency:     cfg.WorkerConcurrency,
		ShutdownTimeout: 30 * time.Second,
	})
	mux := asynq.NewServeMux()
	mux.HandleFunc(queue.TypeCrawl, w.handle(w.crawl))
	mux.HandleFunc(queue.TypeEpub, w.handle(w.bindEpub))

	if err := srv.Start(mux); err != nil {
		return err
	}
	slog.Info("worker started", "concurrency", cfg.WorkerConcurrency)
	<-ctx.Done()
	srv.Shutdown()
	return nil
}

// jobFunc does the work and returns a final status message.
type jobFunc func(ctx context.Context, job *store.Job) (string, error)

// handle wraps a jobFunc with the shared lifecycle: mark running, run, then
// mark succeeded or failed. It always returns nil so asynq never retries;
// the outcome lives on the job row.
func (w *Worker) handle(fn jobFunc) asynq.HandlerFunc {
	return func(ctx context.Context, t *asynq.Task) error {
		var p queue.Payload
		if err := json.Unmarshal(t.Payload(), &p); err != nil {
			slog.Error("bad task payload", "type", t.Type(), "err", err)
			return nil
		}
		log := slog.With("job", p.JobID, "type", t.Type())
		job, err := w.store.GetJob(ctx, p.JobID)
		if err != nil {
			log.Warn("job not found", "err", err)
			return nil
		}
		if err := w.store.StartJob(ctx, job.ID); err != nil {
			return err
		}

		message, err := run(ctx, fn, job)
		// Record the outcome even if the task context was cancelled.
		final := context.WithoutCancel(ctx)
		if err != nil {
			log.Error("job failed", "err", err)
			_ = w.store.FinishJob(final, job.ID, message, err.Error())
		} else {
			log.Info("job succeeded", "message", message)
			_ = w.store.FinishJob(final, job.ID, message, "")
		}
		return nil
	}
}

func run(ctx context.Context, fn jobFunc, job *store.Job) (msg string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return fn(ctx, job)
}

func (w *Worker) crawl(ctx context.Context, job *store.Job) (string, error) {
	if job.URL == nil {
		return "", errors.New("crawl job has no URL")
	}
	src, err := scraper.Get(*job.URL)
	if err != nil {
		return "", err
	}
	if err := w.store.SetJobProgress(ctx, job.ID, 0, 0, "Fetching novel info"); err != nil {
		return "", err
	}

	info, err := scraper.FetchNovel(ctx, w.scraper, src, *job.URL)
	if err != nil {
		return "", err
	}
	novelID, err := w.store.UpsertNovel(ctx, info)
	if err != nil {
		return "", err
	}
	if err := w.store.SetJobNovel(ctx, job.ID, novelID); err != nil {
		return "", err
	}

	pending, err := w.store.PendingChapters(ctx, novelID, intOption(job.Options, "max_chapters"))
	if err != nil {
		return "", err
	}
	total := len(pending)
	status := fmt.Sprintf("Downloading %d chapters", total)
	if err := w.store.SetJobProgress(ctx, job.ID, 0, total, status); err != nil {
		return "", err
	}

	failed := 0
	for i, p := range pending {
		ch, err := scraper.FetchChapter(ctx, w.scraper, src, p.Ref)
		switch {
		case ctx.Err() != nil:
			return "", ctx.Err()
		case err != nil: // one bad chapter must not kill the job
			failed++
			slog.Warn("chapter failed", "novel", info.URL, "index", p.Ref.Index, "err", err)
		default:
			if err := w.store.SaveChapterContent(ctx, p.ID, ch.ContentHTML); err != nil {
				return "", err
			}
		}
		if err := w.store.SetJobProgress(ctx, job.ID, i+1, total, status); err != nil {
			return "", err
		}
	}

	msg := fmt.Sprintf("Downloaded %d/%d chapters", total-failed, total)
	if failed > 0 {
		msg += fmt.Sprintf(" (%d failed, run update to retry)", failed)
	}
	return msg, nil
}

func (w *Worker) bindEpub(ctx context.Context, job *store.Job) (string, error) {
	if job.NovelID == nil {
		return "", errors.New("novel no longer exists")
	}
	novel, err := w.store.GetNovel(ctx, *job.NovelID)
	if err != nil {
		return "", err
	}
	chapters, err := w.store.DownloadedChapters(ctx, novel.ID)
	if err != nil {
		return "", err
	}
	if len(chapters) == 0 {
		return "", errors.New("no downloaded chapters to bind")
	}
	if err := w.store.SetJobProgress(ctx, job.ID, 0, len(chapters), fmt.Sprintf("Binding %d chapters", len(chapters))); err != nil {
		return "", err
	}

	book := epub.Book{
		Identifier: fmt.Sprintf("urn:pagehouse:novel:%d", novel.ID),
		Title:      novel.Title,
		Author:     deref(novel.Author),
		Language:   novel.Language,
		Synopsis:   deref(novel.Synopsis),
		SourceURL:  novel.URL,
		Cover:      w.fetchCover(ctx, deref(novel.CoverURL)),
	}
	for _, c := range chapters {
		book.Chapters = append(book.Chapters, epub.Chapter{Index: c.Index, Title: c.Title, HTML: c.HTML})
	}
	if err := epub.Write(w.cfg.EpubPath(novel.ID), book); err != nil {
		return "", err
	}
	if err := w.store.SetJobProgress(ctx, job.ID, len(chapters), len(chapters), ""); err != nil {
		return "", err
	}
	return fmt.Sprintf("EPUB ready (%d chapters)", len(chapters)), nil
}

// fetchCover downloads the cover image; a missing cover is not an error.
func (w *Worker) fetchCover(ctx context.Context, url string) []byte {
	if url == "" {
		return nil
	}
	body, _, err := w.scraper.Get(ctx, url)
	if err != nil {
		slog.Warn("cover download failed", "url", url, "err", err)
		return nil
	}
	return body
}

func intOption(opts map[string]any, key string) int {
	switch v := opts[key].(type) {
	case float64: // JSON numbers decode as float64
		return int(v)
	case int:
		return v
	}
	return 0
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
