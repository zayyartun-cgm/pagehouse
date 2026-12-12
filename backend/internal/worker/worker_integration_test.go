package worker

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/hibiken/asynq"

	"pagehouse/backend/internal/config"
	"pagehouse/backend/internal/queue"
	"pagehouse/backend/internal/store"
	"pagehouse/backend/internal/testdb"
	"pagehouse/scraper"
)

// fakeSite serves a 3-chapter novel; chapter 3 always returns 404.
func fakeSite(t *testing.T) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /novel", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<h1>Local Novel</h1><p class="author">Ann Author</p>
			<ul><li><a href="/c/1">One</a></li><li><a href="/c/2">Two</a></li><li><a href="/c/3">Three</a></li></ul>`)
	})
	mux.HandleFunc("GET /c/{n}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("n") == "3" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, `<div id="content"><p>Text of chapter %s<br>line two</p><script>x()</script></div>`, r.PathValue("n"))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

// localSource is registered for 127.0.0.1, the httptest server's host.
type localSource struct{ base string }

func (s localSource) Info() scraper.SourceInfo {
	return scraper.SourceInfo{Name: "Local Test", BaseURLs: []string{s.base}, Language: "en"}
}

func (localSource) ParseNovel(doc *goquery.Document, url string) (*scraper.Novel, error) {
	n := &scraper.Novel{URL: url, Title: scraper.Text(doc.Find("h1")), Author: scraper.Text(doc.Find(".author"))}
	doc.Find("li a").Each(func(i int, a *goquery.Selection) {
		n.Chapters = append(n.Chapters, scraper.ChapterRef{Index: i + 1, Title: a.Text(), URL: scraper.Resolve(url, a.AttrOr("href", ""))})
	})
	return n, nil
}

func (localSource) ParseChapter(doc *goquery.Document, ref scraper.ChapterRef) (*scraper.Chapter, error) {
	html, err := scraper.CleanHTML(doc.Find("#content"))
	return &scraper.Chapter{Index: ref.Index, Title: ref.Title, URL: ref.URL, ContentHTML: html}, err
}

func TestCrawlAndBindEpub(t *testing.T) {
	ctx := context.Background()
	pool := testdb.Pool(t)
	site := fakeSite(t)
	scraper.Register(localSource{base: site.URL})

	cfg := config.Config{DataDir: t.TempDir()}
	st := store.New(pool, cfg.EpubPath)
	w := &Worker{cfg: cfg, store: st, scraper: scraper.NewClient(scraper.WithPerHostLimit(4, 0), scraper.WithMaxRetries(0))}
	var jobIDs []string
	testdb.DeleteJobs(t, pool, &jobIDs)

	run := func(kind, taskType string, fn jobFunc, url *string, novelID *int64, opts map[string]any) *store.Job {
		t.Helper()
		job, err := st.CreateJob(ctx, kind, url, novelID, opts)
		if err != nil {
			t.Fatal(err)
		}
		jobIDs = append(jobIDs, job.ID)
		payload, _ := json.Marshal(queue.Payload{JobID: job.ID})
		if err := w.handle(fn)(ctx, asynq.NewTask(taskType, payload)); err != nil {
			t.Fatal(err)
		}
		job, err = st.GetJob(ctx, job.ID)
		if err != nil {
			t.Fatal(err)
		}
		return job
	}

	// 1. Crawl with a limit of 2 chapters.
	url := site.URL + "/novel"
	job := run(store.KindCrawl, queue.TypeCrawl, w.crawl, &url, nil, map[string]any{"max_chapters": 2})
	if job.Status != store.StatusSucceeded || job.NovelID == nil || job.Progress != 2 || job.Total != 2 {
		t.Fatalf("first crawl = %+v (error %v)", job, deref(job.Error))
	}
	novelID := *job.NovelID
	t.Cleanup(func() { _ = st.DeleteNovel(context.Background(), novelID) })

	// 2. Update: only chapter 3 is pending, and it 404s.
	job = run(store.KindCrawl, queue.TypeCrawl, w.crawl, &url, &novelID, nil)
	if job.Status != store.StatusSucceeded || job.Total != 1 || !strings.Contains(deref(job.Message), "1 failed") {
		t.Fatalf("update crawl = status %s total %d message %q", job.Status, job.Total, deref(job.Message))
	}

	detail, err := st.GetNovelDetail(ctx, novelID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Title != "Local Novel" || deref(detail.Author) != "Ann Author" || detail.ChapterCount != 3 || detail.FetchedCount != 2 {
		t.Fatalf("novel = %+v", detail.Novel)
	}
	ch, err := st.GetChapter(ctx, novelID, 2)
	if err != nil || !strings.Contains(ch.ContentHTML, "Text of chapter 2") || strings.Contains(ch.ContentHTML, "script") {
		t.Fatalf("chapter 2 = %q, %v", ch.ContentHTML, err)
	}

	// 3. Bind the EPUB.
	job = run(store.KindEpub, queue.TypeEpub, w.bindEpub, nil, &novelID, nil)
	if job.Status != store.StatusSucceeded {
		t.Fatalf("epub job = %+v (error %v)", job, deref(job.Error))
	}
	zr, err := zip.OpenReader(cfg.EpubPath(novelID))
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var chapters int
	for _, f := range zr.File {
		if strings.HasPrefix(filepath.Base(f.Name), "chapter_") {
			chapters++
		}
	}
	if chapters != 2 {
		t.Errorf("EPUB has %d chapters, want 2", chapters)
	}
}
