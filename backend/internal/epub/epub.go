// Package epub writes EPUB 3 files (with an EPUB 2 NCX for older readers).
package epub

import (
	"archive/zip"
	"fmt"
	stdhtml "html"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

type Book struct {
	Identifier string // stable, unique id, e.g. "urn:pagehouse:novel:42"
	Title      string
	Author     string
	Language   string
	Synopsis   string // plain text, paragraphs separated by blank lines
	SourceURL  string
	Cover      []byte // optional image bytes
	Chapters   []Chapter
}

type Chapter struct {
	Index int
	Title string
	HTML  string // sanitized HTML fragment; normalized to XHTML when written
}

const css = `body { font-family: serif; line-height: 1.6; margin: 0 5%; }
h1, h2 { text-align: center; }
p { text-indent: 1.5em; margin: 0 0 0.6em; }
.meta { text-align: center; font-style: italic; }
.cover { text-align: center; margin: 0; padding: 0; }
.cover img { max-width: 100%; max-height: 100%; }
`

// Write builds the book at path atomically (temp file + rename), so a
// half-written file is never served.
func Write(path string, b Book) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if err := build(f, b); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

type navItem struct{ id, href, title string }

func build(w io.Writer, b Book) error {
	if b.Language == "" {
		b.Language = "en"
	}
	zw := zip.NewWriter(w)
	now := time.Now()

	// The mimetype entry must come first and be stored uncompressed.
	mt, err := zw.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store, Modified: now})
	if err != nil {
		return err
	}
	if _, err := io.WriteString(mt, "application/epub+zip"); err != nil {
		return err
	}

	add := func(name string, content []byte) error {
		fw, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: now})
		if err != nil {
			return err
		}
		_, err = fw.Write(content)
		return err
	}
	addText := func(name, content string) error { return add(name, []byte(content)) }

	if err := addText("META-INF/container.xml", `<?xml version="1.0" encoding="UTF-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`); err != nil {
		return err
	}
	if err := addText("OEBPS/style.css", css); err != nil {
		return err
	}

	var manifest, spine strings.Builder
	var toc []navItem
	item := func(id, href, mediaType, props string) {
		if props != "" {
			props = fmt.Sprintf(` properties="%s"`, props)
		}
		fmt.Fprintf(&manifest, "    <item id=\"%s\" href=\"%s\" media-type=\"%s\"%s/>\n", id, href, mediaType, props)
	}
	page := func(id, href, title, body string, inTOC bool) error {
		item(id, href, "application/xhtml+xml", "")
		fmt.Fprintf(&spine, "    <itemref idref=\"%s\"/>\n", id)
		if inTOC {
			toc = append(toc, navItem{id, href, title})
		}
		return addText("OEBPS/"+href, xhtmlPage(title, b.Language, body))
	}

	// Cover
	coverMeta := ""
	if ext, mediaType, ok := imageType(b.Cover); ok {
		href := "cover" + ext
		item("cover-image", href, mediaType, "cover-image")
		coverMeta = "\n    <meta name=\"cover\" content=\"cover-image\"/>"
		if err := add("OEBPS/"+href, b.Cover); err != nil {
			return err
		}
		body := fmt.Sprintf(`<div class="cover"><img src="%s" alt="Cover"/></div>`, href)
		if err := page("cover", "cover.xhtml", "Cover", body, false); err != nil {
			return err
		}
	}

	// Information page
	var intro strings.Builder
	fmt.Fprintf(&intro, "<h1>%s</h1>\n<p class=\"meta\">%s</p>\n", esc(b.Title), esc(orDefault(b.Author, "Unknown author")))
	for _, para := range strings.Split(b.Synopsis, "\n\n") {
		if para = strings.TrimSpace(para); para != "" {
			fmt.Fprintf(&intro, "<p>%s</p>\n", esc(para))
		}
	}
	if b.SourceURL != "" {
		fmt.Fprintf(&intro, "<p class=\"meta\">Source: %s</p>\n", esc(b.SourceURL))
	}
	if err := page("intro", "intro.xhtml", "Information", intro.String(), true); err != nil {
		return err
	}

	// Chapters
	for _, ch := range b.Chapters {
		body, err := toXHTML(ch.HTML)
		if err != nil {
			return fmt.Errorf("chapter %d: %w", ch.Index, err)
		}
		id := fmt.Sprintf("ch%05d", ch.Index)
		href := fmt.Sprintf("chapter_%05d.xhtml", ch.Index)
		if err := page(id, href, ch.Title, "<h2>"+esc(ch.Title)+"</h2>\n"+body, true); err != nil {
			return err
		}
	}

	// Navigation (EPUB 3) and NCX (EPUB 2)
	item("nav", "nav.xhtml", "application/xhtml+xml", "nav")
	item("ncx", "toc.ncx", "application/x-dtbncx+xml", "")
	item("style", "style.css", "text/css", "")
	if err := addText("OEBPS/nav.xhtml", navDoc(b, toc)); err != nil {
		return err
	}
	if err := addText("OEBPS/toc.ncx", ncxDoc(b, toc)); err != nil {
		return err
	}

	opf := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="bookid" xml:lang="%s">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="bookid">%s</dc:identifier>
    <dc:title>%s</dc:title>
    <dc:language>%s</dc:language>
    <dc:creator>%s</dc:creator>
    <dc:source>%s</dc:source>
    <meta property="dcterms:modified">%s</meta>%s
  </metadata>
  <manifest>
%s  </manifest>
  <spine toc="ncx">
%s  </spine>
</package>
`, esc(b.Language), esc(b.Identifier), esc(b.Title), esc(b.Language), esc(orDefault(b.Author, "Unknown")),
		esc(b.SourceURL), now.UTC().Format("2006-01-02T15:04:05Z"), coverMeta,
		manifest.String(), spine.String())
	if err := addText("OEBPS/content.opf", opf); err != nil {
		return err
	}
	return zw.Close()
}

func xhtmlPage(title, lang, body string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" lang="%[2]s" xml:lang="%[2]s">
<head>
  <meta charset="UTF-8"/>
  <title>%[1]s</title>
  <link rel="stylesheet" type="text/css" href="style.css"/>
</head>
<body>
%[3]s
</body>
</html>
`, esc(title), esc(lang), body)
}

func navDoc(b Book, toc []navItem) string {
	var list strings.Builder
	for _, it := range toc {
		fmt.Fprintf(&list, "    <li><a href=\"%s\">%s</a></li>\n", it.href, esc(it.title))
	}
	body := fmt.Sprintf("<nav epub:type=\"toc\" id=\"toc\">\n  <h1>Contents</h1>\n  <ol>\n%s  </ol>\n</nav>", list.String())
	return xhtmlPage(b.Title, b.Language, body)
}

func ncxDoc(b Book, toc []navItem) string {
	var points strings.Builder
	for i, it := range toc {
		fmt.Fprintf(&points, `    <navPoint id="np-%s" playOrder="%d"><navLabel><text>%s</text></navLabel><content src="%s"/></navPoint>
`, it.id, i+1, esc(it.title), it.href)
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1">
  <head><meta name="dtb:uid" content="%s"/></head>
  <docTitle><text>%s</text></docTitle>
  <navMap>
%s  </navMap>
</ncx>
`, esc(b.Identifier), esc(b.Title), points.String())
}

// toXHTML re-serializes an HTML fragment so it is well-formed XML
// (closed void elements, quoted attributes, escaped text).
func toXHTML(fragment string) (string, error) {
	ctx := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(fragment), ctx)
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	for _, n := range nodes {
		if err := html.Render(&sb, n); err != nil {
			return "", err
		}
	}
	return sb.String(), nil
}

func imageType(data []byte) (ext, mediaType string, ok bool) {
	if len(data) == 0 {
		return "", "", false
	}
	switch mediaType = http.DetectContentType(data); mediaType {
	case "image/jpeg":
		return ".jpg", mediaType, true
	case "image/png":
		return ".png", mediaType, true
	case "image/gif":
		return ".gif", mediaType, true
	case "image/webp":
		return ".webp", mediaType, true
	}
	return "", "", false
}

func esc(s string) string { return stdhtml.EscapeString(s) }

func orDefault(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}
