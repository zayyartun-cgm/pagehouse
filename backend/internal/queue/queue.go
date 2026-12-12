// Package queue enqueues background tasks on Redis (asynq). The worker package consumes them.
package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/hibiken/asynq"
	"github.com/redis/go-redis/v9"

	"pagehouse/backend/internal/store"
)

// Task type names, one per job kind.
const (
	TypeCrawl = "pagehouse:crawl"
	TypeEpub  = "pagehouse:epub"
)

var taskTypes = map[string]string{store.KindCrawl: TypeCrawl, store.KindEpub: TypeEpub}

// Payload is the body of every task: the row in the jobs table to work on.
type Payload struct {
	JobID string `json:"job_id"`
}

type Client struct {
	asynq   *asynq.Client
	redis   *redis.Client
	timeout time.Duration
}

func NewClient(redisURL string, jobTimeout time.Duration) (*Client, error) {
	opt, err := asynq.ParseRedisURI(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse REDIS_URL: %w", err)
	}
	redisOpt, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse REDIS_URL: %w", err)
	}
	return &Client{asynq: asynq.NewClient(opt), redis: redis.NewClient(redisOpt), timeout: jobTimeout}, nil
}

// Enqueue queues the job. Failures are recorded on the job row, so asynq never retries.
func (c *Client) Enqueue(ctx context.Context, kind, jobID string) error {
	typ, ok := taskTypes[kind]
	if !ok {
		return fmt.Errorf("unknown job kind %q", kind)
	}
	payload, err := json.Marshal(Payload{JobID: jobID})
	if err != nil {
		return err
	}
	_, err = c.asynq.EnqueueContext(ctx, asynq.NewTask(typ, payload),
		asynq.TaskID(jobID),
		asynq.MaxRetry(0),
		asynq.Timeout(c.timeout),
		asynq.Retention(24*time.Hour),
	)
	return err
}

func (c *Client) Ping(ctx context.Context) error { return c.redis.Ping(ctx).Err() }

func (c *Client) Close() error {
	return errorsJoin(c.asynq.Close(), c.redis.Close())
}

func errorsJoin(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
