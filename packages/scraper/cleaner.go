package scraper

import (
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/microcosm-cc/bluemonday"
)

const removeSelector = "script, style, iframe, noscript, ins, form, button, input, svg"

// chapterPolicy allows simple text formatting, http(s) links and images, and nothing else.
var chapterPolicy = func() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowElements(
		"p", "br", "hr", "div", "span", "em", "strong", "i", "b", "u", "s", "sub", "sup",
		"blockquote", "pre", "code", "h1", "h2", "h3", "h4", "h5", "h6",
		"ul", "ol", "li", "table", "thead", "tbody", "tr", "td", "th",
	)
	p.AllowAttrs("href").OnElements("a")
	p.AllowAttrs("src", "alt").OnElements("img")
	p.AllowURLSchemes("http", "https")
	p.AllowRelativeURLs(true)
	p.RequireParseableURLs(true)
	return p
}()

// CleanHTML turns a raw chapter element into safe, minimal HTML for the reader
// and EPUB: it drops scripts, ads, hidden elements, attributes and unsafe URLs.
// It mutates sel and returns its inner HTML.
func CleanHTML(sel *goquery.Selection) (string, error) {
	sel.Find(removeSelector).Remove()
	sel.Find("[style]").Each(func(_ int, s *goquery.Selection) {
		style := strings.ToLower(strings.ReplaceAll(s.AttrOr("style", ""), " ", ""))
		if strings.Contains(style, "display:none") || strings.Contains(style, "visibility:hidden") {
			s.Remove()
		}
	})
	// Drop empty paragraphs left behind by removed ads.
	sel.Find("p").Each(func(_ int, s *goquery.Selection) {
		if strings.TrimSpace(s.Text()) == "" && s.Find("img").Length() == 0 {
			s.Remove()
		}
	})
	raw, err := sel.Html()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(chapterPolicy.Sanitize(raw)), nil
}

// TextParagraphs extracts plain text with paragraphs separated by blank lines.
func TextParagraphs(sel *goquery.Selection) string {
	if sel.Length() == 0 {
		return ""
	}
	var parts []string
	sel.Find("p").Each(func(_ int, p *goquery.Selection) {
		if t := strings.Join(strings.Fields(p.Text()), " "); t != "" {
			parts = append(parts, t)
		}
	})
	if len(parts) > 0 {
		return strings.Join(parts, "\n\n")
	}
	return strings.TrimSpace(sel.Text())
}

// Text returns the trimmed text of the first match, or "".
func Text(sel *goquery.Selection) string {
	return strings.TrimSpace(sel.First().Text())
}
