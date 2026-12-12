// Package scraper is a standalone, pluggable light-novel scraping library.
//
// It knows nothing about the web API, the database or the job queue: give it a
// URL and it returns plain structs. Each website is one small type that
// implements Source and registers itself from an init function.
package scraper

import (
	"context"
	"errors"
	"fmt"

	"github.com/PuerkitoBio/goquery"
)

var (
	// ErrSourceNotFound means no registered source handles the URL.
	ErrSourceNotFound = errors.New("no source supports this URL")
	// ErrParse means a page did not have the structure the source expected
	// (the site layout probably changed).
	ErrParse = errors.New("parse error")
)

// ChapterRef points to a chapter, as listed on the novel's table of contents.
type ChapterRef struct {
	Index  int    `json:"index"` // 1-based position in reading order
	Title  string `json:"title"`
	URL    string `json:"url"`
	Volume int    `json:"volume,omitempty"`
}

// Novel is the metadata and chapter list of one novel.
type Novel struct {
	URL      string       `json:"url"`
	Source   string       `json:"source"`
	Title    string       `json:"title"`
	Author   string       `json:"author,omitempty"`
	CoverURL string       `json:"cover_url,omitempty"`
	Synopsis string       `json:"synopsis,omitempty"` // plain text, paragraphs separated by blank lines
	Language string       `json:"language"`
	Chapters []ChapterRef `json:"chapters"`
}

// Chapter is one downloaded chapter.
type Chapter struct {
	Index       int    `json:"index"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	ContentHTML string `json:"content_html"` // cleaned and sanitized
}

// SearchResult is one hit from a source's search page.
type SearchResult struct {
	Title  string `json:"title"`
	URL    string `json:"url"`
	Source string `json:"source"`
	Info   string `json:"info,omitempty"`
}

// SourceInfo describes a website.
type SourceInfo struct {
	Name     string
	BaseURLs []string
	Language string
}

// Source is one website. Parsing is kept pure (document in, struct out) so it
// can be unit-tested against saved HTML without touching the network.
type Source interface {
	Info() SourceInfo
	ParseNovel(doc *goquery.Document, url string) (*Novel, error)
	ParseChapter(doc *goquery.Document, ref ChapterRef) (*Chapter, error)
}

// NovelFetcher is implemented by sources whose table of contents spans several
// pages or comes from an API. It replaces the default fetch-then-ParseNovel.
type NovelFetcher interface {
	FetchNovel(ctx context.Context, c *Client, url string) (*Novel, error)
}

// Searcher is implemented by sources that support searching.
type Searcher interface {
	Search(ctx context.Context, c *Client, query string) ([]SearchResult, error)
}

// SupportsSearch reports whether s implements Searcher.
func SupportsSearch(s Source) bool {
	_, ok := s.(Searcher)
	return ok
}

// FetchNovel downloads and parses a novel's info page.
func FetchNovel(ctx context.Context, c *Client, s Source, url string) (*Novel, error) {
	var (
		novel *Novel
		err   error
	)
	if f, ok := s.(NovelFetcher); ok {
		novel, err = f.FetchNovel(ctx, c, url)
	} else {
		var doc *goquery.Document
		if doc, err = c.GetDocument(ctx, url); err != nil {
			return nil, err
		}
		novel, err = s.ParseNovel(doc, url)
	}
	if err != nil {
		return nil, err
	}
	info := s.Info()
	if novel.Source == "" {
		novel.Source = info.Name
	}
	if novel.Language == "" {
		novel.Language = info.Language
	}
	return novel, nil
}

// FetchChapter downloads and parses one chapter.
func FetchChapter(ctx context.Context, c *Client, s Source, ref ChapterRef) (*Chapter, error) {
	doc, err := c.GetDocument(ctx, ref.URL)
	if err != nil {
		return nil, err
	}
	return s.ParseChapter(doc, ref)
}

// Parsef returns an error wrapping ErrParse.
func Parsef(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrParse, fmt.Sprintf(format, args...))
}
