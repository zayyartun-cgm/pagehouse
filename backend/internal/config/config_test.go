package config

import (
	"log/slog"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestDefaults(t *testing.T) {
	for _, k := range []string{"HTTP_ADDR", "DATABASE_URL", "REDIS_URL", "DATA_DIR", "LOG_LEVEL", "CORS_ORIGINS", "WORKER_CONCURRENCY", "JOB_TIMEOUT"} {
		t.Setenv(k, "")
	}
	c := Load()
	if c.HTTPAddr != ":8000" || c.DataDir != "./data" || c.WorkerConcurrency != 4 || c.JobTimeout != 6*time.Hour {
		t.Errorf("defaults = %+v", c)
	}
	if c.DatabaseURL == "" || c.RedisURL == "" {
		t.Error("connection URLs should have local defaults")
	}
	if !slices.Equal(c.CORSOrigins, []string{"http://localhost:5173", "http://localhost:8080"}) {
		t.Errorf("CORSOrigins = %v", c.CORSOrigins)
	}
}

func TestOverrides(t *testing.T) {
	t.Setenv("HTTP_ADDR", ":9000")
	t.Setenv("DATA_DIR", "/srv/data")
	t.Setenv("CORS_ORIGINS", " https://a.test , ,https://b.test ")
	t.Setenv("WORKER_CONCURRENCY", "12")
	t.Setenv("JOB_TIMEOUT", "90m")
	c := Load()
	if c.HTTPAddr != ":9000" || c.DataDir != "/srv/data" || c.WorkerConcurrency != 12 || c.JobTimeout != 90*time.Minute {
		t.Errorf("overrides = %+v", c)
	}
	if !slices.Equal(c.CORSOrigins, []string{"https://a.test", "https://b.test"}) {
		t.Errorf("CORSOrigins = %v", c.CORSOrigins)
	}
}

func TestInvalidNumbersFallBackToDefaults(t *testing.T) {
	t.Setenv("WORKER_CONCURRENCY", "lots")
	t.Setenv("JOB_TIMEOUT", "forever")
	c := Load()
	if c.WorkerConcurrency != 4 || c.JobTimeout != 6*time.Hour {
		t.Errorf("got concurrency %d timeout %v", c.WorkerConcurrency, c.JobTimeout)
	}
}

func TestEpubPath(t *testing.T) {
	c := Config{DataDir: "/data"}
	if got, want := c.EpubPath(42), filepath.Join("/data", "epubs", "42.epub"); got != want {
		t.Errorf("EpubPath = %q, want %q", got, want)
	}
}

func TestSlogLevel(t *testing.T) {
	cases := map[string]slog.Level{
		"debug": slog.LevelDebug, "INFO": slog.LevelInfo, "warn": slog.LevelWarn,
		"error": slog.LevelError, "nonsense": slog.LevelInfo,
	}
	for in, want := range cases {
		if got := (Config{LogLevel: in}).SlogLevel(); got != want {
			t.Errorf("SlogLevel(%q) = %v, want %v", in, got, want)
		}
	}
}
