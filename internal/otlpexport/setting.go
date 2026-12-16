// Package otlpexport sends each traced check's own spans to the organization's OTLP/HTTP endpoint (docs/plan-tracing.md, step 3), so the
// parent span the site's tracing sees in traceparent arrives too. Workers queue the spans (Enqueue); a job on the primary sends them (Job).
package otlpexport

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/secrets"
	"hawkeye/internal/validation"
)

const (
	// MaxHeaders is how many headers an endpoint may get (an API key, a dataset name).
	MaxHeaders = 5
	// MaxEndpointLen and MaxHeaderValueLen bound what is stored.
	MaxEndpointLen    = 500
	MaxHeaderValueLen = 1024
	// TracesPath is the OTLP/HTTP path for traces, added to an endpoint that doesn't end with it.
	TracesPath = "/v1/traces"
)

// ErrNotSet means the organization has no OTLP export.
var ErrNotSet = errors.New("no OTLP export is set up")

// Setting is the organization's OTLP export as the app shows it: header values are write-only.
type Setting struct {
	Endpoint      string       `json:"endpoint"`
	Headers       []HeaderView `json:"headers"`
	Enabled       bool         `json:"enabled"`
	LastSuccessAt *time.Time   `json:"last_success_at"`
	LastError     *string      `json:"last_error"`
	LastErrorAt   *time.Time   `json:"last_error_at"`
}

// HeaderView is a stored header: its name, never its value.
type HeaderView struct {
	Name string `json:"name"`
	Set  bool   `json:"set"`
}

// Input saves the setting. A header sent without a value keeps the value stored under the same name.
type Input struct {
	Endpoint string        `json:"endpoint"`
	Headers  []HeaderInput `json:"headers"`
	Enabled  *bool         `json:"enabled"` // default true
}

type HeaderInput struct {
	Name  string  `json:"name"`
	Value *string `json:"value"`
}

// header is a header as stored: the value sealed.
type header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Header is a header ready to send.
type Header struct{ Name, Value string }

// Service reads and writes the setting.
type Service struct {
	pool *pgxpool.Pool
	box  *secrets.Box
}

func NewService(pool *pgxpool.Pool, box *secrets.Box) *Service { return &Service{pool: pool, box: box} }

func sealContext(orgID uuid.UUID) string { return "otlp_export:" + orgID.String() }

// NormalizeEndpoint checks an endpoint and returns it as requests use it: https, a host, port 443, no user name, password, query or fragment,
// ending in /v1/traces (added when it doesn't). The address rules (public addresses only) are enforced when connecting.
func NormalizeEndpoint(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("is required")
	}
	if len(s) > MaxEndpointLen {
		return "", errors.New("must be at most 500 characters")
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return "", errors.New("must be an https address, such as https://otlp.example.com")
	}
	if u.User != nil {
		return "", errors.New("can't include a user name or password: add the key as a header instead")
	}
	if p := u.Port(); p != "" && p != "443" {
		return "", errors.New("must use port 443 (HawkEye sends only to the standard https port)")
	}
	if u.RawQuery != "" || u.Fragment != "" || strings.Contains(s, "?") || strings.Contains(s, "#") {
		return "", errors.New("can't include a query string")
	}
	u.Host = strings.ToLower(u.Hostname())
	u.Path = strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(u.Path, TracesPath) {
		u.Path += TracesPath
	}
	u.RawPath = ""
	return u.String(), nil
}

func hostOf(endpoint string) string {
	u, err := url.Parse(endpoint)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// reservedHeaders are set by HawkEye on every export.
var reservedHeaders = []string{"content-type", "content-length", "content-encoding", "host", "user-agent", "connection", "transfer-encoding"}

func validName(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r > 127 || !strings.ContainsRune("!#$%&'*+-.^_`|~0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ", r) {
			return false
		}
	}
	return true
}

// Get returns the setting, or ErrNotSet.
func (s *Service) Get(ctx context.Context, orgID uuid.UUID) (Setting, error) {
	var st Setting
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT endpoint, headers, enabled, last_success_at, last_error, last_error_at FROM otlp_exports WHERE organization_id = $1`, orgID).
		Scan(&st.Endpoint, &raw, &st.Enabled, &st.LastSuccessAt, &st.LastError, &st.LastErrorAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Setting{}, ErrNotSet
	}
	if err != nil {
		return Setting{}, err
	}
	var hs []header
	if err := json.Unmarshal(raw, &hs); err != nil {
		return Setting{}, err
	}
	st.Headers = make([]HeaderView, len(hs))
	for i, h := range hs {
		st.Headers[i] = HeaderView{Name: h.Name, Set: h.Value != ""}
	}
	return st, nil
}

// Save validates in and stores it, sealing new header values. Changing the endpoint forgets the last outcome.
func (s *Service) Save(ctx context.Context, orgID uuid.UUID, in Input) (Setting, error) {
	bad := map[string]string{}
	endpoint, err := NormalizeEndpoint(in.Endpoint)
	if err != nil {
		bad["endpoint"] = err.Error()
	}
	if len(in.Headers) > MaxHeaders {
		bad["headers"] = "can have at most 5 headers"
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Setting{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a no-op after Commit
	var raw []byte
	var oldEndpoint string
	err = tx.QueryRow(ctx, `SELECT endpoint, headers FROM otlp_exports WHERE organization_id = $1 FOR UPDATE`, orgID).Scan(&oldEndpoint, &raw)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Setting{}, err
	}
	var stored []header
	if raw != nil {
		if err := json.Unmarshal(raw, &stored); err != nil {
			return Setting{}, err
		}
	}
	out := []header{}
	seen := map[string]bool{}
	for i, h := range in.Headers {
		if i >= MaxHeaders {
			break
		}
		field := func(f string) string { return "headers[" + strconv.Itoa(i) + "]." + f }
		name := strings.TrimSpace(h.Name)
		lower := strings.ToLower(name)
		switch {
		case !validName(name):
			bad[field("name")] = "must be a valid header name"
			continue
		case slices.Contains(reservedHeaders, lower):
			bad[field("name")] = "is set by HawkEye"
			continue
		case seen[lower]:
			bad[field("name")] = "is listed twice"
			continue
		}
		seen[lower] = true
		if h.Value == nil {
			if oldEndpoint != "" && endpoint != "" && hostOf(oldEndpoint) != hostOf(endpoint) {
				// A saved value (often an API key) is never sent to a host it wasn't entered for.
				bad[field("value")] = "enter it again: the endpoint's host changed"
				continue
			}
			kept := ""
			for _, o := range stored {
				if strings.EqualFold(o.Name, name) {
					kept = o.Value
				}
			}
			if kept == "" {
				bad[field("value")] = "is required"
				continue
			}
			out = append(out, header{Name: name, Value: kept})
			continue
		}
		v := strings.TrimSpace(*h.Value)
		switch {
		case v == "":
			bad[field("value")] = "is required"
			continue
		case len(v) > MaxHeaderValueLen:
			bad[field("value")] = "must be at most 1024 characters"
			continue
		case strings.ContainsAny(v, "\r\n\x00"):
			bad[field("value")] = "can't contain a line break"
			continue
		}
		if s.box == nil {
			return Setting{}, secrets.ErrNoKey
		}
		sealed, err := s.box.Seal(v, sealContext(orgID))
		if err != nil {
			return Setting{}, err
		}
		out = append(out, header{Name: name, Value: sealed})
	}
	if len(bad) > 0 {
		return Setting{}, &validation.Error{Fields: bad}
	}
	enabled := in.Enabled == nil || *in.Enabled
	hs, err := json.Marshal(out)
	if err != nil {
		return Setting{}, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO otlp_exports (organization_id, endpoint, headers, enabled) VALUES ($1, $2, $3, $4)
		ON CONFLICT (organization_id) DO UPDATE SET endpoint = $2, headers = $3, enabled = $4, updated_at = now(),
			last_success_at = CASE WHEN otlp_exports.endpoint = $2 THEN otlp_exports.last_success_at END,
			last_error = CASE WHEN otlp_exports.endpoint = $2 THEN otlp_exports.last_error END,
			last_error_at = CASE WHEN otlp_exports.endpoint = $2 THEN otlp_exports.last_error_at END`, orgID, endpoint, hs, enabled); err != nil {
		return Setting{}, err
	}
	if !enabled || oldEndpoint != endpoint {
		// Spans queued for the old endpoint, or for an export now off, are not sent.
		if _, err := tx.Exec(ctx, `DELETE FROM otlp_span_queue WHERE organization_id = $1`, orgID); err != nil {
			return Setting{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Setting{}, err
	}
	return s.Get(ctx, orgID)
}

// Delete removes the setting and any spans still queued. Deleting what isn't there is not an error.
func (s *Service) Delete(ctx context.Context, orgID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `WITH q AS (DELETE FROM otlp_span_queue WHERE organization_id = $1)
		DELETE FROM otlp_exports WHERE organization_id = $1`, orgID)
	return err
}

// target is where and how to send: the endpoint and its opened headers.
type target struct {
	Endpoint string
	Headers  []Header
	Enabled  bool
}

// load returns the setting ready to send, or ErrNotSet.
func (s *Service) load(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, orgID uuid.UUID) (target, error) {
	var t target
	var raw []byte
	err := q.QueryRow(ctx, `SELECT endpoint, headers, enabled FROM otlp_exports WHERE organization_id = $1`, orgID).Scan(&t.Endpoint, &raw, &t.Enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return target{}, ErrNotSet
	}
	if err != nil {
		return target{}, err
	}
	var hs []header
	if err := json.Unmarshal(raw, &hs); err != nil {
		return target{}, err
	}
	for _, h := range hs {
		if s.box == nil {
			return target{}, secrets.ErrNoKey
		}
		v, err := s.box.Open(h.Value, sealContext(orgID))
		if err != nil {
			return target{}, err
		}
		t.Headers = append(t.Headers, Header{Name: h.Name, Value: v})
	}
	return t, nil
}

// recordOutcome keeps the last success or error for the app. msg "" is a success.
func (s *Service) recordOutcome(ctx context.Context, orgID uuid.UUID, endpoint, msg string) error {
	var err error
	if msg == "" {
		_, err = s.pool.Exec(ctx, `UPDATE otlp_exports SET last_success_at = now(), last_error = NULL, last_error_at = NULL
			WHERE organization_id = $1 AND endpoint = $2`, orgID, endpoint)
	} else {
		_, err = s.pool.Exec(ctx, `UPDATE otlp_exports SET last_error = $3, last_error_at = now() WHERE organization_id = $1 AND endpoint = $2`,
			orgID, endpoint, msg)
	}
	return err
}
