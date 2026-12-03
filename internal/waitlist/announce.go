package waitlist

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/email"
	"hawkeye/internal/jobs"
)

// Announcing a launch (docs/plan-admin-and-ai-feedback.md) replaces the manual procedure: staff press Announce launch on the staff page, each confirmed
// sign-up gets one email from AnnounceJob, and its address is deleted after that email is sent (or given up on). Unconfirmed sign-ups are deleted
// without an email. Once announced, a feature takes no more sign-ups and can't be announced again.

var (
	// ErrAlreadyAnnounced means the feature's launch was announced before.
	ErrAlreadyAnnounced = errors.New("this feature's launch was already announced")
	// ErrRecipientsChanged means the number of confirmed sign-ups isn't what the staff member saw in the preview.
	ErrRecipientsChanged = errors.New("the number of people changed")
	// ErrLaunched means the feature has launched, so there is nothing to sign up for.
	ErrLaunched = errors.New("this feature has launched")
)

func (s *Service) notLaunched(ctx context.Context, feature string) error {
	var launched bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM waitlist_announcements WHERE feature = $1)`, feature).Scan(&launched); err != nil {
		return err
	}
	if launched {
		return ErrLaunched
	}
	return nil
}

// Preview is what announcing a feature would send.
type Preview struct {
	Recipients int           `json:"recipients"`
	Message    email.Message `json:"-"`
}

// Preview returns how many confirmed people would get the announcement, and the email (addressed to nobody).
func (s *Service) Preview(ctx context.Context, feature string) (Preview, error) {
	if err := validFeature(feature); err != nil {
		return Preview{}, err
	}
	var p Preview
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM waitlist_entries WHERE feature = $1 AND confirmed_at IS NOT NULL`, feature).Scan(&p.Recipients); err != nil {
		return p, err
	}
	p.Message = launchEmail(s.appBaseURL, feature, "")
	return p, nil
}

// Announce records the launch of feature by the staff member by, if its confirmed sign-ups still number expectRecipients (what the preview
// showed). It drops the unconfirmed sign-ups and queues the confirmed ones for AnnounceJob. All of it is one transaction.
func (s *Service) Announce(ctx context.Context, feature string, by uuid.UUID, expectRecipients int) (Announcement, error) {
	if err := validFeature(feature); err != nil {
		return Announcement{}, err
	}
	var a Announcement
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var byArg any
		if by != uuid.Nil {
			byArg = by
		}
		tag, err := tx.Exec(ctx, `INSERT INTO waitlist_announcements (feature, announced_by) VALUES ($1, $2) ON CONFLICT (feature) DO NOTHING`, feature, byArg)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrAlreadyAnnounced
		}
		// The sign-ups are locked, so one confirmed meanwhile can't slip between the count and the queueing.
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM (SELECT 1 FROM waitlist_entries WHERE feature = $1 AND confirmed_at IS NOT NULL FOR UPDATE) c`, feature).
			Scan(&n); err != nil {
			return err
		}
		if n != expectRecipients {
			return ErrRecipientsChanged
		}
		if _, err := tx.Exec(ctx, `DELETE FROM waitlist_entries WHERE feature = $1 AND confirmed_at IS NULL`, feature); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE waitlist_entries SET announce_after = now(), announce_attempts = 0 WHERE feature = $1`, feature); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `UPDATE waitlist_announcements SET recipients = $2, finished_at = CASE WHEN $2 = 0 THEN now() END WHERE feature = $1
			RETURNING announced_at, recipients, sent, failed, finished_at`, feature, n).Scan(&a.AnnouncedAt, &a.Recipients, &a.Sent, &a.Failed, &a.FinishedAt)
	})
	return a, err
}

// launchEmail is the one email a sign-up gets: fixed text, no message from staff.
func launchEmail(appBaseURL, feature, to string) email.Message {
	name := Features[feature]
	title := strings.ToUpper(name[:1]) + name[1:]
	url := appBaseURL + Links[feature]
	c := email.Content{
		Preheader: title + " is ready in HawkEye.", Heading: title + " is here",
		Paragraphs: []string{fmt.Sprintf("You asked us to tell you when %s launched. It's ready.", name),
			"This is the one email you signed up for; we've removed your address from the waitlist."},
		ButtonLabel: "Try it", ButtonURL: url, Tone: email.ToneSuccess, AppBaseURL: appBaseURL,
	}
	return c.Message("", to, title+" is now in HawkEye")
}

// AnnounceConfig tunes AnnounceJob. Zero values take the defaults.
type AnnounceConfig struct {
	Interval    time.Duration                   // between looks for work when there is none (default 30 s)
	Pace        time.Duration                   // between two emails (default 1 s)
	MaxAttempts int                             // sends tried per address before giving up (default 5)
	Backoff     func(attempt int) time.Duration // after a failed send (default 1 minute × 2^(attempt−1))
	AppBaseURL  string
}

// lease is how long a claimed address waits before another worker may try it, should this one die mid-send.
const lease = 5 * time.Minute

// AnnounceJob sends the announcement emails. Several instances can run: each address is claimed with FOR UPDATE SKIP LOCKED and a lease.
type AnnounceJob struct {
	pool *pgxpool.Pool
	mail email.Sender
	cfg  AnnounceConfig
	log  *slog.Logger
}

func NewAnnounceJob(pool *pgxpool.Pool, mail email.Sender, cfg AnnounceConfig, log *slog.Logger) *AnnounceJob {
	if cfg.Interval <= 0 {
		cfg.Interval = 30 * time.Second
	}
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = 5
	}
	if cfg.Backoff == nil {
		cfg.Backoff = func(attempt int) time.Duration { return time.Minute << max(0, attempt-1) }
	}
	return &AnnounceJob{pool: pool, mail: mail, cfg: cfg, log: log}
}

func (j *AnnounceJob) Run(ctx context.Context) {
	jobs.Loop{Name: "waitlist announcements", Interval: j.cfg.Interval, Busy: j.cfg.Pace, Log: j.log}.Run(ctx, j.RunOne)
}

// RunOne sends at most one announcement email and reports whether there was one due.
func (j *AnnounceJob) RunOne(ctx context.Context) (bool, error) {
	// An announcement is finished once nothing of its feature is queued, however the last address went: sent, given up on, or removed meanwhile
	// (the leave link, a deleted account). Checking here, not only after a send, also covers two workers finishing its last two addresses at once.
	if _, err := j.pool.Exec(ctx, `UPDATE waitlist_announcements a SET finished_at = now() WHERE finished_at IS NULL
		AND NOT EXISTS (SELECT 1 FROM waitlist_entries e WHERE e.feature = a.feature AND e.announce_after IS NOT NULL)`); err != nil {
		return false, err
	}
	var id uuid.UUID
	var feature, to string
	var attempts int
	err := j.pool.QueryRow(ctx, `UPDATE waitlist_entries SET announce_after = now() + $1::interval, announce_attempts = announce_attempts + 1
		WHERE id = (SELECT id FROM waitlist_entries WHERE announce_after <= now() ORDER BY announce_after FOR UPDATE SKIP LOCKED LIMIT 1)
		RETURNING id, feature, email, announce_attempts`, lease).Scan(&id, &feature, &to, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	sendErr := j.mail.Send(ctx, launchEmail(j.cfg.AppBaseURL, feature, to))
	switch {
	case sendErr == nil:
		return true, j.done(ctx, id, feature, "sent")
	case attempts >= j.cfg.MaxAttempts:
		j.log.WarnContext(ctx, "gave up on a launch announcement email", "feature", feature, "attempts", attempts, "error", sendErr)
		return true, j.done(ctx, id, feature, "failed")
	default:
		_, err := j.pool.Exec(ctx, `UPDATE waitlist_entries SET announce_after = now() + $2::interval WHERE id = $1`, id, j.cfg.Backoff(attempts))
		return true, err
	}
}

// done deletes the address (it was given for this one email) and counts it, finishing the announcement when none is left.
func (j *AnnounceJob) done(ctx context.Context, id uuid.UUID, feature, column string) error {
	return pgx.BeginFunc(ctx, j.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM waitlist_entries WHERE id = $1`, id); err != nil {
			return err
		}
		// column is "sent" or "failed", never request data.
		_, err := tx.Exec(ctx, `UPDATE waitlist_announcements SET `+column+` = `+column+` + 1,
			finished_at = CASE WHEN NOT EXISTS (SELECT 1 FROM waitlist_entries WHERE feature = $1 AND announce_after IS NOT NULL) THEN now() END
			WHERE feature = $1`, feature)
		return err
	})
}
