package epub

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out", "1.epub")
	book := Book{
		Identifier: "urn:pagehouse:novel:1",
		Title:      "Example & Fiction",
		Author:     "Jane Writer",
		Language:   "en",
		Synopsis:   "Line one.\n\nLine two.",
		SourceURL:  "https://novelphoenix.net/example-fiction.html",
		Chapters: []Chapter{
			{Index: 1, Title: "Prologue", HTML: "<p>The sky was red.</p>"},
			// Not valid XML as-is: unclosed <br>, &nbsp;, bare <img>.
			{Index: 2, Title: "Chapter 1", HTML: `<p>He stood<br>up&nbsp;&amp; left.</p><img src="https://x.test/a.png">`},
		},
	}
	if err := Write(path, book); err != nil {
		t.Fatal(err)
	}

	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()

	if first := zr.File[0]; first.Name != "mimetype" || first.Method != zip.Store {
		t.Fatalf("first entry = %s (method %d), want stored mimetype", first.Name, first.Method)
	}

	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
		if !strings.HasSuffix(f.Name, ".xhtml") && !strings.HasSuffix(f.Name, ".opf") &&
			!strings.HasSuffix(f.Name, ".ncx") && !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		content := read(t, f)
		if err := wellFormed(content); err != nil {
			t.Errorf("%s is not well-formed XML: %v\n%s", f.Name, err, content)
		}
		if f.Name == "OEBPS/chapter_00002.xhtml" && !strings.Contains(content, "He stood<br/>up") {
			t.Errorf("chapter 2 content not normalized:\n%s", content)
		}
	}
	for _, want := range []string{"META-INF/container.xml", "OEBPS/content.opf", "OEBPS/nav.xhtml", "OEBPS/toc.ncx", "OEBPS/chapter_00001.xhtml"} {
		if !contains(names, want) {
			t.Errorf("missing %s in %v", want, names)
		}
	}
}

func read(t *testing.T, f *zip.File) string {
	t.Helper()
	rc, err := f.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func wellFormed(s string) error {
	d := xml.NewDecoder(strings.NewReader(s))
	for {
		_, err := d.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
