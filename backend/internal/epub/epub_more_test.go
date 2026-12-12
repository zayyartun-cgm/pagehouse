package epub

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func openBook(t *testing.T, b Book) map[string]string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "book.epub")
	if err := Write(path, b); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	files := map[string]string{}
	for _, f := range zr.File {
		files[f.Name] = read(t, f)
	}
	return files
}

func TestCoverIsIncludedWhenItIsAnImage(t *testing.T) {
	files := openBook(t, Book{Identifier: "id", Title: "T", Cover: pngBytes(t)})
	if _, ok := files["OEBPS/cover.png"]; !ok {
		t.Fatal("cover.png missing")
	}
	if _, ok := files["OEBPS/cover.xhtml"]; !ok {
		t.Error("cover page missing")
	}
	opf := files["OEBPS/content.opf"]
	if !strings.Contains(opf, `properties="cover-image"`) || !strings.Contains(opf, `<itemref idref="cover"/>`) {
		t.Errorf("opf lacks cover entries:\n%s", opf)
	}
}

func TestNonImageCoverIsIgnored(t *testing.T) {
	files := openBook(t, Book{Identifier: "id", Title: "T", Cover: []byte("<html>not an image</html>")})
	for name := range files {
		if strings.Contains(name, "cover") {
			t.Errorf("unexpected %s for a non-image cover", name)
		}
	}
}

func TestDefaultsAndEscaping(t *testing.T) {
	files := openBook(t, Book{Identifier: "id", Title: `<Tom & "Jerry">`, Chapters: []Chapter{{Index: 1, Title: "A < B", HTML: "<p>x</p>"}}})
	opf := files["OEBPS/content.opf"]
	if !strings.Contains(opf, "<dc:language>en</dc:language>") || !strings.Contains(opf, "<dc:creator>Unknown</dc:creator>") {
		t.Errorf("defaults missing:\n%s", opf)
	}
	if !strings.Contains(opf, "&lt;Tom &amp; &#34;Jerry&#34;&gt;") {
		t.Errorf("title not escaped:\n%s", opf)
	}
	if !strings.Contains(files["OEBPS/intro.xhtml"], "Unknown author") {
		t.Error("intro should say Unknown author")
	}
	if !strings.Contains(files["OEBPS/nav.xhtml"], "A &lt; B") {
		t.Error("nav title not escaped")
	}
}

func TestToXHTML(t *testing.T) {
	cases := map[string]string{
		"<p>a<br>b</p>":           "<p>a<br/>b</p>",
		`<img src="x.png" alt=a>`: `<img src="x.png" alt="a"/>`,
		"<p>1 &lt; 2 &amp; 3</p>": "<p>1 &lt; 2 &amp; 3</p>",
		"<p>unclosed":             "<p>unclosed</p>",
		"plain text":              "plain text",
	}
	for in, want := range cases {
		got, err := toXHTML(in)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("toXHTML(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWriteFailsCleanlyOnBadPath(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	// Parent "directory" is a regular file, so MkdirAll fails.
	if err := Write(filepath.Join(blocker, "x", "book.epub"), Book{Title: "T"}); err == nil {
		t.Error("want error when the directory cannot be created")
	}
}
