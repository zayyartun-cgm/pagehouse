package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"pagehouse/backend/internal/store"
	"pagehouse/scraper"
)

type CrawlRequest struct {
	URL         string `json:"url" format:"uri" doc:"Novel page URL"`
	MaxChapters int    `json:"max_chapters,omitempty" minimum:"1" doc:"Only download this many missing chapters (handy for testing)"`
}

type crawlInput struct{ Body CrawlRequest }

type listJobsInput struct {
	Limit int `query:"limit" minimum:"1" maximum:"200" default:"50"`
}

type jobIDInput struct {
	ID string `path:"id" format:"uuid"`
}

type jobsOutput struct{ Body []*store.Job }

func (s *Server) registerJobs(api huma.API) {
	tags := []string{"jobs"}

	huma.Register(api, huma.Operation{
		OperationID: "create-crawl-job", Method: http.MethodPost, Path: "/api/v1/jobs",
		Summary:     "Start crawling a novel by URL",
		Description: "Returns immediately. Follow progress via GET /api/v1/jobs/{id}/events (Server-Sent Events).",
		Tags:        tags, DefaultStatus: http.StatusAccepted,
	}, func(ctx context.Context, in *crawlInput) (*jobOutput, error) {
		if scraper.Find(in.Body.URL) == nil {
			return nil, huma.Error422UnprocessableEntity("No source supports this URL")
		}
		opts := map[string]any{}
		if in.Body.MaxChapters > 0 {
			opts["max_chapters"] = in.Body.MaxChapters
		}
		job, err := s.startJob(ctx, store.KindCrawl, &in.Body.URL, nil, opts)
		if err != nil {
			return nil, err
		}
		return &jobOutput{Body: job}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-jobs", Method: http.MethodGet, Path: "/api/v1/jobs",
		Summary: "Recent jobs", Tags: tags,
	}, func(ctx context.Context, in *listJobsInput) (*jobsOutput, error) {
		jobs, err := s.store.ListJobs(ctx, in.Limit)
		if err != nil {
			return nil, internalError(err, "")
		}
		return &jobsOutput{Body: jobs}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-job", Method: http.MethodGet, Path: "/api/v1/jobs/{id}",
		Summary: "One job", Tags: tags,
	}, func(ctx context.Context, in *jobIDInput) (*jobOutput, error) {
		job, err := s.store.GetJob(ctx, in.ID)
		if err != nil {
			return nil, internalError(err, "Job not found")
		}
		return &jobOutput{Body: job}, nil
	})
}

// startJob persists a job, then enqueues it. If enqueueing fails the job is marked failed.
func (s *Server) startJob(ctx context.Context, kind string, url *string, novelID *int64, opts map[string]any) (*store.Job, error) {
	job, err := s.store.CreateJob(ctx, kind, url, novelID, opts)
	if err != nil {
		return nil, internalError(err, "")
	}
	if err := s.queue.Enqueue(ctx, kind, job.ID); err != nil {
		slog.Error("enqueue failed", "job", job.ID, "err", err)
		_ = s.store.FinishJob(context.WithoutCancel(ctx), job.ID, "", "could not enqueue: "+err.Error())
		return nil, huma.Error503ServiceUnavailable("Job queue unavailable")
	}
	return job, nil
}

// jobEvents streams job state as Server-Sent Events until the job finishes
// or the client disconnects.
func (s *Server) jobEvents(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ctx := r.Context()
	rc := http.NewResponseController(w)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no") // tell nginx not to buffer
	w.WriteHeader(http.StatusOK)

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	var last string
	for {
		job, err := s.store.GetJob(ctx, id)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				fmt.Fprint(w, "event: error\ndata: {\"detail\":\"Job not found\"}\n\n")
				_ = rc.Flush()
			}
			return
		}
		payload, _ := json.Marshal(job)
		if string(payload) != last {
			fmt.Fprintf(w, "data: %s\n\n", payload)
			if err := rc.Flush(); err != nil {
				return
			}
			last = string(payload)
		}
		if job.Finished() {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
