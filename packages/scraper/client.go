package scraper

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html/charset"
)

const (
	defaultUserAgent = "Mozilla/5.0 (compatible; pagehouse-scraper/0.1)"
	maxBodyBytes     = 20 << 20
)

// HTTPError is returned for non-2xx responses.
type HTTPError struct {
	URL        string
	StatusCode int
}

func (e *HTTPError) Error() string { return fmt.Sprintf("GET %s: HTTP %d", e.URL, e.StatusCode) }

// Client is the shared HTTP client every source goes through. It limits
// concurrency and request spacing per host and retries 429/5xx with backoff,
// so we never hammer a website no matter how many jobs run at once.
type Client struct {
	http        *http.Client
	userAgent   string
	concurrency int
	delay       time.Duration
	maxRetries  int

	mu       sync.Mutex
	limiters map[string]*hostLimiter
}

// Option configures a Client.
type Option func(*Client)

// WithPerHostLimit sets max in-flight requests and min spacing per host.
func WithPerHostLimit(concurrency int, delay time.Duration) Option {
	return func(c *Client) { c.concurrency, c.delay = max(concurrency, 1), delay }
}

// WithMaxRetries sets how many times a failed request is retried.
func WithMaxRetries(n int) Option { return func(c *Client) { c.maxRetries = n } }

// WithTimeout sets the per-request timeout.
func WithTimeout(d time.Duration) Option { return func(c *Client) { c.http.Timeout = d } }

// WithUserAgent overrides the User-Agent header.
func WithUserAgent(ua string) Option { return func(c *Client) { c.userAgent = ua } }

// NewClient returns a Client with polite defaults: 2 concurrent requests and
// 500ms between requests per host, 3 retries, 30s timeout.
func NewClient(opts ...Option) *Client {
	c := &Client{
		http:        &http.Client{Timeout: 30 * time.Second},
		userAgent:   defaultUserAgent,
		concurrency: 2,
		delay:       500 * time.Millisecond,
		maxRetries:  3,
		limiters:    map[string]*hostLimiter{},
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Get fetches rawURL and returns the body.
func (c *Client) Get(ctx context.Context, rawURL string) ([]byte, http.Header, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, nil, err
	}
	limiter := c.limiter(u.Host)

	for attempt := 0; ; attempt++ {
		body, header, retryAfter, err := c.do(ctx, limiter, rawURL)
		if err == nil {
			return body, header, nil
		}
		if !retryable(err) || attempt >= c.maxRetries {
			return nil, nil, err
		}
		wait := retryAfter
		if wait == 0 {
			wait = time.Duration(1<<attempt)*time.Second + time.Duration(rand.Int64N(int64(time.Second)))
		}
		wait = min(wait, time.Minute)
		slog.Warn("retrying request", "url", rawURL, "attempt", attempt+1, "wait", wait, "err", err)
		if err := sleep(ctx, wait); err != nil {
			return nil, nil, err
		}
	}
}

// GetDocument fetches rawURL and parses it as HTML, honoring the response charset.
func (c *Client) GetDocument(ctx context.Context, rawURL string) (*goquery.Document, error) {
	body, header, err := c.Get(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	r, err := charset.NewReader(strings.NewReader(string(body)), header.Get("Content-Type"))
	if err != nil {
		return nil, err
	}
	return goquery.NewDocumentFromReader(r)
}

func (c *Client) do(ctx context.Context, l *hostLimiter, rawURL string) ([]byte, http.Header, time.Duration, error) {
	if err := l.acquire(ctx); err != nil {
		return nil, nil, 0, err
	}
	defer l.release()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, nil, 0, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, nil, 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		var retryAfter time.Duration
		if secs, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
			retryAfter = time.Duration(secs) * time.Second
		}
		return nil, nil, retryAfter, &HTTPError{URL: rawURL, StatusCode: resp.StatusCode}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	return body, resp.Header, 0, err
}

func (c *Client) limiter(host string) *hostLimiter {
	c.mu.Lock()
	defer c.mu.Unlock()
	host = strings.ToLower(host)
	l, ok := c.limiters[host]
	if !ok {
		l = &hostLimiter{sem: make(chan struct{}, c.concurrency), delay: c.delay}
		c.limiters[host] = l
	}
	return l
}

func retryable(err error) bool {
	if httpErr, ok := err.(*HTTPError); ok {
		switch httpErr.StatusCode {
		case 429, 500, 502, 503, 504:
			return true
		}
		return false
	}
	// Network errors are retryable; context cancellation is not.
	return err != context.Canceled && err != context.DeadlineExceeded
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// hostLimiter allows at most cap(sem) in-flight requests and `delay` between request starts.
type hostLimiter struct {
	sem   chan struct{}
	delay time.Duration
	mu    sync.Mutex
	last  time.Time
}

func (l *hostLimiter) acquire(ctx context.Context) error {
	select {
	case l.sem <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if wait := time.Until(l.last.Add(l.delay)); wait > 0 {
		if err := sleep(ctx, wait); err != nil {
			<-l.sem
			return err
		}
	}
	l.last = time.Now()
	return nil
}

func (l *hostLimiter) release() { <-l.sem }
