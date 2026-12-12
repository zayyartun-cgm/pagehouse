package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hibiken/asynq"

	"pagehouse/backend/internal/config"
	"pagehouse/backend/internal/epub"
	"pagehouse/backend/internal/queue"
	"pagehouse/backend/internal/store"
	"pagehouse/backend/internal/testdb"
	"pagehouse/scraper"
)

// Integration: needs TEST_DATABASE_URL and TEST_REDIS_URL (set by `make test` and CI).
// Use a Redis database no worker consumes (e.g. /15), so enqueued tasks stay put.
type env struct {
	t       *testing.T
	h       http.Handler
	cfg     config.Config
	st      *store.Store
	novelID int64
	jobIDs  []string
}

func setup(t *testing.T) *env {
	redisURL := os.Getenv("TEST_REDIS_URL")
	if redisURL == "" {
		t.Skip("TEST_REDIS_URL not set; skipping API integration test")
	}
	pool := testdb.Pool(t)
	cfg := config.Config{DataDir: t.TempDir(), CORSOrigins: []string{"http://localhost:5173"}, JobTimeout: time.Minute}
	st := store.New(pool, cfg.EpubPath)
	q, err := queue.NewClient(redisURL, cfg.JobTimeout)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })

	opt, _ := asynq.ParseRedisURI(redisURL)
	insp := asynq.NewInspector(opt)
	t.Cleanup(func() {
		_, _ = insp.DeleteAllPendingTasks("default")
		insp.Close()
	})

	e := &env{t: t, h: New(cfg, st, q), cfg: cfg, st: st}
	testdb.DeleteJobs(t, pool, &e.jobIDs)

	// Seed a novel with 3 chapters, 2 downloaded.
	url := fmt.Sprintf("https://www.royalroad.com/fiction/%d/api-test", time.Now().UnixNano())
	info := &scraper.Novel{URL: url, Source: "Royal Road", Title: "API Test Novel", Author: "Tester", Language: "en"}
	for i := 1; i <= 3; i++ {
		info.Chapters = append(info.Chapters, scraper.ChapterRef{Index: i, Title: fmt.Sprintf("Ch %d", i), URL: fmt.Sprintf("%s/c/%d", url, i)})
	}
	ctx := context.Background()
	if e.novelID, err = st.UpsertNovel(ctx, info); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteNovel(context.Background(), e.novelID) })
	pending, _ := st.PendingChapters(ctx, e.novelID, 2)
	for _, p := range pending {
		if err := st.SaveChapterContent(ctx, p.ID, fmt.Sprintf("<p>Body %d</p>", p.Ref.Index)); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

// call performs a request and decodes a JSON body into out (if non-nil).
func (e *env) call(method, path, body string, wantStatus int, out any) string {
	e.t.Helper()
	rec := do(e.t, e.h, method, path, body)
	if rec.Code != wantStatus {
		e.t.Fatalf("%s %s = %d, want %d; body: %s", method, path, rec.Code, wantStatus, rec.Body)
	}
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			e.t.Fatalf("decode %s %s: %v", method, path, err)
		}
	}
	return rec.Body.String()
}

func (e *env) path(format string, args ...any) string {
	return fmt.Sprintf("/api/v1/novels/%d"+format, append([]any{e.novelID}, args...)...)
}

func TestHealth(t *testing.T) {
	e := setup(t)
	var body map[string]string
	e.call(http.MethodGet, "/api/health", "", http.StatusOK, &body)
	if body["status"] != "ok" {
		t.Errorf("health = %v", body)
	}
}

func TestNovelEndpoints(t *testing.T) {
	e := setup(t)

	var novels []store.Novel
	e.call(http.MethodGet, "/api/v1/novels", "", http.StatusOK, &novels)
	var found *store.Novel
	for i := range novels {
		if novels[i].ID == e.novelID {
			found = &novels[i]
		}
	}
	if found == nil || found.ChapterCount != 3 || found.FetchedCount != 2 || found.HasEpub || *found.Author != "Tester" {
		t.Fatalf("novel in list = %+v", found)
	}

	var detail store.NovelDetail
	e.call(http.MethodGet, e.path(""), "", http.StatusOK, &detail)
	if detail.Title != "API Test Novel" || len(detail.Chapters) != 3 || !detail.Chapters[0].IsFetched || detail.Chapters[2].IsFetched {
		t.Errorf("detail = %+v", detail)
	}

	var problem struct{ Detail string }
	e.call(http.MethodGet, "/api/v1/novels/999999999", "", http.StatusNotFound, &problem)
	if problem.Detail != "Novel not found" {
		t.Errorf("404 detail = %q", problem.Detail)
	}
	e.call(http.MethodGet, "/api/v1/novels/abc", "", http.StatusUnprocessableEntity, nil)
}

func TestChapterEndpoint(t *testing.T) {
	e := setup(t)

	var ch store.ChapterOut
	e.call(http.MethodGet, e.path("/chapters/1"), "", http.StatusOK, &ch)
	if ch.ContentHTML != "<p>Body 1</p>" || ch.NovelTitle != "API Test Novel" || ch.PrevIndex != nil || ch.NextIndex == nil || *ch.NextIndex != 2 {
		t.Errorf("chapter 1 = %+v", ch)
	}
	e.call(http.MethodGet, e.path("/chapters/2"), "", http.StatusOK, &ch)
	if ch.PrevIndex == nil || *ch.PrevIndex != 1 || ch.NextIndex == nil || *ch.NextIndex != 3 {
		t.Errorf("chapter 2 nav = prev %v next %v", ch.PrevIndex, ch.NextIndex)
	}

	var problem struct{ Detail string }
	e.call(http.MethodGet, e.path("/chapters/3"), "", http.StatusNotFound, &problem)
	if problem.Detail != "Chapter not downloaded yet" {
		t.Errorf("detail = %q", problem.Detail)
	}
	e.call(http.MethodGet, e.path("/chapters/99"), "", http.StatusNotFound, nil)
	e.call(http.MethodGet, e.path("/chapters/0"), "", http.StatusUnprocessableEntity, nil)
}

func TestEpubDownloadAndDelete(t *testing.T) {
	e := setup(t)

	var problem struct{ Detail string }
	e.call(http.MethodGet, e.path("/epub"), "", http.StatusNotFound, &problem)
	if problem.Detail != "EPUB not built yet" {
		t.Errorf("detail = %q", problem.Detail)
	}

	if err := epub.Write(e.cfg.EpubPath(e.novelID), epub.Book{Identifier: "x", Title: "API Test Novel"}); err != nil {
		t.Fatal(err)
	}
	rec := do(t, e.h, http.MethodGet, e.path("/epub"), "")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/epub+zip" ||
		rec.Header().Get("Content-Disposition") != `attachment; filename="API Test Novel.epub"` ||
		!strings.HasPrefix(rec.Body.String(), "PK") {
		t.Fatalf("download = %d %v", rec.Code, rec.Header())
	}
	var detail store.NovelDetail
	e.call(http.MethodGet, e.path(""), "", http.StatusOK, &detail)
	if !detail.HasEpub {
		t.Error("has_epub should be true after the file exists")
	}

	e.call(http.MethodDelete, e.path(""), "", http.StatusNoContent, nil)
	if _, err := os.Stat(e.cfg.EpubPath(e.novelID)); !os.IsNotExist(err) {
		t.Error("EPUB file should be removed with the novel")
	}
	e.call(http.MethodGet, e.path(""), "", http.StatusNotFound, nil)
	e.call(http.MethodDelete, e.path(""), "", http.StatusNotFound, nil)
	e.call(http.MethodGet, "/api/v1/novels/abc/epub", "", http.StatusNotFound, nil)
}

func TestJobEndpoints(t *testing.T) {
	e := setup(t)

	var job store.Job
	e.call(http.MethodPost, "/api/v1/jobs", `{"url":"https://www.royalroad.com/fiction/1/x","max_chapters":3}`, http.StatusAccepted, &job)
	e.jobIDs = append(e.jobIDs, job.ID)
	if job.Kind != store.KindCrawl || job.Status != store.StatusQueued || job.Options["max_chapters"] != float64(3) {
		t.Errorf("crawl job = %+v", job)
	}

	var update, build store.Job
	e.call(http.MethodPost, e.path("/update"), "", http.StatusAccepted, &update)
	e.call(http.MethodPost, e.path("/epub"), "", http.StatusAccepted, &build)
	e.jobIDs = append(e.jobIDs, update.ID, build.ID)
	if update.Kind != store.KindCrawl || *update.NovelID != e.novelID || build.Kind != store.KindEpub || *build.NovelID != e.novelID {
		t.Errorf("update = %+v, build = %+v", update, build)
	}
	e.call(http.MethodPost, "/api/v1/novels/999999999/epub", "", http.StatusNotFound, nil)

	var got store.Job
	e.call(http.MethodGet, "/api/v1/jobs/"+job.ID, "", http.StatusOK, &got)
	if got.ID != job.ID {
		t.Errorf("get job = %+v", got)
	}
	var jobs []store.Job
	e.call(http.MethodGet, "/api/v1/jobs?limit=200", "", http.StatusOK, &jobs)
	seen := map[string]bool{}
	for _, j := range jobs {
		seen[j.ID] = true
	}
	if !seen[job.ID] || !seen[update.ID] || !seen[build.ID] {
		t.Error("job list misses the new jobs")
	}
	e.call(http.MethodGet, "/api/v1/jobs?limit=0", "", http.StatusUnprocessableEntity, nil)
	e.call(http.MethodGet, "/api/v1/jobs/not-a-uuid", "", http.StatusUnprocessableEntity, nil)
	e.call(http.MethodGet, "/api/v1/jobs/00000000-0000-0000-0000-000000000000", "", http.StatusNotFound, nil)
}

func TestJobEventsStream(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	url := "https://test.invalid/sse"
	job, err := e.st.CreateJob(ctx, store.KindCrawl, &url, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	e.jobIDs = append(e.jobIDs, job.ID)
	if err := e.st.FinishJob(ctx, job.ID, "all done", ""); err != nil {
		t.Fatal(err)
	}

	// A finished job sends one event and closes the stream.
	rec := do(t, e.h, http.MethodGet, "/api/v1/jobs/"+job.ID+"/events", "")
	if rec.Header().Get("Content-Type") != "text/event-stream" {
		t.Errorf("content type = %q", rec.Header().Get("Content-Type"))
	}
	events := strings.Split(strings.TrimSpace(rec.Body.String()), "\n\n")
	if len(events) != 1 || !strings.HasPrefix(events[0], "data: ") {
		t.Fatalf("events = %q", events)
	}
	var streamed store.Job
	if err := json.Unmarshal([]byte(strings.TrimPrefix(events[0], "data: ")), &streamed); err != nil {
		t.Fatal(err)
	}
	if streamed.Status != store.StatusSucceeded || *streamed.Message != "all done" {
		t.Errorf("streamed = %+v", streamed)
	}

	rec = do(t, e.h, http.MethodGet, "/api/v1/jobs/00000000-0000-0000-0000-000000000000/events", "")
	if !strings.HasPrefix(rec.Body.String(), "event: error") {
		t.Errorf("unknown job stream = %q", rec.Body.String())
	}
}

func TestJobEventsStreamsProgressUntilFinished(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	url := "https://test.invalid/sse-live"
	job, err := e.st.CreateJob(ctx, store.KindCrawl, &url, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	e.jobIDs = append(e.jobIDs, job.ID)

	go func() {
		time.Sleep(300 * time.Millisecond)
		_ = e.st.SetJobProgress(ctx, job.ID, 1, 2, "halfway")
		time.Sleep(1200 * time.Millisecond)
		_ = e.st.FinishJob(ctx, job.ID, "finished", "")
	}()

	rec := do(t, e.h, http.MethodGet, "/api/v1/jobs/"+job.ID+"/events", "")
	body := rec.Body.String()
	for _, want := range []string{`"status":"queued"`, `"message":"halfway"`, `"status":"succeeded"`} {
		if !strings.Contains(body, want) {
			t.Errorf("stream missing %s:\n%s", want, body)
		}
	}
}
