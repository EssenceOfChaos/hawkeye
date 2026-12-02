package waitlist_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/auth"
	"hawkeye/internal/email"
	"hawkeye/internal/testutil"
	"hawkeye/internal/waitlist"
)

const feature = "browser_checks"

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// failing is a mailer whose provider is down, counting the attempts.
type failing struct {
	mu sync.Mutex
	n  int
}

func (f *failing) Send(context.Context, email.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	return errors.New("provider down")
}

func signups(t *testing.T, pool *pgxpool.Pool, confirmed, pending int) {
	t.Helper()
	for i := range confirmed {
		if _, err := pool.Exec(t.Context(), `INSERT INTO waitlist_entries (feature, email, confirmed_at) VALUES ($1, $2, now())`, feature, uuid.NewString()[:8]+"@example.com"); err != nil {
			t.Fatal(err, i)
		}
	}
	for range pending {
		if _, err := pool.Exec(t.Context(), `INSERT INTO waitlist_entries (feature, email, confirm_expires_at) VALUES ($1, $2, now() + interval '1 day')`, feature, uuid.NewString()[:8]+"@example.com"); err != nil {
			t.Fatal(err)
		}
	}
}

func cfg() waitlist.AnnounceConfig {
	return waitlist.AnnounceConfig{MaxAttempts: 5, Backoff: func(int) time.Duration { return 0 }, AppBaseURL: "https://app.test"}
}

// drain runs the job until it has nothing due.
func drain(t *testing.T, j *waitlist.AnnounceJob) {
	t.Helper()
	for range 100 {
		more, err := j.RunOne(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if !more {
			return
		}
	}
	t.Fatal("the job never finished")
}

func announcement(t *testing.T, pool *pgxpool.Pool) (recipients, sent, failed int, finished bool) {
	t.Helper()
	if err := pool.QueryRow(t.Context(), `SELECT recipients, sent, failed, finished_at IS NOT NULL FROM waitlist_announcements WHERE feature = $1`, feature).
		Scan(&recipients, &sent, &failed, &finished); err != nil {
		t.Fatal(err)
	}
	return
}

func rows(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM waitlist_entries WHERE feature = $1`, feature).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAnnouncingSendsOneEmailPerConfirmedAddressAndDeletesEach(t *testing.T) {
	pool := testutil.NewPool(t)
	mail := &email.Memory{}
	svc := waitlist.NewService(pool, mail, quiet, "https://app.test")
	signups(t, pool, 3, 1)
	p, err := svc.Preview(t.Context(), feature)
	if err != nil || p.Recipients != 3 || !strings.Contains(p.Message.Subject, "is now in HawkEye") {
		t.Fatalf("preview %+v %v", p, err)
	}
	if _, err := svc.Announce(t.Context(), feature, uuid.Nil, 3); err != nil {
		t.Fatal(err)
	}
	drain(t, waitlist.NewAnnounceJob(pool, mail, cfg(), quiet))
	if n := len(mail.Messages()); n != 3 {
		t.Fatalf("%d emails", n)
	}
	if rows(t, pool) != 0 {
		t.Fatal("addresses kept after the announcement")
	}
	if r, s, f, done := announcement(t, pool); r != 3 || s != 3 || f != 0 || !done {
		t.Fatalf("recipients %d sent %d failed %d finished %v", r, s, f, done)
	}
	if !strings.Contains(mail.Messages()[0].Text, "https://app.test"+waitlist.Links[feature]) {
		t.Fatalf("the email links to the feature: %s", mail.Messages()[0].Text)
	}
}

func TestAnnouncingWithNobodyConfirmedFinishesAtOnce(t *testing.T) {
	pool := testutil.NewPool(t)
	svc := waitlist.NewService(pool, &email.Memory{}, quiet, "https://app.test")
	signups(t, pool, 0, 2)
	if _, err := svc.Announce(t.Context(), feature, uuid.Nil, 0); err != nil {
		t.Fatal(err)
	}
	if r, s, f, done := announcement(t, pool); r != 0 || s != 0 || f != 0 || !done {
		t.Fatalf("recipients %d sent %d failed %d finished %v", r, s, f, done)
	}
	if rows(t, pool) != 0 {
		t.Fatal("pending sign-ups are dropped without an email")
	}
}

func TestAFeatureCanBeAnnouncedOnce(t *testing.T) {
	pool := testutil.NewPool(t)
	svc := waitlist.NewService(pool, &email.Memory{}, quiet, "https://app.test")
	if _, err := svc.Announce(t.Context(), feature, uuid.Nil, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Announce(t.Context(), feature, uuid.Nil, 0); !errors.Is(err, waitlist.ErrAlreadyAnnounced) {
		t.Fatalf("got %v", err)
	}
}

func TestAStalePreviewIsRefused(t *testing.T) {
	pool := testutil.NewPool(t)
	svc := waitlist.NewService(pool, &email.Memory{}, quiet, "https://app.test")
	signups(t, pool, 2, 0)
	if _, err := svc.Announce(t.Context(), feature, uuid.Nil, 1); !errors.Is(err, waitlist.ErrRecipientsChanged) {
		t.Fatalf("got %v", err)
	}
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM waitlist_announcements`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("a refused announcement left a record: %d %v", n, err)
	}
}

func TestSignUpsAreRefusedAfterAnnouncing(t *testing.T) {
	pool := testutil.NewPool(t)
	svc := waitlist.NewService(pool, &email.Memory{}, quiet, "https://app.test")
	if _, err := svc.Announce(t.Context(), feature, uuid.Nil, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Join(t.Context(), feature, "late@example.com"); !errors.Is(err, waitlist.ErrLaunched) {
		t.Fatalf("Join: %v", err)
	}
	now := time.Now()
	u := auth.User{ID: uuid.New(), Email: "member@example.com", EmailVerifiedAt: &now}
	if _, err := svc.JoinVerified(t.Context(), feature, u); !errors.Is(err, waitlist.ErrLaunched) {
		t.Fatalf("JoinVerified: %v", err)
	}
}

func TestAFailingProviderBacksOffThenGivesUp(t *testing.T) {
	pool := testutil.NewPool(t)
	svc := waitlist.NewService(pool, &email.Memory{}, quiet, "https://app.test")
	signups(t, pool, 1, 0)
	if _, err := svc.Announce(t.Context(), feature, uuid.Nil, 1); err != nil {
		t.Fatal(err)
	}
	down := &failing{}
	c := cfg()
	c.MaxAttempts = 2
	drain(t, waitlist.NewAnnounceJob(pool, down, c, quiet))
	if down.n != 2 {
		t.Fatalf("%d attempts, want 2", down.n)
	}
	if rows(t, pool) != 0 {
		t.Fatal("the address was kept after giving up")
	}
	if _, s, f, done := announcement(t, pool); s != 0 || f != 1 || !done {
		t.Fatalf("sent %d failed %d finished %v", s, f, done)
	}
}

func TestAFailedSendWaitsBeforeTheNextAttempt(t *testing.T) {
	pool := testutil.NewPool(t)
	svc := waitlist.NewService(pool, &email.Memory{}, quiet, "https://app.test")
	signups(t, pool, 1, 0)
	if _, err := svc.Announce(t.Context(), feature, uuid.Nil, 1); err != nil {
		t.Fatal(err)
	}
	down := &failing{}
	c := cfg()
	c.Backoff = func(int) time.Duration { return time.Hour }
	drain(t, waitlist.NewAnnounceJob(pool, down, c, quiet))
	if down.n != 1 {
		t.Fatalf("%d attempts at once, want 1 then a pause", down.n)
	}
}

func TestARestartedJobDoesNotSendTwice(t *testing.T) {
	pool := testutil.NewPool(t)
	mail := &email.Memory{}
	svc := waitlist.NewService(pool, mail, quiet, "https://app.test")
	signups(t, pool, 1, 0)
	if _, err := svc.Announce(t.Context(), feature, uuid.Nil, 1); err != nil {
		t.Fatal(err)
	}
	drain(t, waitlist.NewAnnounceJob(pool, mail, cfg(), quiet))
	drain(t, waitlist.NewAnnounceJob(pool, mail, cfg(), quiet))
	if n := len(mail.Messages()); n != 1 {
		t.Fatalf("%d emails", n)
	}
}

func TestEveryFeatureHasALink(t *testing.T) {
	for key := range waitlist.Features {
		if !strings.HasPrefix(waitlist.Links[key], "/") {
			t.Errorf("%s has no in-app link", key)
		}
	}
	if len(waitlist.Links) != len(waitlist.Features) {
		t.Errorf("Links has a feature that isn't in Features")
	}
}
