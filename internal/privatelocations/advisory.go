package privatelocations

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/email"
	"hawkeye/internal/errtrack"
	"hawkeye/internal/jobs"
	"hawkeye/internal/validation"
)

// Security notices about the agent (docs/plan-private-locations.md, "Telling customers about an agent vulnerability"). The Terms ("Agent
// software") promise to notify affected customers of material vulnerabilities: staff write the notice on the staff page, and every owner of
// an organization with an agent older than the fixed version (or one that hasn't reported a version yet) gets one email, sent by AdvisoryJob.
// The email names that organization's outdated agents. Security notices can't be turned off.

// AgentImage is the agent's container image, as the app and docs give it.
const AgentImage = "ghcr.io/essenceofchaos/hawkeye-agent:latest"

var (
	// ErrAdvisoryRecipientsChanged means the number of owners to email isn't what the staff member saw in the preview.
	ErrAdvisoryRecipientsChanged = errors.New("the number of people changed")
	// ErrAdvisorySending means an earlier notice is still being sent: one at a time, so a double click never sends two.
	ErrAdvisorySending = errors.New("a security notice is still being sent")
)

var versionPattern = regexp.MustCompile(`^[0-9]{1,6}\.[0-9]{1,6}(\.[0-9]{1,6})?$`)

// AdvisoryDraft is what staff write.
type AdvisoryDraft struct {
	Title        string `json:"title"`
	Details      string `json:"details"`
	FixedVersion string `json:"fixed_version"`
}

func (d AdvisoryDraft) clean() (AdvisoryDraft, error) {
	d.Title = strings.Join(strings.Fields(d.Title), " ")
	d.Details = strings.TrimSpace(strings.ReplaceAll(d.Details, "\r\n", "\n"))
	d.FixedVersion = strings.TrimPrefix(strings.TrimSpace(d.FixedVersion), "v")
	switch {
	case d.Title == "" || utf8.RuneCountInString(d.Title) > 100:
		return d, validation.New("title", "must be 1 to 100 characters")
	case d.Details == "" || utf8.RuneCountInString(d.Details) > 2000:
		return d, validation.New("details", "must be 1 to 2,000 characters")
	case !versionPattern.MatchString(d.FixedVersion):
		return d, validation.New("fixed_version", "must be a version such as 1.0.3")
	}
	return d, nil
}

// Advisory is a sent notice, as the staff page lists it.
type Advisory struct {
	ID           uuid.UUID  `json:"id"`
	Title        string     `json:"title"`
	FixedVersion string     `json:"fixed_version"`
	CreatedAt    time.Time  `json:"created_at"`
	Recipients   int        `json:"recipients"`
	Sent         int        `json:"sent"`
	Failed       int        `json:"failed"`
	FinishedAt   *time.Time `json:"finished_at"`
}

// AdvisoryPreview is what sending a notice would do.
type AdvisoryPreview struct {
	Organizations int           `json:"organizations"`
	Recipients    int           `json:"recipients"`
	Message       email.Message `json:"-"`
}

// olderThan reports whether an agent's reported version is below fixed. A missing or unreadable version counts as older: that agent may
// still be the vulnerable one.
func olderThan(version, fixed string) bool {
	parse := func(v string) ([3]int, bool) {
		var out [3]int
		v = strings.TrimPrefix(v, "v")
		if i := strings.IndexAny(v, "-+ "); i >= 0 {
			v = v[:i]
		}
		parts := strings.Split(v, ".")
		if len(parts) < 2 || len(parts) > 3 {
			return out, false
		}
		for i, p := range parts {
			if p == "" || len(p) > 6 {
				return out, false
			}
			for _, r := range p {
				if r < '0' || r > '9' {
					return out, false
				}
				out[i] = out[i]*10 + int(r-'0')
			}
		}
		return out, true
	}
	have, ok := parse(version)
	want, _ := parse(fixed)
	return !ok || slices.Compare(have[:], want[:]) < 0
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

type outdatedAgent struct{ location, version string }

// outdatedAgents returns each organization's locations whose agent is older than fixed, by organization.
func outdatedAgents(ctx context.Context, q querier, fixed string, org *uuid.UUID) (map[uuid.UUID][]outdatedAgent, error) {
	rows, err := q.Query(ctx, `SELECT organization_id, name, COALESCE(agent_version, '') FROM private_locations
		WHERE deleted_at IS NULL AND ($1::uuid IS NULL OR organization_id = $1) ORDER BY organization_id, created_at, id`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID][]outdatedAgent{}
	for rows.Next() {
		var id uuid.UUID
		var a outdatedAgent
		if err := rows.Scan(&id, &a.location, &a.version); err != nil {
			return nil, err
		}
		if olderThan(a.version, fixed) {
			out[id] = append(out[id], a)
		}
	}
	return out, rows.Err()
}

type recipient struct{ org, user uuid.UUID }

// advisoryRecipients returns the owners of the organizations with an outdated agent.
func advisoryRecipients(ctx context.Context, q querier, fixed string) (orgs int, to []recipient, err error) {
	byOrg, err := outdatedAgents(ctx, q, fixed, nil)
	if err != nil || len(byOrg) == 0 {
		return 0, nil, err
	}
	ids := make([]uuid.UUID, 0, len(byOrg))
	for id := range byOrg {
		ids = append(ids, id)
	}
	rows, err := q.Query(ctx, `SELECT organization_id, user_id FROM organization_members WHERE role = 'owner' AND organization_id = ANY($1)
		ORDER BY organization_id, user_id`, ids)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r recipient
		if err := rows.Scan(&r.org, &r.user); err != nil {
			return 0, nil, err
		}
		to = append(to, r)
	}
	return len(byOrg), to, rows.Err()
}

// PreviewAdvisory returns how many owners a notice would go to, and the email as one of them would get it (with an example agent).
func PreviewAdvisory(ctx context.Context, pool *pgxpool.Pool, appBaseURL string, d AdvisoryDraft) (AdvisoryPreview, error) {
	d, err := d.clean()
	if err != nil {
		return AdvisoryPreview{}, err
	}
	orgs, to, err := advisoryRecipients(ctx, pool, d.FixedVersion)
	if err != nil {
		return AdvisoryPreview{}, err
	}
	msg := advisoryEmail(appBaseURL, d, "Example Organization", []outdatedAgent{{"Office (example)", "1.0.0"}}, "")
	return AdvisoryPreview{Organizations: orgs, Recipients: len(to), Message: msg}, nil
}

// SendAdvisory records the notice by the staff member by and queues one email per owner for AdvisoryJob, if the owners still number
// expectRecipients (what the preview showed). All of it is one transaction.
func SendAdvisory(ctx context.Context, pool *pgxpool.Pool, d AdvisoryDraft, by uuid.UUID, expectRecipients int) (Advisory, error) {
	d, err := d.clean()
	if err != nil {
		return Advisory{}, err
	}
	var a Advisory
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// One notice at a time: the lock makes a second request wait for the first and then see it still sending.
		if _, err := tx.Exec(ctx, `LOCK TABLE agent_advisories IN SHARE ROW EXCLUSIVE MODE`); err != nil {
			return err
		}
		var sending bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM agent_advisories WHERE finished_at IS NULL)`).Scan(&sending); err != nil {
			return err
		}
		if sending {
			return ErrAdvisorySending
		}
		_, to, err := advisoryRecipients(ctx, tx, d.FixedVersion)
		if err != nil {
			return err
		}
		if len(to) != expectRecipients {
			return ErrAdvisoryRecipientsChanged
		}
		var byArg any
		if by != uuid.Nil {
			byArg = by
		}
		if err := tx.QueryRow(ctx, `INSERT INTO agent_advisories (title, details, fixed_version, sent_by, recipients, finished_at)
			VALUES ($1, $2, $3, $4, $5::int, CASE WHEN $5::int = 0 THEN now() END)
			RETURNING id, title, fixed_version, created_at, recipients, sent, failed, finished_at`, d.Title, d.Details, d.FixedVersion, byArg, len(to)).
			Scan(&a.ID, &a.Title, &a.FixedVersion, &a.CreatedAt, &a.Recipients, &a.Sent, &a.Failed, &a.FinishedAt); err != nil {
			return err
		}
		orgs, users := make([]uuid.UUID, len(to)), make([]uuid.UUID, len(to))
		for i, r := range to {
			orgs[i], users[i] = r.org, r.user
		}
		_, err = tx.Exec(ctx, `INSERT INTO agent_advisory_recipients (advisory_id, organization_id, user_id)
			SELECT $1, o, u FROM unnest($2::uuid[], $3::uuid[]) AS t(o, u)`, a.ID, orgs, users)
		return err
	})
	return a, err
}

// ListAdvisories returns the notices sent, newest first.
func ListAdvisories(ctx context.Context, q querier) ([]Advisory, error) {
	rows, err := q.Query(ctx, `SELECT id, title, fixed_version, created_at, recipients, sent, failed, finished_at FROM agent_advisories
		ORDER BY created_at DESC LIMIT 20`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Advisory{}
	for rows.Next() {
		var a Advisory
		if err := rows.Scan(&a.ID, &a.Title, &a.FixedVersion, &a.CreatedAt, &a.Recipients, &a.Sent, &a.Failed, &a.FinishedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// advisoryEmail is the notice one owner gets: the staff member's title and details, what to do, and that organization's outdated agents.
func advisoryEmail(appBaseURL string, d AdvisoryDraft, orgName string, outdated []outdatedAgent, to string) email.Message {
	ps := []string{fmt.Sprintf("We fixed a security issue in the HawkEye agent, which %s runs for its private locations.", orgName)}
	for _, p := range strings.Split(d.Details, "\n\n") {
		if p = strings.TrimSpace(p); p != "" {
			ps = append(ps, p)
		}
	}
	ps = append(ps, fmt.Sprintf("Update every agent to version %s or later: pull %s again and restart the container, or download the new "+
		"release and replace the program. The Private locations page shows the version each agent reports.", d.FixedVersion, AgentImage))
	var facts []email.Fact
	if len(outdated) == 0 {
		ps = append(ps, fmt.Sprintf("Your agents now report version %s or later, so they already have the fix.", d.FixedVersion))
	} else {
		ps = append(ps, "Agents that last reported an older version, or none yet:")
		for _, a := range outdated {
			v := "version " + a.version
			if a.version == "" {
				v = "no version reported yet"
			}
			facts = append(facts, email.Fact{Label: a.location, Value: v})
		}
	}
	c := email.Content{
		Preheader:   fmt.Sprintf("Update your HawkEye agents to version %s or later.", d.FixedVersion),
		Heading:     d.Title,
		Paragraphs:  ps,
		Facts:       facts,
		ButtonLabel: "Open private locations",
		ButtonURL:   appBaseURL + "/private-locations",
		Note: fmt.Sprintf("You're receiving this as an owner of %s. HawkEye sends security notices about the agent to every owner of an "+
			"organization that runs one, and they can't be turned off.", orgName),
		Tone:       email.ToneAlert,
		AppBaseURL: appBaseURL,
	}
	return c.Message("", to, "Security update for the HawkEye agent: "+d.Title)
}

// AdvisoryConfig tunes AdvisoryJob. Zero values take the defaults.
type AdvisoryConfig struct {
	Interval    time.Duration                   // between looks for work when there is none (default 30 s)
	Pace        time.Duration                   // between two emails (default none)
	MaxAttempts int                             // sends tried per owner before giving up (default 5)
	Backoff     func(attempt int) time.Duration // after a failed send (default 1 minute × 2^(attempt−1))
	AppBaseURL  string
}

// advisoryLease is how long a claimed email waits before another worker may try it, should this one die mid-send.
const advisoryLease = 5 * time.Minute

// AdvisoryJob sends the notices. Several instances can run: each email is claimed with FOR UPDATE SKIP LOCKED and a lease.
type AdvisoryJob struct {
	pool *pgxpool.Pool
	mail email.Sender
	cfg  AdvisoryConfig
	log  *slog.Logger
	rep  errtrack.Reporter
}

func NewAdvisoryJob(pool *pgxpool.Pool, mail email.Sender, cfg AdvisoryConfig, log *slog.Logger) *AdvisoryJob {
	if cfg.Interval <= 0 {
		cfg.Interval = 30 * time.Second
	}
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = 5
	}
	if cfg.Backoff == nil {
		cfg.Backoff = func(attempt int) time.Duration { return time.Minute << max(0, attempt-1) }
	}
	return &AdvisoryJob{pool: pool, mail: mail, cfg: cfg, log: log, rep: errtrack.Noop{}}
}

// WithReporter sends unexpected errors to an error tracker.
func (j *AdvisoryJob) WithReporter(r errtrack.Reporter) *AdvisoryJob {
	j.rep = r
	return j
}

func (j *AdvisoryJob) Run(ctx context.Context) {
	jobs.Loop{Name: "agent security notices", Interval: j.cfg.Interval, Busy: j.cfg.Pace, Log: j.log, Reporter: j.rep}.Run(ctx, j.RunOne)
}

// RunOne sends at most one notice email and reports whether there was one due.
func (j *AdvisoryJob) RunOne(ctx context.Context) (bool, error) {
	// A notice is finished once none of its emails is queued, however the last one went: sent, given up on, or removed meanwhile (a deleted
	// organization or account).
	if _, err := j.pool.Exec(ctx, `UPDATE agent_advisories a SET finished_at = now() WHERE finished_at IS NULL
		AND NOT EXISTS (SELECT 1 FROM agent_advisory_recipients r WHERE r.advisory_id = a.id)`); err != nil {
		return false, err
	}
	var r recipient
	var advisory uuid.UUID
	var attempts int
	err := j.pool.QueryRow(ctx, `UPDATE agent_advisory_recipients SET send_after = now() + $1::interval, attempts = attempts + 1
		WHERE (advisory_id, organization_id, user_id) = (SELECT advisory_id, organization_id, user_id FROM agent_advisory_recipients
			WHERE send_after <= now() ORDER BY send_after FOR UPDATE SKIP LOCKED LIMIT 1)
		RETURNING advisory_id, organization_id, user_id, attempts`, advisoryLease).Scan(&advisory, &r.org, &r.user, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var d AdvisoryDraft
	var to, orgName string
	if err := j.pool.QueryRow(ctx, `SELECT a.title, a.details, a.fixed_version, u.email, o.name
		FROM agent_advisories a, users u, organizations o WHERE a.id = $1 AND u.id = $2 AND o.id = $3`, advisory, r.user, r.org).
		Scan(&d.Title, &d.Details, &d.FixedVersion, &to, &orgName); err != nil {
		return false, err
	}
	outdated, err := outdatedAgents(ctx, j.pool, d.FixedVersion, &r.org)
	if err != nil {
		return false, err
	}
	sendErr := j.mail.Send(ctx, advisoryEmail(j.cfg.AppBaseURL, d, orgName, outdated[r.org], to))
	switch {
	case sendErr == nil:
		return true, j.done(ctx, advisory, r, "sent")
	case attempts >= j.cfg.MaxAttempts:
		j.log.WarnContext(ctx, "gave up on an agent security notice email", "advisory", advisory, "attempts", attempts, "error", sendErr)
		return true, j.done(ctx, advisory, r, "failed")
	default:
		_, err := j.pool.Exec(ctx, `UPDATE agent_advisory_recipients SET send_after = now() + $4::interval
			WHERE advisory_id = $1 AND organization_id = $2 AND user_id = $3`, advisory, r.org, r.user, j.cfg.Backoff(attempts))
		return true, err
	}
}

// done removes the email from the queue and counts it, finishing the notice when none is left.
func (j *AdvisoryJob) done(ctx context.Context, advisory uuid.UUID, r recipient, column string) error {
	return pgx.BeginFunc(ctx, j.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM agent_advisory_recipients WHERE advisory_id = $1 AND organization_id = $2 AND user_id = $3`,
			advisory, r.org, r.user); err != nil {
			return err
		}
		// column is "sent" or "failed", never request data.
		_, err := tx.Exec(ctx, `UPDATE agent_advisories SET `+column+` = `+column+` + 1,
			finished_at = CASE WHEN NOT EXISTS (SELECT 1 FROM agent_advisory_recipients WHERE advisory_id = $1) THEN now() END WHERE id = $1`, advisory)
		return err
	})
}
