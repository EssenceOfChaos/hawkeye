package imports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"hawkeye/internal/monitors"
)

// Actor is the person applying an import. Destinations, maintenance windows and status pages need the organization's owner, as they do
// everywhere else.
type Actor struct {
	ID    uuid.UUID
	Email string
	Owner bool
}

// ApplyInput is the person's answers, and the items they unticked.
type ApplyInput struct {
	Answers Answers  `json:"answers"`
	Leave   []string `json:"leave"`
}

// ImportTag is put on every imported monitor (and named after the source), so they can be found, paused or removed together.
func importTag(source string) string { return source }

// run is one apply in progress.
type run struct {
	s           *Service
	orgID       uuid.UUID
	actor       Actor
	p           Preview
	in          ApplyInput
	secrets     Secrets
	res         Result
	left        map[string]ResultItem // ref -> why it's left out
	created     map[string]uuid.UUID  // ref -> the HawkEye object it is now (made or found)
	tags        map[string]uuid.UUID  // lower-case tag name -> id
	tagsFull    bool
	routingTags map[string]uuid.UUID // destination ref -> its routing tag
}

// Apply creates what the preview describes, with the person's answers, through the normal services. Answers are checked before anything
// changes; then the import is claimed (so it applies once) and each object is made on its own, so one failure doesn't stop the rest.
func (s *Service) Apply(ctx context.Context, orgID uuid.UUID, actor Actor, id uuid.UUID, in ApplyInput) (Result, error) {
	st, err := s.Get(ctx, orgID, id)
	if err != nil {
		return Result{}, err
	}
	if st.AppliedAt != nil {
		return Result{}, ErrApplied
	}
	if err := CheckAnswers(st.Preview, in.Answers); err != nil {
		return Result{}, err
	}
	if err := CheckLeave(st.Preview, in.Leave); err != nil {
		return Result{}, err
	}
	sealed, err := s.claim(ctx, orgID, id)
	if err != nil {
		return Result{}, err
	}
	// The import is claimed and can't be applied again, so the work runs to the end even if the person closes the tab or the request times
	// out: the result is always stored and the credentials always cleared, and a later GET shows what was made.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), ApplyTimeout)
	defer cancel()
	sec, err := s.openSecrets(sealed, id)
	if err != nil {
		// Nothing is made without its credentials: the import ends here, saying how to start again, and the unreadable value is dropped.
		src, _ := SourceByID(st.Source)
		res := Result{Created: []ResultItem{}, Existing: []ResultItem{}, Skipped: []ResultItem{}, Failed: []ResultItem{},
			ToDo: []string{UnreadableText(src) + " Read your " + src.Name + " account again and apply the new preview."}}
		if _, uerr := s.pool.Exec(ctx, `UPDATE imports SET result = $2, secrets = NULL WHERE id = $1`, id, res); uerr != nil {
			return Result{}, uerr
		}
		return Result{}, fmt.Errorf("%w: %w", ErrSecretsUnreadable, err)
	}

	r := &run{s: s, orgID: orgID, actor: actor, p: st.Preview, in: in, secrets: sec,
		res:     Result{Created: []ResultItem{}, Existing: []ResultItem{}, Skipped: []ResultItem{}, Failed: []ResultItem{}, ToDo: []string{}},
		created: map[string]uuid.UUID{}, routingTags: map[string]uuid.UUID{}}
	r.decideLeft()
	err = r.loadTags(ctx)
	if err == nil {
		r.destinations(ctx)
		r.monitors(ctx)
		r.maintenance(ctx)
		r.statusPages(ctx)
	}
	if ferr := r.finish(ctx, id); err == nil {
		err = ferr
	}
	return r.res, err
}

// openSecrets opens the credentials sealed with a preview; a preview without any has none.
func (s *Service) openSecrets(sealed *string, id uuid.UUID) (Secrets, error) {
	sec := Secrets{}
	if sealed == nil {
		return sec, nil
	}
	raw, err := s.box.Open(*sealed, id.String())
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(raw), &sec); err != nil {
		return nil, err
	}
	return sec, nil
}

// ApplyTimeout bounds one apply once it is claimed: each destination sends a test message and each monitor checks its address, so a large
// account can take longer than a request.
const ApplyTimeout = 10 * time.Minute

// claim marks the import applied in one short transaction, so two applies of it can't both run, and returns its sealed secrets.
func (s *Service) claim(ctx context.Context, orgID, id uuid.UUID) (*string, error) {
	var sealed *string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var applied *time.Time
		var expires time.Time
		// A claim older than any apply runs, with no result, is one that stopped partway: it may be claimed again (see Get).
		err := tx.QueryRow(ctx, `SELECT CASE WHEN result IS NULL AND applied_at < now() - make_interval(secs => $3) THEN NULL ELSE applied_at END,
				expires_at, secrets
			FROM imports WHERE id = $1 AND organization_id = $2 AND preview IS NOT NULL FOR UPDATE`, id, orgID, ApplyTimeout.Seconds()).
			Scan(&applied, &expires, &sealed)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return ErrNotFound
		case err != nil:
			return err
		case applied != nil:
			return ErrApplied
		case !time.Now().Before(expires):
			return ErrExpired
		}
		_, err = tx.Exec(ctx, `UPDATE imports SET applied_at = now() WHERE id = $1`, id)
		return err
	})
	return sealed, err
}

// decideLeft works out which items are left out: those that can't move, those the person unticked, and those a question was answered "skip" for.
func (r *run) decideLeft() {
	r.left = map[string]ResultItem{}
	skip := map[string]Reason{}
	for _, q := range r.p.Questions {
		if r.in.Answers[q.ID] == OptionSkip {
			for _, ref := range q.About {
				skip[ref] = q.Reason
			}
		}
	}
	for _, it := range r.p.Items {
		ri := ResultItem{Ref: it.Ref, Kind: it.Kind, Name: it.Name}
		switch {
		case it.Outcome == OutcomeCantMove:
			if len(it.Changes) > 0 {
				ri.Reason, ri.Text = it.Changes[0].Reason, it.Changes[0].Text
			}
		case slices.Contains(r.in.Leave, it.Ref):
			ri.Text = "Left out."
		case skip[it.Ref] != "":
			ri.Reason, ri.Text = skip[it.Ref], "Left out."
		default:
			continue
		}
		r.left[it.Ref] = ri
	}
}

// slowed reports whether the person chose the usual interval for an item whose request changes data, instead of the faster one prepared.
func (r *run) slowed(ref string) bool {
	return slices.ContainsFunc(r.p.Questions, func(q Question) bool {
		return r.in.Answers[q.ID] == OptionSlow && slices.Contains(q.About, ref)
	})
}

// skipped reports an item as left out, if it is; the steps call it first.
func (r *run) skipped(it Item) bool {
	ri, ok := r.left[it.Ref]
	if ok {
		r.res.Skipped = append(r.res.Skipped, ri)
	}
	return ok
}

func (r *run) loadTags(ctx context.Context) error {
	r.tags = map[string]uuid.UUID{}
	list, err := r.s.deps.Monitors.ListTags(ctx, r.orgID)
	if err != nil {
		return err
	}
	for _, t := range list {
		r.tags[strings.ToLower(t.Name)] = t.ID
	}
	return nil
}

// tag finds or makes a tag by name. When the organization has no room for more, it says so once and returns false.
func (r *run) tag(ctx context.Context, name string) (uuid.UUID, bool) {
	if id, ok := r.tags[strings.ToLower(name)]; ok {
		return id, true
	}
	if r.tagsFull {
		return uuid.Nil, false
	}
	t, err := r.s.deps.Monitors.CreateTag(ctx, r.orgID, monitors.TagInput{Name: name})
	if errors.Is(err, monitors.ErrTagDuplicate) {
		if r.loadTags(ctx) == nil {
			if id, ok := r.tags[strings.ToLower(name)]; ok {
				return id, true
			}
		}
	}
	if err != nil {
		if errors.Is(err, monitors.ErrTooManyTags) {
			r.tagsFull = true
			r.res.ToDo = append(r.res.ToDo, fmt.Sprintf("Some tags weren't added: your organization has %d tags, HawkEye's most.",
				monitors.MaxTagsPerOrganization))
		}
		return uuid.Nil, false
	}
	r.tags[strings.ToLower(t.Name)] = t.ID
	return t.ID, true
}

// existing is the HawkEye object already imported from ref, if any.
func (r *run) existing(ctx context.Context, table, ref string) (uuid.UUID, bool) {
	q := fmt.Sprintf(`SELECT id FROM %s WHERE organization_id = $1 AND import_source = $2 AND import_source_id = $3`, table)
	if table == "monitors" {
		q += ` AND deleted_at IS NULL`
	}
	var id uuid.UUID
	if err := r.s.pool.QueryRow(ctx, q, r.orgID, r.p.Source, ref).Scan(&id); err != nil {
		return uuid.Nil, false
	}
	return id, true
}

var errAlreadyImported = errors.New("already imported")

// importTables are the tables markImported may write.
var importTables = []string{"monitors", "notification_settings", "maintenance_windows", "status_pages"}

// markImported records where an object came from. A unique index makes a second object from the same ref fail with errAlreadyImported.
func (r *run) markImported(ctx context.Context, table string, id uuid.UUID, ref string) error {
	if !slices.Contains(importTables, table) {
		return fmt.Errorf("imports: no import columns on %s", table)
	}
	_, err := r.s.pool.Exec(ctx, fmt.Sprintf(`UPDATE %s SET import_source = $3, import_source_id = $4 WHERE id = $1 AND organization_id = $2`, table),
		id, r.orgID, r.p.Source, ref)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return errAlreadyImported
	}
	return err
}

func (r *run) add(list *[]ResultItem, it Item, id *uuid.UUID, reason Reason, text string) {
	*list = append(*list, ResultItem{Ref: it.Ref, Kind: it.Kind, Name: it.Name, ID: id, Reason: reason, Text: text})
	if id != nil && list != &r.res.Failed {
		r.created[it.Ref] = *id
	}
}

// finish stores the result (without the webhook signing secrets), drops the credentials and counts the person's choices.
func (r *run) finish(ctx context.Context, id uuid.UUID) error {
	// Signing secrets go only to the response; what is stored is the result as read later, which says how to get a new one.
	stored := r.res.ForReading()
	gaps := CountGaps(r.p).WithChoices(r.p, r.in.Answers)
	_, err := r.s.pool.Exec(ctx, `UPDATE imports SET result = $2, secrets = NULL, gaps = $3 WHERE id = $1`, id, stored, gaps)
	if r.s.m != nil {
		for _, q := range r.p.Questions {
			choice := map[string]string{OptionMove: "moved", OptionSlow: "moved", OptionSkip: "left"}[r.in.Answers[q.ID]]
			if choice != "" {
				r.s.m.ImportGaps.WithLabelValues(r.p.Source, string(q.Reason), choice).Add(float64(len(q.About)))
			}
		}
		r.s.m.Imports.WithLabelValues(r.p.Source, "applied").Inc()
		if r.p.Savings != nil {
			r.s.m.Imports.WithLabelValues(r.p.Source, "applied_with_savings").Inc()
		}
	}
	return err
}
