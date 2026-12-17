package privatelocations

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/audit"
	"hawkeye/internal/email"
	"hawkeye/internal/errtrack"
	"hawkeye/internal/jobs"
)

const (
	// KeyWarnBefore is how long before an agent key expires the organization's owner is warned, as for API keys.
	KeyWarnBefore = 7 * 24 * time.Hour
	// keyWarnMinLifetime skips the warning for a key made to last little more than a week: its owner just chose that date.
	keyWarnMinLifetime = 8 * 24 * time.Hour
	// keyExpiredWindow is how long after expiry the "has expired" email may still go out (a worker that was down catches up, within reason).
	keyExpiredWindow = 3 * 24 * time.Hour
)

// KeyExpiryJob emails an organization's owner before and when one of its agent keys expires (docs/plan-private-locations.md, "Agent key
// defaults"). Keys never expire unless the owner sets a date, and an expired key stops the agent, which stops the location's checks: the
// emails make sure that is noticed first. Each email is claimed in the database before it is sent, so several workers never send it twice.
type KeyExpiryJob struct {
	pool       *pgxpool.Pool
	mail       email.Sender
	log        *slog.Logger
	appBaseURL string
	interval   time.Duration
	batch      int
	now        func() time.Time
	rep        errtrack.Reporter
	audit      *audit.Recorder
}

func NewKeyExpiryJob(pool *pgxpool.Pool, mail email.Sender, log *slog.Logger, appBaseURL string, interval time.Duration) *KeyExpiryJob {
	return &KeyExpiryJob{pool: pool, mail: mail, log: log, appBaseURL: appBaseURL, interval: interval, batch: 200, now: time.Now, rep: errtrack.Noop{}}
}

// WithReporter sends unexpected errors to an error tracker.
func (j *KeyExpiryJob) WithReporter(r errtrack.Reporter) *KeyExpiryJob {
	j.rep = r
	return j
}

// WithAudit records each expired key in the organization's security log.
func (j *KeyExpiryJob) WithAudit(r *audit.Recorder) *KeyExpiryJob {
	j.audit = r
	return j
}

// WithClock replaces the clock, for tests.
func (j *KeyExpiryJob) WithClock(now func() time.Time) *KeyExpiryJob {
	j.now = now
	return j
}

func (j *KeyExpiryJob) Run(ctx context.Context) {
	jobs.Loop{Name: "agent key expiry emails", Interval: j.interval, Log: j.log, Reporter: j.rep}.Every(ctx, func(ctx context.Context) error {
		_, err := j.RunOnce(ctx)
		return err
	})
}

type expiringKey struct {
	id                  uuid.UUID
	prefix, location    string
	expiresAt           time.Time
	address, orgName    string
	expired             bool
	locationID, ownerID uuid.UUID
	orgID               uuid.UUID
}

// RunOnce sends the emails that are due and returns how many.
func (j *KeyExpiryJob) RunOnce(ctx context.Context) (int, error) {
	now := j.now()
	// The owner is the recipient: an agent key belongs to the organization, not to the member who created it.
	const recipient = `FROM private_locations l, organizations o, organization_members om, users u
		WHERE l.id = k.location_id AND l.deleted_at IS NULL AND o.id = l.organization_id
		  AND om.organization_id = o.id AND om.role = 'owner' AND u.id = om.user_id AND u.disabled_at IS NULL`
	const returning = `RETURNING k.id, k.prefix, l.name, k.expires_at, u.email, o.name, l.id, u.id, o.id`
	warn, err := j.claim(ctx, false, `UPDATE private_location_keys k SET expiry_warned_at = $1 `+recipient+`
		AND k.id IN (SELECT id FROM private_location_keys WHERE revoked_at IS NULL AND expiry_warned_at IS NULL AND expires_at > $1
			AND expires_at <= $1 + $2::interval AND expires_at - created_at > $3::interval ORDER BY expires_at LIMIT $4 FOR UPDATE SKIP LOCKED) `+returning,
		now, KeyWarnBefore, keyWarnMinLifetime, j.batch)
	if err != nil {
		return 0, fmt.Errorf("claim agent key warnings: %w", err)
	}
	gone, err := j.claim(ctx, true, `UPDATE private_location_keys k SET expired_notified_at = $1 `+recipient+`
		AND k.id IN (SELECT id FROM private_location_keys WHERE revoked_at IS NULL AND expired_notified_at IS NULL AND expires_at <= $1
			AND expires_at > $1 - $2::interval ORDER BY expires_at LIMIT $3 FOR UPDATE SKIP LOCKED) `+returning,
		now, keyExpiredWindow, j.batch)
	if err != nil {
		return 0, fmt.Errorf("claim agent key expired notices: %w", err)
	}
	for _, k := range append(warn, gone...) {
		j.send(ctx, k)
	}
	// The expiry itself goes in the security log, once per key: the claim above already makes it once.
	for _, k := range gone {
		j.audit.Record(ctx, audit.Event{Action: audit.AgentKeyExpired, OrganizationID: k.orgID, Actor: audit.Actor{Type: audit.ActorSystem},
			TargetType: "private_location", TargetID: k.locationID.String(), TargetName: k.location,
			Details: map[string]any{"prefix": k.prefix, "expired_at": k.expiresAt}})
	}
	return len(warn) + len(gone), nil
}

func (j *KeyExpiryJob) claim(ctx context.Context, expired bool, sql string, args ...any) ([]expiringKey, error) {
	rows, err := j.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []expiringKey
	for rows.Next() {
		k := expiringKey{expired: expired}
		if err := rows.Scan(&k.id, &k.prefix, &k.location, &k.expiresAt, &k.address, &k.orgName, &k.locationID, &k.ownerID, &k.orgID); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (j *KeyExpiryJob) send(ctx context.Context, k expiringKey) {
	date := k.expiresAt.UTC().Format("January 2, 2006")
	c := email.Content{
		Facts: []email.Fact{{Label: "Private location", Value: k.location}, {Label: "Key", Value: k.prefix + "…"},
			{Label: "Organization", Value: k.orgName}, {Label: "Expires", Value: date}},
		ButtonLabel: "Manage private locations", ButtonURL: j.appBaseURL + "/private-locations", AppBaseURL: j.appBaseURL,
		Note: "To replace a key without a gap, create a second key, give it to the agent, then revoke the old one. Agent keys don't expire " +
			"unless an expiry date is set, and you can clear it on the same page.",
	}
	subject := "Your HawkEye agent key for " + k.location + " expires soon"
	if k.expired {
		c.Preheader, c.Heading, c.Tone = "The agent key of a private location has expired.", "An agent key has expired", email.ToneAlert
		c.Paragraphs = []string{"The agent at " + k.location + " used this key. It has expired, so HawkEye now refuses the agent, and the " +
			"monitors that run from this location aren't being checked from there. Create a new key and give it to the agent to start again."}
		subject = "Your HawkEye agent key for " + k.location + " has expired"
	} else {
		c.Preheader, c.Heading = "The agent key of a private location expires soon.", "An agent key expires soon"
		c.Paragraphs = []string{"The agent at " + k.location + " uses this key, which expires on " + date + ". After that HawkEye refuses " +
			"the agent and the location's checks stop, so replace the key before then, or clear its expiry date."}
	}
	if err := j.mail.Send(ctx, c.Message("", k.address, subject)); err != nil {
		j.log.ErrorContext(ctx, "send agent key expiry email failed", "key_id", k.id, "location_id", k.locationID, "expired", k.expired, "error", err)
	}
}
