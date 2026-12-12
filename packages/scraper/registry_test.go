package scraper

import (
	"errors"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

type fakeSource struct {
	name string
	base string
}

func (f fakeSource) Info() SourceInfo {
	return SourceInfo{Name: f.name, BaseURLs: []string{f.base}, Language: "xx"}
}
func (fakeSource) ParseNovel(*goquery.Document, string) (*Novel, error) { return &Novel{}, nil }
func (fakeSource) ParseChapter(*goquery.Document, ChapterRef) (*Chapter, error) {
	return &Chapter{}, nil
}

func TestNormalizeHost(t *testing.T) {
	cases := map[string]string{
		"https://www.Example.com/path":   "example.com",
		"http://example.com:8080/x":      "example.com",
		"HTTPS://WWW.EXAMPLE.COM":        "example.com",
		"  https://sub.example.com/a  ":  "sub.example.com",
		"not a url":                      "",
		"https://www2.example.com/novel": "www2.example.com",
	}
	for in, want := range cases {
		if got := NormalizeHost(in); got != want {
			t.Errorf("NormalizeHost(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolve(t *testing.T) {
	base := "https://example.com/novel/1/index.html"
	cases := map[string]string{
		"":                        "",
		"   ":                     "",
		"chapter-2":               "https://example.com/novel/1/chapter-2",
		"/covers/a.jpg":           "https://example.com/covers/a.jpg",
		"//cdn.example.com/a.png": "https://cdn.example.com/a.png",
		"https://other.test/x":    "https://other.test/x",
	}
	for href, want := range cases {
		if got := Resolve(base, href); got != want {
			t.Errorf("Resolve(%q) = %q, want %q", href, got, want)
		}
	}
}

func TestRegisterFindGet(t *testing.T) {
	Register(fakeSource{name: "zeta registry test", base: "https://zeta.test/"})
	Register(fakeSource{name: "Alpha registry test", base: "https://www.alpha.test/"})

	all := All()
	idx := map[string]int{}
	for i, s := range all {
		idx[s.Info().Name] = i
	}
	if idx["Alpha registry test"] > idx["zeta registry test"] {
		t.Error("All() is not sorted case-insensitively by name")
	}

	if s := Find("https://alpha.test/novel/1"); s == nil || s.Info().Name != "Alpha registry test" {
		t.Errorf("Find(alpha) = %v", s)
	}
	if s := Find("https://www.zeta.test/novel/1"); s == nil || s.Info().Name != "zeta registry test" {
		t.Errorf("Find(www.zeta) = %v", s)
	}
	if s := Find("::"); s != nil {
		t.Errorf("Find(invalid) = %v, want nil", s)
	}
	if _, err := Get("https://unknown.test/"); !errors.Is(err, ErrSourceNotFound) {
		t.Errorf("Get(unknown) err = %v, want ErrSourceNotFound", err)
	}

	// All returns a copy: mutating it must not affect the registry.
	all[0] = nil
	if All()[0] == nil {
		t.Error("All() exposed the internal slice")
	}
}

func TestParsef(t *testing.T) {
	err := Parsef("missing %s", "title")
	if !errors.Is(err, ErrParse) || err.Error() != "parse error: missing title" {
		t.Errorf("Parsef = %v", err)
	}
}
