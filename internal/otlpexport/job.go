package otlpexport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/errtrack"
	"hawkeye/internal/jobs"
	"hawkeye/internal/plans"
	"hawkeye/internal/safehttp"
)

const (
	// BatchSize is the most queued checks sent in one request.
	BatchSize = 100
	// MaxAttempts is how many times a batch is tried before its spans are dropped.
	MaxAttempts = 5
	// MaxAge is how long spans may wait: older ones are dropped rather than sent late.
	MaxAge = time.Hour
	// Timeout bounds one export request.
	Timeout = 10 * time.Second
	lease   = 30 * time.Second
	// maxErrorLen bounds the error kept for the app.
	maxErrorLen = 200
	userAgent   = "HawkEye-OTLP/1.0"
)

// Counter counts queued checks by outcome: queued, dropped_full (the queue was at MaxQueuedPerOrg), sent, retried, dropped (given up on or
// refused by the endpoint), dropped_off (the export was turned off or the plan no longer includes it), expired. metrics.Metrics.OTLPExport is
// one; nil counts nothing.
type Counter func(outcome string, n int)

// NewClient is the client exports use: HawkEye's address rules (public addresses, port 443) and no redirects, so a request can't be sent
// somewhere other than the endpoint the owner entered.
func NewClient() *http.Client { return noRedirects(safehttp.New(safehttp.Config{}, Timeout)) }

func noRedirects(c *http.Client) *http.Client {
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c
}

// Job sends queued spans. Several instances can run: each batch is claimed with FOR UPDATE SKIP LOCKED and held by a lease.
type Job struct {
	pool     *pgxpool.Pool
	svc      *Service
	client   *http.Client
	count    Counter
	log      *slog.Logger
	rep      errtrack.Reporter
	interval time.Duration
	now      func() time.Time
}

// NewJob returns a Job that opens header values with svc's secrets box. client nil uses NewClient; count may be nil.
func NewJob(pool *pgxpool.Pool, svc *Service, client *http.Client, count Counter, log *slog.Logger) *Job {
	if client == nil {
		client = NewClient()
	}
	return &Job{pool: pool, svc: svc, client: client, count: count, log: log, rep: errtrack.Noop{}, interval: 2 * time.Second, now: time.Now}
}

func (j *Job) WithReporter(r errtrack.Reporter) *Job {
	j.rep = r
	return j
}

func (j *Job) add(outcome string, n int) {
	if j.count != nil && n > 0 {
		j.count(outcome, n)
	}
}

// Run sends batches until ctx is canceled, waiting a moment whenever there is nothing to send.
func (j *Job) Run(ctx context.Context) {
	jobs.Loop{Name: "otlp_export", Interval: j.interval, Jitter: 0.5, Log: j.log, Reporter: j.rep}.Run(ctx, j.RunOne)
}

// RunOne sends one batch of one organization's queued spans. It reports whether there was one.
func (j *Job) RunOne(ctx context.Context) (bool, error) {
	if err := j.expire(ctx); err != nil {
		return false, err
	}
	var orgID uuid.UUID
	var ids []int64
	var raws [][]byte
	var attempts int
	rows, err := j.pool.Query(ctx, `WITH org AS (
			SELECT organization_id FROM otlp_span_queue
			WHERE next_attempt_at <= now() AND (locked_until IS NULL OR locked_until < now())
			ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED),
		batch AS (
			SELECT q.id FROM otlp_span_queue q
			WHERE q.organization_id = (SELECT organization_id FROM org) AND q.next_attempt_at <= now() AND (q.locked_until IS NULL OR q.locked_until < now())
			ORDER BY q.id LIMIT $1 FOR UPDATE SKIP LOCKED)
		UPDATE otlp_span_queue q SET locked_until = now() + $2::interval, attempts = q.attempts + 1
		FROM batch WHERE q.id = batch.id
		RETURNING q.id, q.organization_id, q.spans, q.attempts`, BatchSize, lease)
	if err != nil {
		return false, err
	}
	for rows.Next() {
		var id int64
		var raw []byte
		var a int
		if err := rows.Scan(&id, &orgID, &raw, &a); err != nil {
			rows.Close()
			return false, err
		}
		ids, raws, attempts = append(ids, id), append(raws, raw), max(attempts, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}
	if len(ids) == 0 {
		return false, nil
	}

	t, err := j.svc.load(ctx, j.pool, orgID)
	switch {
	case errors.Is(err, ErrNotSet):
		j.add("dropped_off", len(ids))
		return true, j.remove(ctx, ids)
	case err != nil:
		return true, errors.Join(err, j.later(ctx, ids, attempts, 0))
	}
	allowed, err := planAllows(ctx, j.pool, orgID)
	if err != nil {
		return true, errors.Join(err, j.later(ctx, ids, attempts, 0))
	}
	if !t.Enabled || !allowed {
		j.add("dropped_off", len(ids))
		return true, j.remove(ctx, ids)
	}

	batch := make([]check, 0, len(raws))
	for _, raw := range raws {
		var c check
		if err := json.Unmarshal(raw, &c); err != nil {
			return true, err
		}
		batch = append(batch, c)
	}
	res := send(ctx, j.client, t, build(batch))
	if ctx.Err() != nil { // shutting down: give the batch back as it was
		bg := context.WithoutCancel(ctx)
		_, err := j.pool.Exec(bg, `UPDATE otlp_span_queue SET locked_until = NULL, attempts = attempts - 1 WHERE id = ANY($1)`, ids)
		return true, err
	}
	j.log.InfoContext(ctx, "otlp export", "organization_id", orgID, "checks", len(ids), "status", res.Status, "ok", res.OK, "retry", res.Retry)
	if err := j.svc.recordOutcome(ctx, orgID, t.Endpoint, res.errorText()); err != nil {
		return true, err
	}
	switch {
	case res.OK:
		j.add("sent", len(ids))
		return true, j.remove(ctx, ids)
	case res.Retry && attempts < MaxAttempts:
		j.add("retried", len(ids))
		return true, j.later(ctx, ids, attempts, res.RetryAfter)
	default:
		j.add("dropped", len(ids))
		return true, j.remove(ctx, ids)
	}
}

// expire drops spans waiting longer than MaxAge, in a bounded batch.
func (j *Job) expire(ctx context.Context) error {
	tag, err := j.pool.Exec(ctx, `DELETE FROM otlp_span_queue WHERE id IN (
		SELECT id FROM otlp_span_queue WHERE created_at < now() - $1::interval ORDER BY id LIMIT 1000 FOR UPDATE SKIP LOCKED)`, MaxAge)
	if err == nil {
		j.add("expired", int(tag.RowsAffected()))
	}
	return err
}

func (j *Job) remove(ctx context.Context, ids []int64) error {
	_, err := j.pool.Exec(ctx, `DELETE FROM otlp_span_queue WHERE id = ANY($1)`, ids)
	return err
}

// later releases a batch to be tried again after backoff: 10 s, 20 s, 40 s… or what the endpoint's Retry-After asked, at most 10 minutes.
func (j *Job) later(ctx context.Context, ids []int64, attempts int, retryAfter time.Duration) error {
	wait := min(10*time.Second<<max(attempts-1, 0), 10*time.Minute)
	if retryAfter > 0 {
		wait = min(retryAfter, 10*time.Minute)
	}
	_, err := j.pool.Exec(ctx, `UPDATE otlp_span_queue SET locked_until = NULL, next_attempt_at = now() + $2::interval WHERE id = ANY($1)`, ids, wait)
	return err
}

func planAllows(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, orgID uuid.UUID) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT `+plans.OTLPExportEnabledSQL("$1", "$2", "$3"), orgID, plans.PaidAccessStatuses(), plans.FreeCode).Scan(&ok)
	return ok, err
}

// Outcome is what the endpoint answered.
type Outcome struct {
	OK         bool          `json:"ok"`
	Status     int           `json:"status"`            // the HTTP status; 0 when no response arrived
	Message    string        `json:"message,omitempty"` // why it failed, in words, with the start of the endpoint's answer
	Retry      bool          `json:"-"`
	RetryAfter time.Duration `json:"-"`
}

func (o Outcome) errorText() string {
	if o.OK {
		return ""
	}
	return o.Message
}

// send makes one export request. A 200 is success (an OTLP partial success counts as success: the endpoint said why in its body); 429, 502,
// 503 and 504, and no response at all, are worth retrying; anything else is not.
func send(ctx context.Context, client *http.Client, t target, body exportRequest) Outcome {
	raw, err := json.Marshal(body)
	if err != nil {
		return Outcome{Message: "could not build the request"}
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.Endpoint, bytes.NewReader(raw))
	if err != nil {
		return Outcome{Message: "the endpoint address is not valid"}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent)
	for _, h := range t.Headers {
		req.Header.Set(h.Name, h.Value)
	}
	resp, err := client.Do(req)
	if err != nil {
		msg := "the endpoint could not be reached"
		switch {
		case errors.Is(err, safehttp.ErrBlocked):
			return Outcome{Message: "the endpoint's address is not public, so HawkEye can't send to it"}
		case errors.Is(err, context.DeadlineExceeded):
			msg = "the endpoint did not answer within 10 seconds"
		}
		return Outcome{Message: msg, Retry: true}
	}
	defer resp.Body.Close()
	answer, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	o := Outcome{Status: resp.StatusCode}
	switch c := resp.StatusCode; {
	case c >= 200 && c < 300:
		o.OK = true
		return o
	case c == http.StatusTooManyRequests || c == http.StatusBadGateway || c == http.StatusServiceUnavailable || c == http.StatusGatewayTimeout:
		o.Retry = true
		if s, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && s > 0 {
			o.RetryAfter = time.Duration(s) * time.Second
		}
	case c >= 300 && c < 400:
		o.Message = fmt.Sprintf("the endpoint answered HTTP %d, a redirect; enter the address it redirects to", c)
		return o
	}
	o.Message = fmt.Sprintf("the endpoint answered HTTP %d", resp.StatusCode)
	if a := clean(string(answer)); a != "" {
		o.Message += ": " + a
	}
	return o
}

// clean makes the start of an endpoint's answer safe to show: printable characters on one line, at most maxErrorLen.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxErrorLen {
		s = string(r[:maxErrorLen-1]) + "…"
	}
	return s
}

// Test sends one test span to the organization's endpoint now, and keeps the outcome as the setting's last success or error.
func (s *Service) Test(ctx context.Context, client *http.Client, orgID uuid.UUID) (Outcome, error) {
	t, err := s.load(ctx, s.pool, orgID)
	if err != nil {
		return Outcome{}, err
	}
	now := time.Now()
	traceID := newSpanID() + newSpanID()
	body := exportRequest{ResourceSpans: []resourceSpans{{
		Resource: resource{Attributes: []attr{str("service.name", ServiceName)}},
		ScopeSpans: []scopeSpans{{Scope: scope{Name: "hawkeye.observer/checks", Version: "1"}, Spans: []span{{TraceID: traceID, SpanID: newSpanID(),
			Name: "HawkEye test span", Kind: kindInternal, StartTimeUnixNano: nanos(now.Add(-time.Millisecond)), EndTimeUnixNano: nanos(now),
			Attributes: []attr{str("hawkeye.test", "Sent from HawkEye's OTLP export settings")}, Status: &status{Code: statusOK}}}}},
	}}}
	o := send(ctx, client, t, body)
	if err := s.recordOutcome(ctx, orgID, t.Endpoint, o.errorText()); err != nil {
		return Outcome{}, err
	}
	return o, nil
}
