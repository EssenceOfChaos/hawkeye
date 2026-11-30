package errtrack

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/getsentry/sentry-go/attribute"
)

// Config for the Sentry reporter. An empty DSN disables reporting (New returns Noop).
type Config struct {
	DSN         string
	Environment string
	Release     string
}

var (
	emailRe  = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	secretRe = regexp.MustCompile(`\b(?:sk|rk|pk|whsec)_[A-Za-z0-9_]{6,}`)
	tokenRe  = regexp.MustCompile(`(?i)(password|passwd|secret|token)(["'=:\s]+)[^\s"',;&]+`)
	// Whole header values (Bearer/Basic schemes contain a space, cookies hold several pairs) are redacted to the end of the line.
	headerRe = regexp.MustCompile(`(?i)\b(authorization|cookie|set-cookie)\b[ \t]*[:=][^\n]*`)
)

// Scrub removes personal data and credentials from text that is about to leave the process. Database errors in particular can
// echo the offending row ("Key (email)=(someone@example.com) already exists").
func Scrub(s string) string {
	s = emailRe.ReplaceAllString(s, "[email]")
	s = secretRe.ReplaceAllString(s, "[redacted]")
	s = headerRe.ReplaceAllString(s, "$1: [redacted]")
	return tokenRe.ReplaceAllString(s, "$1$2[redacted]")
}

type sentryReporter struct {
	client *sentry.Client
	// logs writes to Sentry's logs. The client is not the process-wide one, so the logger is given a hub of its own that points at it.
	logs sentry.Logger
}

// clientOptions is the one place that decides what leaves the process: every event is scrubbed, and no user, server name or request is attached.
func clientOptions(cfg Config) sentry.ClientOptions {
	return sentry.ClientOptions{
		Dsn: cfg.DSN, Environment: cfg.Environment, Release: cfg.Release,
		AttachStacktrace: true,
		// Nothing about users or requests is collected. Every field is set because DataCollection, unlike the SendDefaultPII it replaces, collects
		// user info, headers, cookies, query parameters and bodies for any field left unset.
		DataCollection: &sentry.DataCollection{
			UserInfo:    sentry.Set(false),
			Cookies:     &sentry.KeyValueCollectionBehavior{Mode: sentry.CollectionOff},
			HTTPHeaders: &sentry.HeaderCollectionConfig{Request: &sentry.KeyValueCollectionBehavior{Mode: sentry.CollectionOff}, Response: &sentry.KeyValueCollectionBehavior{Mode: sentry.CollectionOff}},
			HTTPBodies:  []sentry.BodyType{},
			QueryParams: &sentry.KeyValueCollectionBehavior{Mode: sentry.CollectionOff},
		},
		// Scrub every event, including messages, exception values and breadcrumbs, before it is sent.
		BeforeSend: func(ev *sentry.Event, _ *sentry.EventHint) *sentry.Event {
			ev.Message = Scrub(ev.Message)
			for i := range ev.Exception {
				ev.Exception[i].Value = Scrub(ev.Exception[i].Value)
			}
			ev.ServerName = ""
			ev.User = sentry.User{}
			ev.Request = nil
			return ev
		},
		// Logs get the same treatment as events. The SDK adds the machine's host name to every log as sentry.server.address; events carry no server name,
		// so logs do not either.
		BeforeSendLog: func(l *sentry.Log) *sentry.Log {
			l.Body = Scrub(l.Body)
			delete(l.Attributes, "sentry.server.address")
			for k, v := range l.Attributes {
				if v.Type() == attribute.STRING {
					l.Attributes[k] = attribute.StringValue(Scrub(v.AsString()))
				}
			}
			return l
		},
	}
}

// New returns a Reporter and a shutdown function that flushes pending events. With no DSN it returns Noop and a no-op shutdown.
func New(cfg Config) (Reporter, func(), error) {
	if cfg.DSN == "" {
		return Noop{}, func() {}, nil
	}
	client, err := sentry.NewClient(clientOptions(cfg))
	if err != nil {
		return nil, nil, fmt.Errorf("sentry: %w", err)
	}
	hub := sentry.NewHub(client, sentry.NewScope())
	logs := sentry.NewLogger(sentry.SetHubOnContext(context.Background(), hub))
	return &sentryReporter{client: client, logs: logs}, func() { client.Flush(3 * time.Second) }, nil
}

// Describe names where events go, for the startup log: the ingest host and the project number from the DSN. The key in the DSN is not included.
// ok is false for an empty or malformed DSN.
func Describe(dsn string) (host, project string, ok bool) {
	u, err := url.Parse(dsn)
	if err != nil || u.Host == "" || u.Scheme == "" {
		return "", "", false
	}
	return u.Hostname(), path.Base(u.Path), true
}

// lockedBuffer collects the SDK's diagnostics from its sender goroutine.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// TestReport is the outcome of SendTest.
type TestReport struct {
	EventID string
	// Delivered is true when the event was sent and the SDK reported no problem doing so.
	Delivered bool
	// Problems holds the SDK's diagnostic lines about a failed or refused delivery, scrubbed of the DSN key.
	Problems []string
}

// problemPhrases are what the SDK writes to its debug log when a delivery goes wrong. The log also has ordinary lines ("Sending error [id] to host"),
// so matching on the word "error" alone would call every delivery a failure.
var problemPhrases = []string{"there was an issue", "failed", "error sending", "dropped", "too many requests", "timed out", "canceled", "rate limit"}

func isProblem(lowerLine string) bool {
	for _, p := range problemPhrases {
		if strings.Contains(lowerLine, p) {
			return true
		}
	}
	return false
}

// SendTest sends one clearly labeled test event and waits up to timeout for it to be delivered. It is for checking a new DSN: the normal Reporter sends
// in the background and never says whether Sentry accepted anything.
func SendTest(cfg Config, message string, timeout time.Duration) (TestReport, error) {
	if cfg.DSN == "" {
		return TestReport{}, errors.New("no DSN is set")
	}
	diag := &lockedBuffer{}
	opts := clientOptions(cfg)
	opts.Debug, opts.DebugWriter = true, diag
	client, err := sentry.NewClient(opts)
	if err != nil {
		return TestReport{}, fmt.Errorf("sentry: %w", err)
	}
	scope := sentry.NewScope()
	scope.SetTags(map[string]string{"component": "sentry-test"})
	id := client.CaptureException(errors.New(message), &sentry.EventHint{}, scope)
	flushed := client.Flush(timeout)

	rep := TestReport{}
	if id != nil {
		rep.EventID = string(*id)
	}
	key := ""
	if u, err := url.Parse(cfg.DSN); err == nil && u.User != nil {
		key = u.User.Username()
	}
	for _, line := range strings.Split(diag.String(), "\n") {
		l := strings.ToLower(line)
		if !isProblem(l) {
			continue
		}
		if key != "" {
			line = strings.ReplaceAll(line, key, "[key]")
		}
		rep.Problems = append(rep.Problems, strings.TrimSpace(Scrub(line)))
	}
	if !flushed {
		rep.Problems = append(rep.Problems, "the event was not delivered within the timeout")
	}
	rep.Delivered = id != nil && flushed && len(rep.Problems) == 0
	return rep, nil
}

// Notify records message as an info-level log. A log is not an issue: it appears under Explore > Logs, raises no issue alert and does not count against the
// error quota, which is what a routine notice should do.
func (s *sentryReporter) Notify(_ context.Context, message string, attrs map[string]string) {
	entry := s.logs.Info()
	for k, v := range attrs {
		entry = entry.String(k, v)
	}
	entry.Emit(message)
}

// Capture sends err with the given tags. It does not block: the SDK sends asynchronously.
func (s *sentryReporter) Capture(_ context.Context, err error, fields map[string]string) {
	if err == nil {
		return
	}
	scope := sentry.NewScope()
	scope.SetTags(fields)
	s.client.CaptureException(err, &sentry.EventHint{}, scope)
}
