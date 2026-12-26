// Package checkly reads a Checkly account with an API key and maps it into an import preview.
// Design: docs/plan-checkly-import.md.
package checkly

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Source names Checkly in a preview.
const Source = "checkly"

// BaseURL is the only place requests go: a fixed host, so the import adds no way to reach other addresses.
const BaseURL = "https://api.checklyhq.com"

const (
	maxBody     = 16 << 20         // a page of 100 checks with their scripts is well under this
	maxWait     = 60 * time.Second // the most a client waits out rate limits, in all
	defaultWait = 10 * time.Second // a 429 without Retry-After
)

var (
	ErrKeyInvalid   = errors.New("checkly: the API key was not accepted")
	ErrRateLimited  = errors.New("checkly: rate limited for too long")
	errTooLarge     = errors.New("checkly: response too large")
	errTooManyPages = errors.New("checkly: too many pages")
)

// APIError is any other answer that isn't a success. It never carries the response body.
type APIError struct{ Status int }

func (e *APIError) Error() string { return fmt.Sprintf("checkly: HTTP %d", e.Status) }

// Client reads one key's accounts. It sends only GET, because the key may be able to make changes. The key lives only as long as the client:
// it is never stored or logged, and no error carries it.
type Client struct {
	http   *http.Client
	base   string
	key    string
	waited time.Duration
	sleep  func(context.Context, time.Duration) error
}

// New returns a client for the real API.
func New(key string) *Client { return NewAt(BaseURL, key, &http.Client{Timeout: 30 * time.Second}) }

// NewAt is New against another address and HTTP client: for tests and recorded accounts that stand in for Checkly.
func NewAt(base, key string, hc *http.Client) *Client {
	own := *hc
	own.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse } // the key goes nowhere else
	return &Client{http: &own, base: strings.TrimSuffix(base, "/"), key: key, sleep: sleepCtx}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// get reads path into out, for one account ("" for the request that lists them).
func (c *Client) get(ctx context.Context, account, path string, out any) error {
	status, body, err := c.do(ctx, account, path)
	if err != nil {
		return err
	}
	switch {
	case status == http.StatusUnauthorized:
		return ErrKeyInvalid
	case status < 200 || status > 299:
		return &APIError{Status: status}
	}
	if err := json.Unmarshal(body, out); err != nil {
		// The decoder's own message can quote part of a value.
		path, _, _ = strings.Cut(path, "?")
		return fmt.Errorf("checkly: reading %s: unexpected format", path)
	}
	return nil
}

// do sends one GET, waiting out rate limits up to maxWait in all, and returns the status and at most maxBody bytes of the body.
func (c *Client) do(ctx context.Context, account, path string) (int, []byte, error) {
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.key)
		req.Header.Set("Accept", "application/json")
		if account != "" {
			req.Header.Set("X-Checkly-Account", account)
		}
		res, err := c.http.Do(req)
		if err != nil {
			return 0, nil, err
		}
		body, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
		res.Body.Close()
		if err != nil {
			return 0, nil, err
		}
		if len(body) > maxBody {
			return 0, nil, errTooLarge
		}
		if res.StatusCode != http.StatusTooManyRequests {
			return res.StatusCode, body, nil
		}
		wait := defaultWait
		if s, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && s >= 0 {
			wait = time.Duration(s) * time.Second
		}
		left := maxWait - c.waited
		if left <= 0 {
			return 0, nil, ErrRateLimited
		}
		wait = max(min(wait, left), time.Second) // "0" must not become a tight loop
		if end, ok := ctx.Deadline(); ok && time.Until(end) < wait {
			return 0, nil, ErrRateLimited // the request would be over before the wait is
		}
		if err := c.sleep(ctx, wait); err != nil {
			return 0, nil, err
		}
		c.waited += wait
	}
}
