// Package config reads all settings from environment variables (see .env.example).
package config

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	HTTPAddr          string
	DatabaseURL       string
	RedisURL          string
	DataDir           string
	LogLevel          string
	CORSOrigins       []string
	WorkerConcurrency int
	JobTimeout        time.Duration
}

// Load reads the environment. Defaults suit running directly on the host
// against `docker compose up postgres redis`.
func Load() Config {
	return Config{
		HTTPAddr:          env("HTTP_ADDR", ":8000"),
		DatabaseURL:       env("DATABASE_URL", "postgres://pagehouse:pagehouse@localhost:5432/pagehouse?sslmode=disable"),
		RedisURL:          env("REDIS_URL", "redis://localhost:6379/0"),
		DataDir:           env("DATA_DIR", "./data"),
		LogLevel:          env("LOG_LEVEL", "info"),
		CORSOrigins:       splitList(env("CORS_ORIGINS", "http://localhost:5173,http://localhost:8080")),
		WorkerConcurrency: envInt("WORKER_CONCURRENCY", 4),
		JobTimeout:        envDuration("JOB_TIMEOUT", 6*time.Hour),
	}
}

// EpubPath is where the EPUB for a novel is written.
func (c Config) EpubPath(novelID int64) string {
	return filepath.Join(c.DataDir, "epubs", fmt.Sprintf("%d.epub", novelID))
}

func (c Config) SlogLevel() slog.Level {
	var l slog.Level
	if err := l.UnmarshalText([]byte(c.LogLevel)); err != nil {
		return slog.LevelInfo
	}
	return l
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return v
	}
	return def
}

func envDuration(key string, def time.Duration) time.Duration {
	if v, err := time.ParseDuration(os.Getenv(key)); err == nil {
		return v
	}
	return def
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
