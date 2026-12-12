// Command pagehouse is the single backend binary:
//
//	pagehouse api          serve the HTTP API
//	pagehouse worker       process background jobs
//	pagehouse migrate      apply database migrations
//	pagehouse healthcheck  exit 0 if the local API is healthy (Docker HEALTHCHECK)
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"pagehouse/backend/internal/api"
	"pagehouse/backend/internal/config"
	"pagehouse/backend/internal/db"
	"pagehouse/backend/internal/queue"
	"pagehouse/backend/internal/store"
	"pagehouse/backend/internal/worker"
	_ "pagehouse/scraper/sources/all" // register every source
)

const usage = "usage: pagehouse <api|worker|migrate|healthcheck>"

func main() {
	cfg := config.Load()
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.SlogLevel()})))

	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	switch os.Args[1] {
	case "api":
		err = runAPI(ctx, cfg)
	case "worker":
		err = runWorker(ctx, cfg)
	case "migrate":
		err = db.Migrate(ctx, cfg.DatabaseURL)
	case "healthcheck":
		err = healthcheck(cfg)
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		slog.Error("exiting", "cmd", os.Args[1], "err", err)
		os.Exit(1)
	}
}

func runAPI(ctx context.Context, cfg config.Config) error {
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	q, err := queue.NewClient(cfg.RedisURL, cfg.JobTimeout)
	if err != nil {
		return err
	}
	defer q.Close()

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           api.New(cfg, store.New(pool, cfg.EpubPath), q),
		ReadHeaderTimeout: 10 * time.Second,
		// No WriteTimeout: SSE streams stay open. Request contexts derive from
		// ctx, so open streams end when the process is asked to stop.
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	errc := make(chan error, 1)
	go func() {
		slog.Info("api listening", "addr", cfg.HTTPAddr, "docs", "/api/docs")
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func runWorker(ctx context.Context, cfg config.Config) error {
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	return worker.Run(ctx, cfg, store.New(pool, cfg.EpubPath))
}

func healthcheck(cfg config.Config) error {
	addr := cfg.HTTPAddr
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://" + addr + "/api/health")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health check returned %s", resp.Status)
	}
	return nil
}
