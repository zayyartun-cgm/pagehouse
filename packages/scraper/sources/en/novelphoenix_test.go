package en

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/PuerkitoBio/goquery"

	"pagehouse/scraper"
)

const novelURL = "https://novelphoenix.net/example-fiction.html"

func load(t *testing.T, name string) *goquery.Document {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	doc, err := goquery.NewDocumentFromReader(f)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func readFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func check(t *testing.T, field, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %q, want %q", field, got, want)
	}
}

func TestNovelURL(t *testing.T) {
	cases := map[string]string{
		"https://novelphoenix.net/example-fiction.html":                    novelURL,
		"https://novelphoenix.net/example-fiction.html?page=3":             novelURL,
		"https://novelphoenix.net/example-fiction/chapter-2-the-road.html": novelURL,
		"https://novelphoenix.net/example-fiction":                         novelURL,
		"  https://novelphoenix.net/example-fiction.html#link1  ":          novelURL,
		"http://127.0.0.1:8080/example-fiction/chapter-1.html":             "http://127.0.0.1:8080/example-fiction.html",
	}
	for in, want := range cases {
		got, err := NovelPhoenix{}.NovelURL(in)
		if err != nil || got != want {
			t.Errorf("NovelURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"https://novelphoenix.net/", "not a url", ""} {
		if _, err := (NovelPhoenix{}).NovelURL(bad); err == nil {
			t.Errorf("NovelURL(%q) should fail", bad)
		}
	}
}

func TestParseNovel(t *testing.T) {
	novel, err := NovelPhoenix{}.ParseNovel(load(t, "novelphoenix_novel.html"), novelURL)
	if err != nil {
		t.Fatal(err)
	}
	check(t, "title", novel.Title, "Example Fiction")
	check(t, "author", novel.Author, "Jane Writer, J. W.")
	check(t, "cover", novel.CoverURL, "https://novelphoenix.net/uploads/thumbs/example-fiction-cover.jpg")
	check(t, "synopsis", novel.Synopsis, "First paragraph of the synopsis.\n\nSecond paragraph.")
	// Only the full chapter list counts, not the "latest chapters" box.
	if len(novel.Chapters) != 2 {
		t.Fatalf("got %d chapters, want 2: %+v", len(novel.Chapters), novel.Chapters)
	}
	check(t, "chapter 1 title", novel.Chapters[0].Title, "Chapter 1 – Prologue")
	check(t, "chapter 2 url", novel.Chapters[1].URL, "https://novelphoenix.net/example-fiction/chapter-2-the-road.html")
	if novel.Chapters[1].Index != 2 {
		t.Errorf("chapter 2 index = %d", novel.Chapters[1].Index)
	}
}

func TestParseChapterListJSON(t *testing.T) {
	refs, err := parseChapterListJSON(readFile(t, "novelphoenix_chapters_page2.json"), novelURL)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 2 {
		t.Fatalf("got %d refs", len(refs))
	}
	check(t, "title", refs[0].Title, "Chapter 3 – The City")
	check(t, "url", refs[1].URL, "https://novelphoenix.net/example-fiction/chapter-4-the-tower.html")

	if _, err := parseChapterListJSON([]byte(`{"code":500,"html":""}`), novelURL); !errors.Is(err, scraper.ErrParse) {
		t.Errorf("code 500 err = %v", err)
	}
	if _, err := parseChapterListJSON([]byte(`<html>`), novelURL); !errors.Is(err, scraper.ErrParse) {
		t.Errorf("non-JSON err = %v", err)
	}
}

// fakeNovelPhoenix serves the fixtures the way the real site does.
func fakeNovelPhoenix(t *testing.T) (*httptest.Server, *atomic.Int32) {
	var listCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/example-fiction.html":
			_, _ = w.Write(readFile(t, "novelphoenix_novel.html"))
		case r.URL.Path == "/ajax-chapter-list":
			listCalls.Add(1)
			q := r.URL.Query()
			if q.Get("novelId") != "77" || q.Get("pageSize") != "2" {
				http.Error(w, "bad query "+r.URL.RawQuery, http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(readFile(t, "novelphoenix_chapters_page"+q.Get("page")+".json"))
		case strings.HasPrefix(r.URL.Path, "/example-fiction/"):
			_, _ = w.Write(readFile(t, "novelphoenix_chapter.html"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &listCalls
}

func TestFetchNovelReadsEveryChapterListPage(t *testing.T) {
	srv, listCalls := fakeNovelPhoenix(t)
	c := scraper.NewClient(scraper.WithPerHostLimit(2, 0))

	// A chapter URL works as well as the novel URL.
	novel, err := scraper.FetchNovel(context.Background(), c, NovelPhoenix{}, srv.URL+"/example-fiction/chapter-2-the-road.html")
	if err != nil {
		t.Fatal(err)
	}
	check(t, "url", novel.URL, srv.URL+"/example-fiction.html")
	check(t, "source", novel.Source, "NovelPhoenix")
	check(t, "language", novel.Language, "en")
	if listCalls.Load() != 2 {
		t.Errorf("chapter list requests = %d, want 2 (pages 2 and 3)", listCalls.Load())
	}

	want := []string{"Chapter 1 – Prologue", "Chapter 2 – The Road", "Chapter 3 – The City", "Chapter 4 – The Tower", "Chapter 5: The End"}
	if len(novel.Chapters) != len(want) {
		t.Fatalf("got %d chapters, want %d (duplicates removed): %+v", len(novel.Chapters), len(want), novel.Chapters)
	}
	for i, ch := range novel.Chapters {
		if ch.Index != i+1 || ch.Title != want[i] || !strings.HasPrefix(ch.URL, srv.URL+"/example-fiction/") {
			t.Errorf("chapter %d = %+v", i+1, ch)
		}
	}

	ch, err := scraper.FetchChapter(context.Background(), c, NovelPhoenix{}, novel.Chapters[1])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ch.ContentHTML, "<em>long</em>") {
		t.Errorf("content = %q", ch.ContentHTML)
	}
}

func TestFetchNovelFailsWhenAChapterListPageFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/example-fiction.html" {
			_, _ = w.Write(readFile(t, "novelphoenix_novel.html"))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	_, err := scraper.FetchNovel(context.Background(), scraper.NewClient(), NovelPhoenix{}, srv.URL+"/example-fiction.html")
	if err == nil || !strings.Contains(err.Error(), "chapter list page") {
		t.Errorf("err = %v, want a chapter list page error", err)
	}
}

func TestParseChapterIsSanitized(t *testing.T) {
	ref := scraper.ChapterRef{Index: 2, Title: "Chapter 2 – The Road", URL: novelURL}
	ch, err := NovelPhoenix{}.ParseChapter(load(t, "novelphoenix_chapter.html"), ref)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<p>The road was <em>long</em>.</p>", "She kept walking &amp; smiling.", "The next chapter of her life began."} {
		if !strings.Contains(ch.ContentHTML, want) {
			t.Errorf("content missing %q:\n%s", want, ch.ContentHTML)
		}
	}
	for _, bad := range []string{"script", "trackRead", "hidden watermark", "iframe", "Next Chapter", "Previous Chapter", "&gt;&gt;&gt;", "<p> </p>"} {
		if strings.Contains(ch.ContentHTML, bad) {
			t.Errorf("content contains %q:\n%s", bad, ch.ContentHTML)
		}
	}

	ch, err = NovelPhoenix{}.ParseChapter(load(t, "novelphoenix_chapter.html"), scraper.ChapterRef{Index: 2, URL: novelURL})
	if err != nil || ch.Title != "Chapter 2 – The Road" {
		t.Errorf("title from page = %q, %v", ch.Title, err)
	}
}

func TestParseErrors(t *testing.T) {
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader("<p>nothing</p>"))
	if _, err := (NovelPhoenix{}).ParseNovel(doc, novelURL); !errors.Is(err, scraper.ErrParse) {
		t.Errorf("ParseNovel err = %v, want ErrParse", err)
	}
	if _, err := (NovelPhoenix{}).ParseChapter(doc, scraper.ChapterRef{Index: 1, URL: novelURL}); !errors.Is(err, scraper.ErrParse) {
		t.Errorf("ParseChapter err = %v, want ErrParse", err)
	}
}

func TestParseSearch(t *testing.T) {
	searchURL := "https://novelphoenix.net/search?keyword=x"
	results := parseNovelPhoenixSearch(load(t, "novelphoenix_search.html"), searchURL)
	if len(results) != 2 {
		t.Fatalf("got %d results, want 2: %+v", len(results), results)
	}
	if results[0].Title != "First Result" || results[0].URL != "https://novelphoenix.net/first-result.html" || results[0].Source != "NovelPhoenix" {
		t.Errorf("result 0 = %+v", results[0])
	}
	check(t, "result 1 title", results[1].Title, "Second Result")
}

func TestRegistry(t *testing.T) {
	for _, u := range []string{
		"https://novelphoenix.net/example-fiction.html",
		"https://www.novelphoenix.net/example-fiction.html",
		"HTTPS://NOVELPHOENIX.NET/example-fiction/chapter-1.html",
	} {
		if _, ok := scraper.Find(u).(NovelPhoenix); !ok {
			t.Errorf("Find(%q) did not return NovelPhoenix", u)
		}
	}
	if scraper.Find("https://novelphoenix.com/novel/example") != nil {
		t.Error("novelphoenix.com should not be supported (it blocks automated requests)")
	}
	if !scraper.SupportsSearch(NovelPhoenix{}) {
		t.Error("NovelPhoenix should support search")
	}
}
