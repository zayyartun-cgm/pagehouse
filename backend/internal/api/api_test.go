package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"pagehouse/backend/internal/config"
	_ "pagehouse/scraper/sources/all"
)

// These tests exercise routing and validation only; none of them reach the
// database or Redis (store and queue are nil).
func newTestHandler() http.Handler {
	return New(config.Config{CORSOrigins: []string{"http://localhost:5173"}}, nil, nil)
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestOpenAPISpecListsRoutes(t *testing.T) {
	rec := do(t, newTestHandler(), http.MethodGet, "/api/openapi.json", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var spec struct {
		Paths map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &spec); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/api/v1/sources", "/api/v1/novels", "/api/v1/novels/{id}", "/api/v1/jobs", "/api/v1/jobs/{id}"} {
		if _, ok := spec.Paths[p]; !ok {
			t.Errorf("spec missing %s", p)
		}
	}
}

func TestSources(t *testing.T) {
	rec := do(t, newTestHandler(), http.MethodGet, "/api/v1/sources", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"NovelPhoenix"`) {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
}

func TestCrawlValidation(t *testing.T) {
	h := newTestHandler()
	cases := []struct{ name, body, detail string }{
		{"unsupported site", `{"url":"https://example.com/novel/1"}`, "No source supports this URL"},
		{"max_chapters below 1", `{"url":"https://novelphoenix.net/example.html","max_chapters":0}`, "validation failed"},
		{"missing url", `{}`, "validation failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, h, http.MethodPost, "/api/v1/jobs", tc.body)
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
			}
			var problem struct{ Detail string }
			_ = json.Unmarshal(rec.Body.Bytes(), &problem)
			if !strings.Contains(strings.ToLower(problem.Detail), strings.ToLower(tc.detail)) {
				t.Errorf("detail = %q, want it to contain %q", problem.Detail, tc.detail)
			}
		})
	}
}

func TestCORSPreflight(t *testing.T) {
	req := httptest.NewRequest(http.MethodOptions, "/api/v1/jobs", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	rec := httptest.NewRecorder()
	newTestHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
		t.Fatalf("status = %d, headers = %v", rec.Code, rec.Header())
	}
}

func TestSafeFilename(t *testing.T) {
	if got := safeFilename(`My "Novel": Part/1`); got != "My Novel Part1" {
		t.Errorf("got %q", got)
	}
	if got := safeFilename(`???`); got != "novel" {
		t.Errorf("got %q", got)
	}
}
