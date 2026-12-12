package scraper

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func selection(t *testing.T, html, selector string) *goquery.Selection {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	return doc.Find(selector).First()
}

func TestCleanHTML(t *testing.T) {
	cases := []struct {
		name     string
		in       string
		contains []string
		excludes []string
	}{
		{
			name:     "keeps formatting",
			in:       `<p>A <strong>bold</strong> <i>move</i></p><blockquote>quote</blockquote><hr>`,
			contains: []string{"<strong>bold</strong>", "<i>move</i>", "<blockquote>quote</blockquote>", "<hr"},
		},
		{
			name:     "drops scripts, styles, iframes, forms",
			in:       `<p>ok</p><script>evil()</script><style>p{}</style><iframe src="https://x.test"></iframe><form><input></form><noscript>n</noscript>`,
			contains: []string{"<p>ok</p>"},
			excludes: []string{"evil", "p{}", "iframe", "form", "input", "noscript"},
		},
		{
			name:     "drops hidden elements",
			in:       `<p>seen</p><p style="display: none">hidden1</p><span style="VISIBILITY:hidden">hidden2</span>`,
			contains: []string{"seen"},
			excludes: []string{"hidden1", "hidden2"},
		},
		{
			name:     "strips attributes and event handlers",
			in:       `<p class="x" id="y" onclick="z()" data-k="v">text</p>`,
			contains: []string{"<p>text</p>"},
			excludes: []string{"class", "onclick", "data-k", "id="},
		},
		{
			name:     "keeps safe links and images, drops unsafe URLs",
			in:       `<p><a href="https://ok.test/">ok</a> <a href="javascript:bad()">bad</a> <a href="/rel">rel</a></p><p><img src="https://img.test/a.png" alt="pic" onerror="x()"></p><p><img src="data:image/png;base64,AAA"></p>`,
			contains: []string{`<a href="https://ok.test/">ok</a>`, `<a href="/rel">rel</a>`, `src="https://img.test/a.png"`, `alt="pic"`},
			excludes: []string{"javascript", "onerror", "data:image"},
		},
		{
			name:     "removes empty paragraphs but keeps image-only ones",
			in:       `<p>   </p><p><img src="https://img.test/b.png"></p><p>&nbsp;</p><p>end</p>`,
			contains: []string{`<p><img src="https://img.test/b.png"/></p>`, "<p>end</p>"},
			excludes: []string{"<p></p>", "<p> </p>"},
		},
		{
			name:     "removes comments",
			in:       `<p>a</p><!-- tracking -->`,
			excludes: []string{"tracking", "<!--"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := CleanHTML(selection(t, `<div id="c">`+tc.in+`</div>`, "#c"))
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.contains {
				if !strings.Contains(out, want) {
					t.Errorf("missing %q in %q", want, out)
				}
			}
			for _, bad := range tc.excludes {
				if strings.Contains(out, bad) {
					t.Errorf("unexpected %q in %q", bad, out)
				}
			}
		})
	}
}

func TestTextParagraphs(t *testing.T) {
	got := TextParagraphs(selection(t, `<div id="d"><p> One   two </p><p></p><p>Three</p></div>`, "#d"))
	if got != "One two\n\nThree" {
		t.Errorf("with paragraphs = %q", got)
	}
	got = TextParagraphs(selection(t, `<div id="d">  plain text  </div>`, "#d"))
	if got != "plain text" {
		t.Errorf("without paragraphs = %q", got)
	}
	if got := TextParagraphs(selection(t, `<div></div>`, "#missing")); got != "" {
		t.Errorf("missing selection = %q", got)
	}
}

func TestText(t *testing.T) {
	sel := selection(t, `<ul><li> first </li><li>second</li></ul>`, "li")
	if got := Text(sel); got != "first" {
		t.Errorf("Text = %q", got)
	}
}
