package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"pagehouse/backend/internal/config"
)

func serve(t *testing.T, status int) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/health" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	return port
}

func TestHealthcheck(t *testing.T) {
	port := serve(t, http.StatusOK)
	if err := healthcheck(config.Config{HTTPAddr: ":" + port}); err != nil {
		t.Errorf("healthy server: %v", err)
	}
	if err := healthcheck(config.Config{HTTPAddr: "127.0.0.1:" + port}); err != nil {
		t.Errorf("explicit host: %v", err)
	}

	port = serve(t, http.StatusServiceUnavailable)
	if err := healthcheck(config.Config{HTTPAddr: ":" + port}); err == nil {
		t.Error("unhealthy server should fail")
	}
	if err := healthcheck(config.Config{HTTPAddr: "127.0.0.1:1"}); err == nil {
		t.Error("closed port should fail")
	}
}
