package incidentanalysis

import (
	"context"
	"errors"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hawkeye/internal/validation"
)

// Feedback on analyses (docs/plan-admin-and-ai-feedback.md): members say whether an analysis helped, and why not when it didn't. HawkEye's staff
// read the totals and the misses on the staff page to decide what to adjust.

// Vote is one member's answer about one analysis run.
type Vote struct {
	Helpful bool      `json:"helpful"`
	Reason  string    `json:"reason,omitempty"` // only for not helpful, optional: one of Reasons
	Note    string    `json:"note,omitempty"`   // only for not helpful, optional, at most MaxNoteLength characters
	At      time.Time `json:"at"`
}

// Reasons are the answers to "What was wrong?".
var Reasons = []string{"wrong_cause", "too_vague", "nothing_new", "other"}

// MaxNoteLength is the longest note, in characters.
const MaxNoteLength = 280

var (
	// ErrAnalysisChanged means the analysis was asked for again since the person saw it: the vote would land on one they didn't read.
	ErrAnalysisChanged = errors.New("the analysis changed")
	// ErrNotDone means the analysis isn't finished (or failed): there is nothing to judge.
	ErrNotDone = errors.New("the analysis isn't finished")
)

// SaveVote records userID's vote on the run of incidentID's analysis asked for at requestedAt, replacing their earlier vote on that run. It keeps a
// copy of the result judged, and for a "not helpful" vote the facts the run sent, because asking again overwrites the analysis. The caller has
// checked that the incident is orgID's and that userID is a member.
func SaveVote(ctx context.Context, q Querier, orgID, incidentID, userID uuid.UUID, requestedAt time.Time, v Vote) error {
	if v.Helpful && (v.Reason != "" || v.Note != "") {
		return validation.New("reason", "is only for an analysis that didn't help")
	}
	if v.Reason != "" && !slices.Contains(Reasons, v.Reason) {
		return validation.New("reason", "must be one of wrong_cause, too_vague, nothing_new or other")
	}
	if utf8.RuneCountInString(v.Note) > MaxNoteLength {
		return validation.New("note", "must be at most 280 characters")
	}
	var status string
	var current time.Time
	err := q.QueryRow(ctx, `SELECT status, requested_at FROM incident_analyses WHERE incident_id = $1 AND organization_id = $2`, incidentID, orgID).
		Scan(&status, &current)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotDone
	}
	if err != nil {
		return err
	}
	if !current.Equal(requestedAt) {
		return ErrAnalysisChanged
	}
	if status != "done" {
		return ErrNotDone
	}
	// The run's result is copied in the same statement, and only while it is still this run: a re-run racing with the vote can't mix the two.
	tag, err := q.Exec(ctx, `INSERT INTO ai_analysis_feedback (incident_id, organization_id, user_id, requested_at, helpful, reason, note,
			category, confidence, likely_cause, evidence, next_step, model, facts)
		SELECT a.incident_id, a.organization_id, $3, a.requested_at, $5, NULLIF($6, ''), NULLIF($7, ''),
			a.category, a.confidence, a.likely_cause, a.evidence, a.next_step, a.model, CASE WHEN $5 THEN NULL ELSE a.facts END
		FROM incident_analyses a WHERE a.incident_id = $1 AND a.organization_id = $2 AND a.requested_at = $4 AND a.status = 'done'
		ON CONFLICT (incident_id, requested_at, user_id) DO UPDATE SET helpful = EXCLUDED.helpful, reason = EXCLUDED.reason, note = EXCLUDED.note,
			facts = EXCLUDED.facts, updated_at = now()`,
		incidentID, orgID, userID, requestedAt, v.Helpful, v.Reason, v.Note)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrAnalysisChanged
	}
	return nil
}

// MyVote returns userID's vote on the run of incidentID's analysis asked for at requestedAt, or nil when they haven't voted on it.
func MyVote(ctx context.Context, q Querier, incidentID, userID uuid.UUID, requestedAt time.Time) (*Vote, error) {
	var v Vote
	var reason, note *string
	err := q.QueryRow(ctx, `SELECT helpful, reason, note, updated_at FROM ai_analysis_feedback
		WHERE incident_id = $1 AND user_id = $2 AND requested_at = $3`, incidentID, userID, requestedAt).Scan(&v.Helpful, &reason, &note, &v.At)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if reason != nil {
		v.Reason = *reason
	}
	if note != nil {
		v.Note = *note
	}
	return &v, nil
}
