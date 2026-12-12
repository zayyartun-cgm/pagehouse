// Package en contains English-language sources.
package en

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/PuerkitoBio/goquery"

	"pagehouse/scraper"
)

func init() { scraper.Register(NovelPhoenix{}) }

const novelPhoenixBase = "https://novelphoenix.net/"

// NovelPhoenix scrapes https://novelphoenix.net. Use it as the template for new sources.
//
// Novel pages are /<slug>.html and chapters /<slug>/chapter-<n>-<title>.html.
// The novel page lists the first 40 chapters; the rest come from the site's
// /ajax-chapter-list JSON endpoint, 40 per page.
type NovelPhoenix struct{}

func (NovelPhoenix) Info() scraper.SourceInfo {
	return scraper.SourceInfo{
		Name:     "NovelPhoenix",
		BaseURLs: []string{novelPhoenixBase},
		Language: "en",
	}
}

// NovelURL turns any novel, chapter or chapter-list-page URL into the canonical novel URL.
func (NovelPhoenix) NovelURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("invalid NovelPhoenix URL %q", raw)
	}
	slug, _, _ := strings.Cut(strings.Trim(u.Path, "/"), "/")
	slug = strings.TrimSuffix(slug, ".html")
	if slug == "" {
		return "", fmt.Errorf("%q is not a NovelPhoenix novel URL", raw)
	}
	// Keep scheme and host (the registry only routes novelphoenix.net here), so tests can use a local server.
	return u.Scheme + "://" + u.Host + "/" + slug + ".html", nil
}

// FetchNovel loads the novel page, then every remaining page of the chapter list.
func (s NovelPhoenix) FetchNovel(ctx context.Context, c *scraper.Client, rawURL string) (*scraper.Novel, error) {
	novelURL, err := s.NovelURL(rawURL)
	if err != nil {
		return nil, err
	}
	doc, err := c.GetDocument(ctx, novelURL)
	if err != nil {
		return nil, err
	}
	novel, err := s.ParseNovel(doc, novelURL)
	if err != nil {
		return nil, err
	}

	list := doc.Find("#list-chapter").First()
	totalPages := attrInt(list, "data-total-page")
	if totalPages > 1 {
		novelID := attrInt(list, "data-novel-id")
		if novelID == 0 {
			return nil, scraper.Parsef("chapter list has %d pages but no novel id on %s", totalPages, novelURL)
		}
		pageSize := max(attrInt(list, "data-page-size"), 1)
		listURL := scraper.Resolve(novelURL, list.AttrOr("data-list-url", "/ajax-chapter-list"))

		pages := make([][]scraper.ChapterRef, totalPages+1)
		errs := make([]error, totalPages+1)
		var wg sync.WaitGroup
		for page := 2; page <= totalPages; page++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				pages[page], errs[page] = s.fetchChapterPage(ctx, c, listURL, novelURL, novelID, page, pageSize)
			}()
		}
		wg.Wait()
		for page := 2; page <= totalPages; page++ {
			if errs[page] != nil {
				return nil, fmt.Errorf("chapter list page %d: %w", page, errs[page])
			}
			novel.Chapters = append(novel.Chapters, pages[page]...)
		}
	}

	// Number chapters in reading order and drop duplicates across pages.
	seen := map[string]bool{}
	chapters := novel.Chapters[:0]
	for _, ch := range novel.Chapters {
		if seen[ch.URL] {
			continue
		}
		seen[ch.URL] = true
		ch.Index = len(chapters) + 1
		chapters = append(chapters, ch)
	}
	novel.Chapters = chapters
	novel.Source = s.Info().Name
	novel.Language = s.Info().Language
	return novel, nil
}

type chapterListResponse struct {
	Code int    `json:"code"`
	HTML string `json:"html"`
}

func (NovelPhoenix) fetchChapterPage(ctx context.Context, c *scraper.Client, listURL, novelURL string, novelID, page, pageSize int) ([]scraper.ChapterRef, error) {
	q := url.Values{
		"novelId":  {strconv.Itoa(novelID)},
		"page":     {strconv.Itoa(page)},
		"pageSize": {strconv.Itoa(pageSize)},
	}
	body, _, err := c.Get(ctx, listURL+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	return parseChapterListJSON(body, novelURL)
}

func parseChapterListJSON(body []byte, novelURL string) ([]scraper.ChapterRef, error) {
	var resp chapterListResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, scraper.Parsef("chapter list is not JSON: %v", err)
	}
	if resp.Code != 200 {
		return nil, scraper.Parsef("chapter list returned code %d", resp.Code)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(resp.HTML))
	if err != nil {
		return nil, err
	}
	return chapterLinks(doc.Selection, novelURL), nil
}

func (NovelPhoenix) ParseNovel(doc *goquery.Document, pageURL string) (*scraper.Novel, error) {
	title := scraper.Text(doc.Find(".m-desc h1.tit"))
	if title == "" {
		title = scraper.Text(doc.Find("h1"))
	}
	if title == "" {
		return nil, scraper.Parsef("no title found on %s", pageURL)
	}

	var authors []string
	doc.Find(".m-info .txt .item").Each(func(_ int, item *goquery.Selection) {
		if item.Find(".glyphicon-user").Length() > 0 {
			item.Find("a").Each(func(_ int, a *goquery.Selection) {
				if name := scraper.Text(a); name != "" {
					authors = append(authors, name)
				}
			})
		}
	})

	return &scraper.Novel{
		URL:      pageURL,
		Title:    title,
		Author:   strings.Join(authors, ", "),
		CoverURL: scraper.Resolve(pageURL, doc.Find(".m-imgtxt .pic img").First().AttrOr("src", "")),
		Synopsis: scraper.TextParagraphs(doc.Find("#novel-summary-inner").First()),
		Chapters: chapterLinks(doc.Find("#list-chapter #idData"), pageURL),
	}, nil
}

// chapterLinks reads chapter links in page order; indexes are set by the caller.
func chapterLinks(sel *goquery.Selection, baseURL string) []scraper.ChapterRef {
	refs := []scraper.ChapterRef{}
	sel.Find("li a.con[href]").Each(func(_ int, a *goquery.Selection) {
		title := scraper.Text(a.Find(".chapter-text"))
		if title == "" {
			title = strings.TrimSpace(a.AttrOr("title", scraper.Text(a)))
		}
		refs = append(refs, scraper.ChapterRef{
			Index: len(refs) + 1,
			Title: title,
			URL:   scraper.Resolve(baseURL, a.AttrOr("href", "")),
		})
	})
	return refs
}

func (NovelPhoenix) ParseChapter(doc *goquery.Document, ref scraper.ChapterRef) (*scraper.Chapter, error) {
	body := doc.Find("#chapter-content").First()
	if body.Length() == 0 {
		return nil, scraper.Parsef("no chapter content found on %s", ref.URL)
	}
	// Translators often end chapters with "<<< Previous Chapter | Next Chapter >>>" lines.
	body.Find("p").Each(func(_ int, p *goquery.Selection) {
		if navLine.MatchString(scraper.Text(p)) {
			p.Remove()
		}
	})
	html, err := scraper.CleanHTML(body)
	if err != nil {
		return nil, err
	}
	title := ref.Title
	if title == "" {
		title = scraper.Text(doc.Find("h1.chapter .chapter-text"))
	}
	return &scraper.Chapter{Index: ref.Index, Title: title, URL: ref.URL, ContentHTML: html}, nil
}

func (NovelPhoenix) Search(ctx context.Context, c *scraper.Client, query string) ([]scraper.SearchResult, error) {
	searchURL := novelPhoenixBase + "search?keyword=" + url.QueryEscape(query)
	doc, err := c.GetDocument(ctx, searchURL)
	if err != nil {
		return nil, err
	}
	return parseNovelPhoenixSearch(doc, searchURL), nil
}

func parseNovelPhoenixSearch(doc *goquery.Document, searchURL string) []scraper.SearchResult {
	results := []scraper.SearchResult{}
	doc.Find("#list-page .li-row h3.tit a[href]").Each(func(_ int, a *goquery.Selection) {
		results = append(results, scraper.SearchResult{
			Title:  scraper.Text(a),
			URL:    scraper.Resolve(searchURL, a.AttrOr("href", "")),
			Source: "NovelPhoenix",
		})
	})
	return results
}

var navLine = regexp.MustCompile(`(?i)^[<>«»\s|]*((previous|prev|next)\s+chapter|table of contents|toc)([<>«»\s|]*((previous|prev|next)\s+chapter|table of contents|toc))*[<>«»\s|]*$`)

func attrInt(sel *goquery.Selection, name string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(sel.AttrOr(name, "")))
	return n
}
