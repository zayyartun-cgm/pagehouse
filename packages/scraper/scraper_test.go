package scraper

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// pageSource parses a minimal page; it relies on FetchNovel's defaults for Source and Language.
type pageSource struct{}

func (pageSource) Info() SourceInfo {
	return SourceInfo{Name: "Page Source", BaseURLs: []string{"https://page.test/"}, Language: "ja"}
}

func (pageSource) ParseNovel(doc *goquery.Document, url string) (*Novel, error) {
	title := Text(doc.Find("h1"))
	if title == "" {
		return nil, Parsef("no title")
	}
	return &Novel{URL: url, Title: title, Chapters: []ChapterRef{{Index: 1, Title: "One", URL: url + "/1"}}}, nil
}

func (pageSource) ParseChapter(doc *goquery.Document, ref ChapterRef) (*Chapter, error) {
	html, err := CleanHTML(doc.Find("#content"))
	return &Chapter{Index: ref.Index, Title: ref.Title, URL: ref.URL, ContentHTML: html}, err
}

// apiSource implements NovelFetcher and Searcher.
type apiSource struct{ pageSource }

func (apiSource) FetchNovel(ctx context.Context, c *Client, url string) (*Novel, error) {
	return &Novel{URL: url, Title: "From API", Source: "Custom", Language: "en"}, nil
}

func (apiSource) Search(context.Context, *Client, string) ([]SearchResult, error) { return nil, nil }

func TestFetchNovelParsesPageAndFillsDefaults(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<h1>My Novel</h1>`)
	}))
	defer srv.Close()

	novel, err := FetchNovel(context.Background(), NewClient(), pageSource{}, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if novel.Title != "My Novel" || novel.Source != "Page Source" || novel.Language != "ja" || len(novel.Chapters) != 1 {
		t.Errorf("novel = %+v", novel)
	}
}

func TestFetchNovelUsesNovelFetcher(t *testing.T) {
	novel, err := FetchNovel(context.Background(), NewClient(), apiSource{}, "https://page.test/n/1")
	if err != nil {
		t.Fatal(err)
	}
	if novel.Title != "From API" || novel.Source != "Custom" || novel.Language != "en" {
		t.Errorf("novel = %+v; NovelFetcher result should be kept as-is", novel)
	}
}

func TestFetchNovelPropagatesErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `<p>no heading</p>`)
	}))
	defer srv.Close()

	if _, err := FetchNovel(context.Background(), NewClient(), pageSource{}, srv.URL+"/missing"); err == nil {
		t.Error("want HTTP error for 404 page")
	}
	if _, err := FetchNovel(context.Background(), NewClient(), pageSource{}, srv.URL); !errors.Is(err, ErrParse) {
		t.Errorf("err = %v, want ErrParse", err)
	}
}

func TestFetchChapter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<div id="content"><p>Chapter text</p><script>x()</script></div>`)
	}))
	defer srv.Close()

	ch, err := FetchChapter(context.Background(), NewClient(), pageSource{}, ChapterRef{Index: 3, Title: "Three", URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if ch.Index != 3 || ch.Title != "Three" || ch.ContentHTML != "<p>Chapter text</p>" {
		t.Errorf("chapter = %+v", ch)
	}
}

func TestSupportsSearch(t *testing.T) {
	if SupportsSearch(pageSource{}) {
		t.Error("pageSource should not support search")
	}
	if !SupportsSearch(apiSource{}) {
		t.Error("apiSource should support search")
	}
}
