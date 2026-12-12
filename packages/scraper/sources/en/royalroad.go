// Package en contains English-language sources.
package en

import (
	"context"
	"net/url"

	"github.com/PuerkitoBio/goquery"

	"pagehouse/scraper"
)

func init() { scraper.Register(RoyalRoad{}) }

// RoyalRoad scrapes https://www.royalroad.com. Use it as the template for new sources.
type RoyalRoad struct{}

func (RoyalRoad) Info() scraper.SourceInfo {
	return scraper.SourceInfo{
		Name:     "Royal Road",
		BaseURLs: []string{"https://www.royalroad.com/"},
		Language: "en",
	}
}

func (RoyalRoad) ParseNovel(doc *goquery.Document, pageURL string) (*scraper.Novel, error) {
	title := scraper.Text(doc.Find("div.fic-title h1"))
	if title == "" {
		title = scraper.Text(doc.Find("h1"))
	}
	if title == "" {
		return nil, scraper.Parsef("no title found on %s", pageURL)
	}

	novel := &scraper.Novel{
		URL:      pageURL,
		Title:    title,
		Author:   scraper.Text(doc.Find("div.fic-title h4 a")),
		CoverURL: scraper.Resolve(pageURL, doc.Find("div.cover-art-container img, img.thumbnail").First().AttrOr("src", "")),
		Synopsis: scraper.TextParagraphs(doc.Find("div.description").First()),
		Chapters: []scraper.ChapterRef{},
	}
	doc.Find("#chapters tbody tr td:first-child a[href]").Each(func(i int, a *goquery.Selection) {
		novel.Chapters = append(novel.Chapters, scraper.ChapterRef{
			Index: i + 1,
			Title: scraper.Text(a),
			URL:   scraper.Resolve(pageURL, a.AttrOr("href", "")),
		})
	})
	return novel, nil
}

func (RoyalRoad) ParseChapter(doc *goquery.Document, ref scraper.ChapterRef) (*scraper.Chapter, error) {
	body := doc.Find("div.chapter-content").First()
	if body.Length() == 0 {
		return nil, scraper.Parsef("no chapter content found on %s", ref.URL)
	}
	html, err := scraper.CleanHTML(body)
	if err != nil {
		return nil, err
	}
	return &scraper.Chapter{Index: ref.Index, Title: ref.Title, URL: ref.URL, ContentHTML: html}, nil
}

func (RoyalRoad) Search(ctx context.Context, c *scraper.Client, query string) ([]scraper.SearchResult, error) {
	searchURL := "https://www.royalroad.com/fictions/search?title=" + url.QueryEscape(query)
	doc, err := c.GetDocument(ctx, searchURL)
	if err != nil {
		return nil, err
	}
	return parseSearch(doc, searchURL), nil
}

func parseSearch(doc *goquery.Document, searchURL string) []scraper.SearchResult {
	results := []scraper.SearchResult{}
	doc.Find("div.fiction-list-item h2.fiction-title a[href]").Each(func(_ int, a *goquery.Selection) {
		results = append(results, scraper.SearchResult{
			Title:  scraper.Text(a),
			URL:    scraper.Resolve(searchURL, a.AttrOr("href", "")),
			Source: "Royal Road",
		})
	})
	return results
}
