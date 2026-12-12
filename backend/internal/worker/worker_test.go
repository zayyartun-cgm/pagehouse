package worker

import (
	"context"
	"errors"
	"testing"

	"pagehouse/backend/internal/store"
)

func TestIntOption(t *testing.T) {
	opts := map[string]any{"float": float64(7), "int": 3, "str": "5", "nil": nil}
	cases := map[string]int{"float": 7, "int": 3, "str": 0, "nil": 0, "missing": 0}
	for key, want := range cases {
		if got := intOption(opts, key); got != want {
			t.Errorf("intOption(%q) = %d, want %d", key, got, want)
		}
	}
	if intOption(nil, "x") != 0 {
		t.Error("nil map should give 0")
	}
}

func TestDeref(t *testing.T) {
	s := "x"
	if deref(&s) != "x" || deref(nil) != "" {
		t.Error("deref")
	}
}

func TestRunRecoversPanics(t *testing.T) {
	_, err := run(context.Background(), func(context.Context, *store.Job) (string, error) {
		panic("boom")
	}, &store.Job{})
	if err == nil || err.Error() != "panic: boom" {
		t.Errorf("err = %v", err)
	}

	msg, err := run(context.Background(), func(context.Context, *store.Job) (string, error) {
		return "done", nil
	}, &store.Job{})
	if msg != "done" || err != nil {
		t.Errorf("run = %q, %v", msg, err)
	}

	want := errors.New("fail")
	if _, err := run(context.Background(), func(context.Context, *store.Job) (string, error) {
		return "", want
	}, &store.Job{}); !errors.Is(err, want) {
		t.Errorf("err = %v", err)
	}
}

func TestCrawlAndEpubRejectMissingInput(t *testing.T) {
	w := &Worker{}
	if _, err := w.crawl(context.Background(), &store.Job{}); err == nil {
		t.Error("crawl without URL should fail")
	}
	if _, err := w.bindEpub(context.Background(), &store.Job{}); err == nil {
		t.Error("epub without novel should fail")
	}
	url := "https://unsupported.test/novel"
	if _, err := w.crawl(context.Background(), &store.Job{URL: &url}); err == nil {
		t.Error("crawl of unsupported site should fail")
	}
}
