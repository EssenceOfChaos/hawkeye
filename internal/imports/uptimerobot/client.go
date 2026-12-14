// Package uptimerobot reads an UptimeRobot account with a read-only API key (v3 API) and maps it into an import preview.
// Design: docs/plan-uptimerobot-import.md.
package uptimerobot

import (
	"bytes"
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

// BaseURL is the only place requests go: a fixed host, so the import adds no way to reach other addresses.
const BaseURL = "https://api.uptimerobot.com/v3"

const (
	maxBody      = 16 << 20         // a page of 200 monitors is well under 1 MiB
	maxWait      = 60 * time.Second // the most a client waits out rate limits, in all
	defaultReset = 10 * time.Second // a 429 without x-ratelimit-reset
)

var (
	ErrKeyInvalid  = errors.New("uptimerobot: the API key was not accepted")
	ErrKeyCanWrite = errors.New("uptimerobot: the API key can make changes; use the read-only key")
	ErrRateLimited = errors.New("uptimerobot: rate limited for too long")
	ErrForeignLink = errors.New("uptimerobot: a next page link points somewhere else")
	errTooLarge    = errors.New("uptimerobot: response too large")
)

// APIError is any other answer that isn't a success. It carries UptimeRobot's error code, never the response body.
type APIError struct {
	Status int
	Code   string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("uptimerobot: HTTP %d (code %q)", e.Status, e.Code)
}

// Client reads one account. The key lives only as long as the client: it is never stored or logged, and no error carries it.
type Client struct {
	http   *http.Client
	base   string
	key    string
	waited time.Duration
	sleep  func(context.Context, time.Duration) error
}

// New returns a client for the real API.
func New(key string) *Client {
	return newClient(BaseURL, key, &http.Client{Timeout: 30 * time.Second})
}

// NewAt is New against another address and HTTP client: for tests that stand in for UptimeRobot.
func NewAt(base, key string, hc *http.Client) *Client { return newClient(base, key, hc) }

func newClient(base, key string, hc *http.Client) *Client {
	return &Client{http: hc, base: strings.TrimSuffix(base, "/"), key: key, sleep: sleepCtx}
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

// CheckReadOnly tells a read-only key from one that can write, without changing anything: it asks to change a monitor that can't exist
// (PATCH /monitors/1 with no fields). A read-only key is refused with 401 and code 003-001; a key that can write gets 404.
func (c *Client) CheckReadOnly(ctx context.Context) error {
	status, body, err := c.do(ctx, http.MethodPatch, c.base+"/monitors/1", []byte("{}"))
	if err != nil {
		return err
	}
	switch {
	case status == http.StatusUnauthorized && errorCode(body) == "003-001":
		return nil
	case status == http.StatusUnauthorized:
		return ErrKeyInvalid
	case status == http.StatusNotFound:
		return ErrKeyCanWrite
	}
	return &APIError{Status: status, Code: errorCode(body)}
}

// get reads path (under the base) or a full URL already checked by the caller, into out.
func (c *Client) get(ctx context.Context, pathOrURL string, out any) error {
	u := pathOrURL
	if strings.HasPrefix(u, "/") {
		u = c.base + u
	}
	status, body, err := c.do(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	switch {
	case status == http.StatusUnauthorized:
		return ErrKeyInvalid
	case status < 200 || status > 299:
		return &APIError{Status: status, Code: errorCode(body)}
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("uptimerobot: reading %s: %w", strings.TrimPrefix(u, c.base), err)
	}
	return nil
}

// do sends one request, waiting out rate limits (x-ratelimit-reset seconds) up to maxWait in all, and returns the status and at most maxBody
// bytes of the body.
func (c *Client) do(ctx context.Context, method, u string, payload []byte) (int, []byte, error) {
	for {
		req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(payload))
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.key)
		req.Header.Set("Accept", "application/json")
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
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
		wait := defaultReset
		if s, err := strconv.Atoi(res.Header.Get("x-ratelimit-reset")); err == nil && s >= 0 {
			wait = time.Duration(s) * time.Second
		}
		if left := maxWait - c.waited; left <= 0 {
			return 0, nil, ErrRateLimited
		} else if wait > left {
			wait = left
		}
		if err := c.sleep(ctx, wait); err != nil {
			return 0, nil, err
		}
		c.waited += wait
	}
}

// errorCode is UptimeRobot's code from an error body ("003-001"), or "".
func errorCode(body []byte) string {
	var e struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(body, &e)
	return e.Code
}
