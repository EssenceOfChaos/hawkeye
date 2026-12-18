package privatelocations_test

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"hawkeye/internal/email"
	"hawkeye/internal/privatelocations"
)

// agent is the location's agent as Authenticate gives it, for calling Seen.
func (e *env) agent(t *testing.T, org uuid.UUID, loc privatelocations.Location) privatelocations.Agent {
	t.Helper()
	a := privatelocations.Agent{LocationID: loc.ID, OrganizationID: org, Name: loc.Name}
	if err := e.pool.QueryRow(t.Context(), `SELECT id FROM private_location_keys WHERE location_id = $1`, loc.ID).Scan(&a.KeyID); err != nil {
		t.Fatal(err)
	}
	return a
}

type updateState struct {
	lastSeen, needed, notified *time.Time
	version                    string
}

func (e *env) updateState(t *testing.T, loc uuid.UUID) updateState {
	t.Helper()
	var s updateState
	if err := e.pool.QueryRow(t.Context(), `SELECT last_seen_at, update_needed_since, update_notified_at, COALESCE(agent_version, '')
		FROM private_locations WHERE id = $1`, loc).Scan(&s.lastSeen, &s.needed, &s.notified, &s.version); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAnAgentTooOldIsNotContactAndItsOwnerIsEmailedOnce(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	org, owner := e.ownedOrg(t, "pro")
	loc, _ := e.create(t, org, "Office")
	mon := e.monitor(t, org, loc.ID)
	e.destination(t, org, "ops@example.com")
	a := e.agent(t, org, loc)
	seen := func(version string, at time.Time) {
		t.Helper()
		if err := e.svc.Seen(ctx, a, privatelocations.Report{Version: version, Hostname: "probe-1"}, at); err != nil {
			t.Fatal(err)
		}
	}

	// A supported agent called in two minutes ago, then the host ran an old one (a restore from an old image, say).
	start := time.Now()
	seen("1.0.0", start.Add(-2*time.Minute))
	seen("0.9.3", start)
	s := e.updateState(t, loc.ID)
	if s.lastSeen == nil || !s.lastSeen.Equal(start.Add(-2*time.Minute).Truncate(time.Microsecond)) {
		t.Fatalf("a refused agent counted as contact: last seen %v", s.lastSeen)
	}
	if s.needed == nil || !s.needed.Equal(start.Truncate(time.Microsecond)) || s.notified != nil || s.version != "0.9.3" {
		t.Fatalf("after a too-old call: %+v", s)
	}
	// Its later calls keep the time the update was first needed.
	seen("0.9.3", start.Add(time.Minute))
	if s := e.updateState(t, loc.ID); !s.needed.Equal(start.Truncate(time.Microsecond)) {
		t.Fatalf("update needed since moved to %v", s.needed)
	}

	// It goes offline once, through the usual sweep, and stays offline while the old agent keeps calling: no flapping.
	if st := e.sweep(t); st.WentOffline != 1 {
		t.Fatalf("sweep: %+v, want the location offline", st)
	}
	seen("0.9.3", time.Now())
	if st := e.sweep(t); st.WentOffline != 0 || st.CameBack != 0 {
		t.Fatalf("second sweep: %+v", st)
	}
	if got, want := e.alerts(t, loc.ID), []string{"location_offline ops@example.com pending"}; !equal(got, want) {
		t.Fatalf("alerts %v, want %v", got, want)
	}
	list, err := e.svc.List(ctx, org)
	if err != nil || len(list) != 1 || list[0].UpdateNeededSince == nil || list[0].MinAgentVersion != privatelocations.MinAgentVersion {
		t.Fatalf("list: %+v (%v)", list, err)
	}

	// The owner hears once, after the grace period.
	mail := &email.Memory{}
	at := start.Add(5 * time.Minute)
	job := privatelocations.NewUpdateNoticeJob(e.pool, mail, slog.Default(), "http://app.test", time.Minute).WithClock(func() time.Time { return at })
	run := func(want int) {
		t.Helper()
		if n, err := job.RunOnce(ctx); err != nil || n != want {
			t.Fatalf("at %v: sent %d (%v), want %d", at, n, err, want)
		}
	}
	run(0)
	at = start.Add(privatelocations.UpdateNoticeGrace + time.Second)
	run(1)
	run(0)
	msgs := mail.Messages()
	if len(msgs) != 1 || msgs[0].To != owner || !strings.Contains(msgs[0].Subject, "Office needs an update") ||
		!strings.Contains(msgs[0].Text, "0.9.3") || !strings.Contains(msgs[0].Text, privatelocations.MinAgentVersion+" or later") ||
		!strings.Contains(msgs[0].Text, "http://app.test/private-locations") {
		t.Fatalf("emails: %+v", msgs)
	}

	// An updated agent clears it, and the location comes back.
	seen("1.0.0", time.Now())
	if s := e.updateState(t, loc.ID); s.needed != nil || s.notified != nil {
		t.Fatalf("after updating: %+v", s)
	}
	if st := e.sweep(t); st.CameBack != 1 {
		t.Fatalf("sweep after updating: %+v", st)
	}
	if e.locationsOffline(t, mon) {
		t.Fatal("monitor still shows its location offline")
	}

	// Falling behind again is a new episode, with a new email.
	again := time.Now()
	seen("0.8.0", again)
	at = again.Add(privatelocations.UpdateNoticeGrace + time.Second)
	run(1)
	if len(mail.Messages()) != 2 {
		t.Fatalf("second episode: %d emails", len(mail.Messages()))
	}
}

func TestNoUpdateNoticeForADeletedLocation(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	org, _ := e.ownedOrg(t, "pro")
	loc, _ := e.create(t, org, "Office")
	start := time.Now()
	if err := e.svc.Seen(ctx, e.agent(t, org, loc), privatelocations.Report{Version: "0.9.0"}, start); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE private_locations SET deleted_at = now() WHERE id = $1`, loc.ID); err != nil {
		t.Fatal(err)
	}
	mail := &email.Memory{}
	job := privatelocations.NewUpdateNoticeJob(e.pool, mail, slog.Default(), "http://app.test", time.Minute).
		WithClock(func() time.Time { return start.Add(time.Hour) })
	if n, err := job.RunOnce(ctx); err != nil || n != 0 {
		t.Fatalf("sent %d (%v) for a deleted location", n, err)
	}
}
