package incidentanalysis_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"hawkeye/internal/incidentanalysis"
	"hawkeye/internal/validation"
)

// analyzed returns a finished analysis of a new outage, its requested_at, and a member of the organization to vote.
func (e *env) analyzed(t *testing.T) (inc uuid.UUID, requestedAt time.Time, user uuid.UUID) {
	t.Helper()
	inc = e.outage(t)
	e.runAll(t)
	a, err := incidentanalysis.Load(t.Context(), e.pool, inc)
	if err != nil || a == nil || a.Status != "done" {
		t.Fatalf("analysis %+v %v", a, err)
	}
	if err := e.pool.QueryRow(t.Context(), `INSERT INTO users (email, password_hash) VALUES ($1, 'x') RETURNING id`,
		uuid.NewString()+"@example.com").Scan(&user); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO organization_members (organization_id, user_id, role) VALUES ($1, $2, 'member')`, e.org, user); err != nil {
		t.Fatal(err)
	}
	return inc, a.RequestedAt, user
}

// rerun asks for a new analysis of inc, answered with cause, and returns the new run's requested_at.
func (e *env) rerun(t *testing.T, inc uuid.UUID, cause string) time.Time {
	t.Helper()
	time.Sleep(5 * time.Millisecond) // a new run has a later requested_at
	e.ai.cause = cause
	if err := incidentanalysis.Request(t.Context(), e.pool, e.org, inc); err != nil {
		t.Fatal(err)
	}
	e.runAll(t)
	a, err := incidentanalysis.Load(t.Context(), e.pool, inc)
	if err != nil || a.Status != "done" {
		t.Fatalf("rerun %+v %v", a, err)
	}
	return a.RequestedAt
}

func TestAVoteKeepsACopyOfWhatItJudged(t *testing.T) {
	e := newEnv(t, "pro", true)
	inc, at, user := e.analyzed(t)
	if err := incidentanalysis.SaveVote(t.Context(), e.pool, e.org, inc, user, at, incidentanalysis.Vote{Reason: "wrong_cause", Note: "x"}); err != nil {
		t.Fatal(err)
	}
	e.rerun(t, inc, "A different cause.")
	var cause string
	var facts []byte
	if err := e.pool.QueryRow(t.Context(), `SELECT likely_cause, facts FROM ai_analysis_feedback WHERE incident_id = $1 AND user_id = $2`, inc, user).
		Scan(&cause, &facts); err != nil {
		t.Fatal(err)
	}
	if cause != "The origin server is failing behind the proxy." {
		t.Fatalf("the vote's copy changed with the re-run: %q", cause)
	}
	if !strings.Contains(string(facts), `"failure_category"`) {
		t.Fatalf("facts not kept: %s", facts)
	}
}

func TestOneVotePerPersonPerRunAndChangeable(t *testing.T) {
	e := newEnv(t, "pro", true)
	inc, at, user := e.analyzed(t)
	if err := incidentanalysis.SaveVote(t.Context(), e.pool, e.org, inc, user, at, incidentanalysis.Vote{Reason: "too_vague", Note: "n"}); err != nil {
		t.Fatal(err)
	}
	if err := incidentanalysis.SaveVote(t.Context(), e.pool, e.org, inc, user, at, incidentanalysis.Vote{Helpful: true}); err != nil {
		t.Fatal(err)
	}
	var n int
	var helpful bool
	var reason, note *string
	var facts []byte
	if err := e.pool.QueryRow(t.Context(), `SELECT count(*) OVER (), helpful, reason, note, facts FROM ai_analysis_feedback WHERE incident_id = $1`, inc).
		Scan(&n, &helpful, &reason, &note, &facts); err != nil {
		t.Fatal(err)
	}
	if n != 1 || !helpful || reason != nil || note != nil || facts != nil {
		t.Fatalf("rows %d helpful %v reason %v note %v facts %s", n, helpful, reason, note, facts)
	}
	v, err := incidentanalysis.MyVote(t.Context(), e.pool, inc, user, at)
	if err != nil || v == nil || !v.Helpful {
		t.Fatalf("my vote %+v %v", v, err)
	}
}

func TestANewRunStartsWithNoVotes(t *testing.T) {
	e := newEnv(t, "pro", true)
	inc, at, user := e.analyzed(t)
	if err := incidentanalysis.SaveVote(t.Context(), e.pool, e.org, inc, user, at, incidentanalysis.Vote{Helpful: true}); err != nil {
		t.Fatal(err)
	}
	next := e.rerun(t, inc, "Another cause.")
	if v, err := incidentanalysis.MyVote(t.Context(), e.pool, inc, user, next); err != nil || v != nil {
		t.Fatalf("the new run has a vote: %+v %v", v, err)
	}
}

func TestAVoteForAnOldRunIsRefused(t *testing.T) {
	e := newEnv(t, "pro", true)
	inc, at, user := e.analyzed(t)
	e.rerun(t, inc, "Another cause.")
	err := incidentanalysis.SaveVote(t.Context(), e.pool, e.org, inc, user, at, incidentanalysis.Vote{Helpful: true})
	if !errors.Is(err, incidentanalysis.ErrAnalysisChanged) {
		t.Fatalf("got %v", err)
	}
}

func TestOnlyAFinishedAnalysisCanBeVotedOn(t *testing.T) {
	e := newEnv(t, "pro", true)
	inc, at, user := e.analyzed(t)
	if _, err := e.pool.Exec(t.Context(), `UPDATE incident_analyses SET status = 'pending' WHERE incident_id = $1`, inc); err != nil {
		t.Fatal(err)
	}
	if err := incidentanalysis.SaveVote(t.Context(), e.pool, e.org, inc, user, at, incidentanalysis.Vote{Helpful: true}); !errors.Is(err, incidentanalysis.ErrNotDone) {
		t.Fatalf("got %v", err)
	}
}

func TestBadReasonsAndLongNotesAreRefused(t *testing.T) {
	e := newEnv(t, "pro", true)
	inc, at, user := e.analyzed(t)
	for _, v := range []incidentanalysis.Vote{{Reason: "bad"}, {Reason: "other", Note: strings.Repeat("x", 281)}, {Helpful: true, Reason: "too_vague"}} {
		var ve *validation.Error
		if err := incidentanalysis.SaveVote(t.Context(), e.pool, e.org, inc, user, at, v); !errors.As(err, &ve) {
			t.Errorf("%+v: got %v", v, err)
		}
	}
}

func TestVotesGoWithTheOrganizationAndTheAccountButOutliveTheIncident(t *testing.T) {
	e := newEnv(t, "pro", true)
	inc, at, user := e.analyzed(t)
	if err := incidentanalysis.SaveVote(t.Context(), e.pool, e.org, inc, user, at, incidentanalysis.Vote{Helpful: true}); err != nil {
		t.Fatal(err)
	}
	count := func() int {
		var n int
		if err := e.pool.QueryRow(t.Context(), `SELECT count(*) FROM ai_analysis_feedback WHERE organization_id = $1`, e.org).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if _, err := e.pool.Exec(t.Context(), `DELETE FROM incidents WHERE id = $1`, inc); err != nil {
		t.Fatal(err)
	}
	if count() != 1 {
		t.Fatal("the vote went with its incident")
	}
	if _, err := e.pool.Exec(t.Context(), `DELETE FROM users WHERE id = $1`, user); err != nil {
		t.Fatal(err)
	}
	if count() != 0 {
		t.Fatal("the vote outlived its voter's account")
	}
	inc2, at2, user2 := e.analyzed(t)
	if err := incidentanalysis.SaveVote(t.Context(), e.pool, e.org, inc2, user2, at2, incidentanalysis.Vote{Helpful: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(t.Context(), `DELETE FROM organizations WHERE id = $1`, e.org); err != nil {
		t.Fatal(err)
	}
	if count() != 0 {
		t.Fatal("the vote outlived its organization")
	}
}

func TestNotHelpfulNeedsNoReason(t *testing.T) {
	e := newEnv(t, "pro", true)
	inc, at, user := e.analyzed(t)
	if err := incidentanalysis.SaveVote(t.Context(), e.pool, e.org, inc, user, at, incidentanalysis.Vote{}); err != nil {
		t.Fatalf("a plain No: %v", err)
	}
}
