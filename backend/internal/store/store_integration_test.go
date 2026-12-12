package store_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"pagehouse/backend/internal/store"
	"pagehouse/backend/internal/testdb"
	"pagehouse/scraper"
)

func newStore(t *testing.T) (*store.Store, *pgxpool.Pool) {
	dir := t.TempDir()
	pool := testdb.Pool(t)
	return store.New(pool, func(id int64) string {
		return filepath.Join(dir, fmt.Sprintf("%d.epub", id))
	}), pool
}

func TestUpsertNovelKeepsContentUnlessURLChanges(t *testing.T) {
	ctx := context.Background()
	st, _ := newStore(t)
	url := fmt.Sprintf("https://test.invalid/novel/%d", time.Now().UnixNano())

	info := &scraper.Novel{URL: url, Source: "Test", Title: "First title", Language: "en", Chapters: []scraper.ChapterRef{
		{Index: 1, Title: "One", URL: url + "/1"},
		{Index: 2, Title: "Two", URL: url + "/2"},
	}}
	id, err := st.UpsertNovel(ctx, info)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteNovel(context.Background(), id) })

	// Download both chapters.
	pending, err := st.PendingChapters(ctx, id, 1)
	if err != nil || len(pending) != 1 || pending[0].Ref.Index != 1 {
		t.Fatalf("PendingChapters(limit 1) = %+v, %v", pending, err)
	}
	pending, _ = st.PendingChapters(ctx, id, 0)
	for _, p := range pending {
		if err := st.SaveChapterContent(ctx, p.ID, fmt.Sprintf("<p>%d</p>", p.Ref.Index)); err != nil {
			t.Fatal(err)
		}
	}

	// Re-crawl: new title, chapter 1 unchanged, chapter 2 moved, chapter 3 added.
	info.Title = "Second title"
	info.Chapters = []scraper.ChapterRef{
		{Index: 1, Title: "One (renamed)", URL: url + "/1"},
		{Index: 2, Title: "Two", URL: url + "/2-new"},
		{Index: 3, Title: "Three", URL: url + "/3"},
	}
	id2, err := st.UpsertNovel(ctx, info)
	if err != nil || id2 != id {
		t.Fatalf("second upsert id = %d (want %d), err %v", id2, id, err)
	}

	detail, err := st.GetNovelDetail(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Title != "Second title" || detail.ChapterCount != 3 || detail.FetchedCount != 1 {
		t.Errorf("detail = title %q, %d chapters, %d fetched; want Second title, 3, 1",
			detail.Title, detail.ChapterCount, detail.FetchedCount)
	}
	fetched := map[int]bool{}
	for _, c := range detail.Chapters {
		fetched[c.Index] = c.IsFetched
	}
	if !fetched[1] || fetched[2] || fetched[3] {
		t.Errorf("fetched = %v; want only chapter 1 kept", fetched)
	}

	ch, err := st.GetChapter(ctx, id, 1)
	if err != nil {
		t.Fatal(err)
	}
	if ch.Title != "One (renamed)" || ch.ContentHTML != "<p>1</p>" || ch.PrevIndex != nil || *ch.NextIndex != 2 {
		t.Errorf("chapter 1 = %+v", ch)
	}
	if _, err := st.GetChapter(ctx, id, 2); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("GetChapter(not downloaded) err = %v, want ErrNotFound", err)
	}
}

func TestJobLifecycle(t *testing.T) {
	ctx := context.Background()
	st, pool := newStore(t)
	url := "https://test.invalid/job"

	job, err := st.CreateJob(ctx, store.KindCrawl, &url, nil, map[string]any{"max_chapters": 5})
	if err != nil {
		t.Fatal(err)
	}
	testdb.DeleteJobs(t, pool, &[]string{job.ID})
	if job.Status != store.StatusQueued || job.Options["max_chapters"] != float64(5) {
		t.Fatalf("new job = %+v", job)
	}

	if err := st.StartJob(ctx, job.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.SetJobProgress(ctx, job.ID, 3, 5, "working"); err != nil {
		t.Fatal(err)
	}
	if err := st.FinishJob(ctx, job.ID, "", "boom"); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetJob(ctx, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != store.StatusFailed || got.Progress != 3 || *got.Message != "working" ||
		*got.Error != "boom" || got.StartedAt == nil || got.FinishedAt == nil || !got.Finished() {
		t.Errorf("finished job = %+v", got)
	}

	for _, id := range []string{"not-a-uuid", "00000000-0000-0000-0000-000000000000"} {
		if _, err := st.GetJob(ctx, id); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("GetJob(%q) err = %v, want ErrNotFound", id, err)
		}
	}
}
