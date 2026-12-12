package en

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"

	"pagehouse/scraper"
)

const novelURL = "https://www.royalroad.com/fiction/1/example"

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

func TestParseNovel(t *testing.T) {
	novel, err := RoyalRoad{}.ParseNovel(load(t, "royalroad_novel.html"), novelURL)
	if err != nil {
		t.Fatal(err)
	}
	check := func(field, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s = %q, want %q", field, got, want)
		}
	}
	check("title", novel.Title, "Example Fiction")
	check("author", novel.Author, "Jane Writer")
	check("cover", novel.CoverURL, "https://www.royalroad.com/covers/example.jpg")
	check("synopsis", novel.Synopsis, "A hero wakes up in another world.\n\nThings get complicated.")
	if len(novel.Chapters) != 2 {
		t.Fatalf("got %d chapters, want 2", len(novel.Chapters))
	}
	check("chapter 2 title", novel.Chapters[1].Title, "Chapter 1 - Awakening")
	check("chapter 2 url", novel.Chapters[1].URL, "https://www.royalroad.com/fiction/1/example/chapter/102/chapter-1")
	if novel.Chapters[0].Index != 1 || novel.Chapters[1].Index != 2 {
		t.Errorf("indexes = %d,%d, want 1,2", novel.Chapters[0].Index, novel.Chapters[1].Index)
	}
}

func TestParseChapterIsSanitized(t *testing.T) {
	ref := scraper.ChapterRef{Index: 1, Title: "Prologue", URL: novelURL + "/chapter/101/prologue"}
	ch, err := RoyalRoad{}.ParseChapter(load(t, "royalroad_chapter.html"), ref)
	if err != nil {
		t.Fatal(err)
	}
	html := ch.ContentHTML

	for _, want := range []string{"<em>red</em>", "He stood up.", `<a href="https://example.com">good link</a>`} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in:\n%s", want, html)
		}
	}
	for _, bad := range []string{"script", "stolen", "adsbygoogle", "javascript:", "onclick", `class="`, "<p></p>", "ad slot"} {
		if strings.Contains(html, bad) {
			t.Errorf("unexpected %q in:\n%s", bad, html)
		}
	}
}

func TestParseNovelErrorsWithoutTitle(t *testing.T) {
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader("<p>nothing</p>"))
	if _, err := (RoyalRoad{}).ParseNovel(doc, novelURL); !errors.Is(err, scraper.ErrParse) {
		t.Errorf("err = %v, want ErrParse", err)
	}
}

func TestParseChapterErrorsWithoutContent(t *testing.T) {
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader("<p>nothing</p>"))
	if _, err := (RoyalRoad{}).ParseChapter(doc, scraper.ChapterRef{Index: 1, URL: novelURL}); !errors.Is(err, scraper.ErrParse) {
		t.Errorf("err = %v, want ErrParse", err)
	}
}

func TestParseSearch(t *testing.T) {
	searchURL := "https://www.royalroad.com/fictions/search?title=x"
	results := parseSearch(load(t, "royalroad_search.html"), searchURL)
	if len(results) != 2 {
		t.Fatalf("got %d results, want 2: %+v", len(results), results)
	}
	if results[0].Title != "First Result" || results[0].URL != "https://www.royalroad.com/fiction/11/first-result" || results[0].Source != "Royal Road" {
		t.Errorf("result 0 = %+v", results[0])
	}
	if results[1].Title != "Second Result" {
		t.Errorf("result 1 title = %q", results[1].Title)
	}
}

func TestRegistry(t *testing.T) {
	for _, u := range []string{
		"https://www.royalroad.com/fiction/1/example",
		"https://royalroad.com/fiction/1/example",
		"HTTPS://WWW.ROYALROAD.COM/fiction/1",
	} {
		if _, ok := scraper.Find(u).(RoyalRoad); !ok {
			t.Errorf("Find(%q) did not return RoyalRoad", u)
		}
	}
	if s := scraper.Find("https://example.com/novel"); s != nil {
		t.Errorf("Find(unknown) = %v, want nil", s)
	}
	if !scraper.SupportsSearch(RoyalRoad{}) {
		t.Error("RoyalRoad should support search")
	}
}
