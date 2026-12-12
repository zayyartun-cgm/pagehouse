package queue

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/hibiken/asynq"

	"pagehouse/backend/internal/store"
)

func TestNewClientRejectsBadURL(t *testing.T) {
	if _, err := NewClient("not-a-redis-url", time.Minute); err == nil {
		t.Error("want error for invalid REDIS_URL")
	}
}

func TestEnqueueRejectsUnknownKind(t *testing.T) {
	c, err := NewClient("redis://127.0.0.1:1/0", time.Minute) // never dialed
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Enqueue(context.Background(), "bogus", "id"); err == nil {
		t.Error("want error for unknown job kind")
	}
}

func TestTaskTypesCoverEveryKind(t *testing.T) {
	for _, kind := range []string{store.KindCrawl, store.KindEpub} {
		if taskTypes[kind] == "" {
			t.Errorf("no task type for kind %q", kind)
		}
	}
}

// Integration: needs TEST_REDIS_URL (set by `make test` and CI).
func TestEnqueueIntegration(t *testing.T) {
	url := os.Getenv("TEST_REDIS_URL")
	if url == "" {
		t.Skip("TEST_REDIS_URL not set; skipping Redis integration test")
	}
	ctx := context.Background()
	c, err := NewClient(url, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Ping(ctx); err != nil {
		t.Fatal(err)
	}

	jobID := "test-" + time.Now().Format("150405.000000000")
	if err := c.Enqueue(ctx, store.KindEpub, jobID); err != nil {
		t.Fatal(err)
	}
	// Same id twice is rejected by asynq: a job is never queued twice.
	if err := c.Enqueue(ctx, store.KindEpub, jobID); err == nil {
		t.Error("duplicate enqueue should fail")
	}

	opt, _ := asynq.ParseRedisURI(url)
	insp := asynq.NewInspector(opt)
	defer insp.Close()
	t.Cleanup(func() { _ = insp.DeleteTask("default", jobID) })

	info, err := insp.GetTaskInfo("default", jobID)
	if err != nil {
		t.Fatal(err)
	}
	var p Payload
	if err := json.Unmarshal(info.Payload, &p); err != nil || p.JobID != jobID {
		t.Errorf("payload = %s (%v)", info.Payload, err)
	}
	if info.Type != TypeEpub || info.MaxRetry != 0 || info.Timeout != 5*time.Minute {
		t.Errorf("task = type %s, max retry %d, timeout %v", info.Type, info.MaxRetry, info.Timeout)
	}
}
