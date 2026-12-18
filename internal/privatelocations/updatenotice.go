package privatelocations

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/email"
	"hawkeye/internal/errtrack"
	"hawkeye/internal/jobs"
)

// UpdateNoticeGrace is how long an agent may stay too old before the owner is emailed: someone updating it by hand right now shouldn't get
// an email about it.
const UpdateNoticeGrace = 10 * time.Minute

// UpdateNoticeJob emails an organization's owner once when one of its private locations runs an agent older than HawkEye supports
// (docs/plan-private-locations.md, "Versions"). HawkEye refuses such an agent, so nothing is checked from the location until it is updated.
// The email goes once per episode: an agent HawkEye accepts again clears update_needed_since and update_notified_at (Store.Seen). Each email
// is claimed in the database before it is sent, so several workers never send it twice.
type UpdateNoticeJob struct {
	pool       *pgxpool.Pool
	mail       email.Sender
	log        *slog.Logger
	appBaseURL string
	interval   time.Duration
	batch      int
	now        func() time.Time
	rep        errtrack.Reporter
}

func NewUpdateNoticeJob(pool *pgxpool.Pool, mail email.Sender, log *slog.Logger, appBaseURL string, interval time.Duration) *UpdateNoticeJob {
	return &UpdateNoticeJob{pool: pool, mail: mail, log: log, appBaseURL: appBaseURL, interval: interval, batch: 200, now: time.Now, rep: errtrack.Noop{}}
}

// WithReporter sends unexpected errors to an error tracker.
func (j *UpdateNoticeJob) WithReporter(r errtrack.Reporter) *UpdateNoticeJob {
	j.rep = r
	return j
}

// WithClock replaces the clock, for tests.
func (j *UpdateNoticeJob) WithClock(now func() time.Time) *UpdateNoticeJob {
	j.now = now
	return j
}

func (j *UpdateNoticeJob) Run(ctx context.Context) {
	jobs.Loop{Name: "agent update needed emails", Interval: j.interval, Log: j.log, Reporter: j.rep}.Every(ctx, func(ctx context.Context) error {
		_, err := j.RunOnce(ctx)
		return err
	})
}

type outdatedLocation struct {
	id                  uuid.UUID
	name, version, host string
	address, orgName    string
}

// RunOnce sends the emails that are due and returns how many.
func (j *UpdateNoticeJob) RunOnce(ctx context.Context) (int, error) {
	rows, err := j.pool.Query(ctx, `UPDATE private_locations l SET update_notified_at = $1
		FROM organizations o, organization_members om, users u
		WHERE o.id = l.organization_id AND om.organization_id = o.id AND om.role = 'owner' AND u.id = om.user_id AND u.disabled_at IS NULL
		  AND l.id IN (SELECT id FROM private_locations WHERE deleted_at IS NULL AND update_notified_at IS NULL
			AND update_needed_since <= $1::timestamptz - $2::interval ORDER BY update_needed_since LIMIT $3 FOR UPDATE SKIP LOCKED)
		RETURNING l.id, l.name, COALESCE(l.agent_version, ''), COALESCE(l.agent_hostname, ''), u.email, o.name`,
		j.now(), UpdateNoticeGrace, j.batch)
	if err != nil {
		return 0, fmt.Errorf("claim agent update notices: %w", err)
	}
	var due []outdatedLocation
	for rows.Next() {
		var l outdatedLocation
		if err := rows.Scan(&l.id, &l.name, &l.version, &l.host, &l.address, &l.orgName); err != nil {
			rows.Close()
			return 0, err
		}
		due = append(due, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, l := range due {
		j.send(ctx, l)
	}
	return len(due), nil
}

func (j *UpdateNoticeJob) send(ctx context.Context, l outdatedLocation) {
	version := l.version
	if version == "" {
		version = "unknown"
	}
	facts := []email.Fact{{Label: "Private location", Value: l.name}, {Label: "Organization", Value: l.orgName},
		{Label: "Agent version", Value: version}, {Label: "Oldest supported", Value: MinAgentVersion}}
	if l.host != "" {
		facts = append(facts, email.Fact{Label: "Host", Value: l.host})
	}
	c := email.Content{
		Preheader: "A private location's agent is too old, so its checks have stopped.",
		Heading:   "A HawkEye agent needs an update",
		Tone:      email.ToneAlert,
		Paragraphs: []string{
			"The agent at " + l.name + " runs a version HawkEye no longer supports, so HawkEye refuses it and the monitors that run from " +
				"this location aren't being checked from there.",
			"Update it to version " + MinAgentVersion + " or later: pull the image again (" + AgentImage + ") and restart the container, or " +
				"download the latest release and replace the binary. It keeps its key and starts checking again as soon as it calls in.",
		},
		Facts:       facts,
		ButtonLabel: "Open private locations", ButtonURL: j.appBaseURL + "/private-locations", AppBaseURL: j.appBaseURL,
		Note: "We send this once each time an agent falls behind. The private locations page shows the update notice until the agent is updated.",
	}
	if err := j.mail.Send(ctx, c.Message("", l.address, "Your HawkEye agent at "+l.name+" needs an update")); err != nil {
		j.log.ErrorContext(ctx, "send agent update notice failed", "location_id", l.id, "error", err)
	}
}
