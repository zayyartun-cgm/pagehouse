package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"

	"pagehouse/scraper"
)

// localSource handles the httptest server's host (127.0.0.1).
type localSource struct{}

func (localSource) Info() scraper.SourceInfo {
	return scraper.SourceInfo{Name: "Local CLI Test", BaseURLs: []string{"http://127.0.0.1/"}, Language: "en"}
}

func (localSource) ParseNovel(doc *goquery.Document, url string) (*scraper.Novel, error) {
	n := &scraper.Novel{URL: url, Title: scraper.Text(doc.Find("h1"))}
	doc.Find("a").Each(func(i int, a *goquery.Selection) {
		n.Chapters = append(n.Chapters, scraper.ChapterRef{Index: i + 1, Title: a.Text(), URL: scraper.Resolve(url, a.AttrOr("href", ""))})
	})
	return n, nil
}

func (localSource) ParseChapter(doc *goquery.Document, ref scraper.ChapterRef) (*scraper.Chapter, error) {
	html, err := scraper.CleanHTML(doc.Find("#c"))
	return &scraper.Chapter{Index: ref.Index, Title: ref.Title, URL: ref.URL, ContentHTML: html}, err
}

func init() { scraper.Register(localSource{}) }

func site(t *testing.T) string {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/novel" {
			fmt.Fprint(w, `<h1>CLI Novel</h1><a href="/c/1">One</a><a href="/c/2">Two</a>`)
			return
		}
		fmt.Fprintf(w, `<div id="c"><p>Body %s</p></div>`, r.URL.Path)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func runCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(context.Background(), args, &out, scraper.NewClient(scraper.WithPerHostLimit(2, 0)))
	return out.String(), err
}

func TestSources(t *testing.T) {
	out, err := runCLI(t, "sources")
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"NovelPhoenix"`) || !strings.Contains(out, `"Local CLI Test"`) {
		t.Errorf("sources output missing entries:\n%s", out)
	}
}

func TestInfoAndChapter(t *testing.T) {
	base := site(t)

	out, err := runCLI(t, "info", base+"/novel")
	if err != nil {
		t.Fatal(err)
	}
	var novel scraper.Novel
	if err := json.Unmarshal([]byte(out), &novel); err != nil {
		t.Fatal(err)
	}
	if novel.Title != "CLI Novel" || len(novel.Chapters) != 2 {
		t.Errorf("novel = %+v", novel)
	}

	out, err = runCLI(t, "chapter", "-i", "2", base+"/novel")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Body /c/2") {
		t.Errorf("chapter output = %s", out)
	}

	if _, err := runCLI(t, "chapter", "-i", "9", base+"/novel"); err == nil || !strings.Contains(err.Error(), "chapter 9 not found") {
		t.Errorf("missing chapter err = %v", err)
	}
}

func TestErrors(t *testing.T) {
	cases := [][]string{
		{},
		{"bogus"},
		{"info"},
		{"info", "https://unsupported.test/x"},
		{"chapter", "-i", "notanumber", "https://novelphoenix.net/example.html"},
	}
	for _, args := range cases {
		if _, err := runCLI(t, args...); err == nil {
			t.Errorf("run(%q) succeeded, want error", args)
		}
	}
}
