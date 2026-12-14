package maintenance_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"hawkeye/internal/maintenance"
	"hawkeye/internal/plans"
	"hawkeye/internal/validation"
)

// state is what the monitor JSON shows about maintenance: when it ends, and whether "End maintenance" can end it.
func (e *env) state(t *testing.T, monitor uuid.UUID) (*time.Time, bool) {
	t.Helper()
	var until *time.Time
	var endable bool
	if err := e.pool.QueryRow(t.Context(), `SELECT monitor_maintenance_until(organization_id, id, now()), monitor_maintenance_endable(organization_id, id, now())
		FROM monitors WHERE id = $1`, monitor).Scan(&until, &endable); err != nil {
		t.Fatal(err)
	}
	return until, endable
}

func near(t *testing.T, got *time.Time, want time.Time, what string) {
	t.Helper()
	if got == nil || got.Sub(want).Abs() > 10*time.Second {
		t.Fatalf("%s: got %v, want about %v", what, got, want)
	}
}

func TestStartForMakesAOneMonitorWindowStartingNow(t *testing.T) {
	e := newEnv(t, "pro")
	w, err := e.svc.StartFor(t.Context(), e.org, e.mon, "Shop front", 30)
	if err != nil {
		t.Fatal(err)
	}
	if w.Name != "Shop front maintenance" || w.DurationMinutes != 30 || w.Repeat != maintenance.RepeatNone || w.AllMonitors ||
		len(w.MonitorIDs) != 1 || w.MonitorIDs[0] != e.mon || time.Since(w.StartsAt).Abs() > 5*time.Second || w.Status != maintenance.StatusActive {
		t.Fatalf("window: %+v", w)
	}
	if !e.inMaintenance(t, e.mon, time.Now()) {
		t.Fatal("the monitor is in maintenance")
	}
	if w, err := e.svc.StartFor(t.Context(), e.org, e.mon, strings.Repeat("é", 100), 15); err != nil || len([]rune(w.Name)) > 100 {
		t.Fatalf("a long name is shortened: %q %v", w.Name, err)
	}
	var ve *validation.Error
	if _, err := e.svc.StartFor(t.Context(), e.org, e.mon, "Shop front", 45); !errors.As(err, &ve) || ve.Fields["duration_minutes"] == "" {
		t.Fatalf("45 minutes isn't offered: %v", err)
	}
	free := newEnv(t, "free")
	var le *plans.LimitError
	if _, err := free.svc.StartFor(t.Context(), free.org, free.mon, "Site", 30); !errors.As(err, &le) || le.Kind != plans.LimitMaintenance {
		t.Fatalf("Free: %v", err)
	}
}

func TestEndForEndsOnlyThisMonitorsOwnWindows(t *testing.T) {
	e := newEnv(t, "pro")
	ctx := t.Context()
	other := e.monitor(t, e.org)
	quick, err := e.svc.StartFor(ctx, e.org, e.mon, "Site", 60)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, in := range []maintenance.Input{
		{Name: "Both", StartsAt: now.Add(-time.Minute), DurationMinutes: 60, MonitorIDs: []uuid.UUID{e.mon, other}},
		{Name: "Everything", StartsAt: now.Add(-time.Minute), DurationMinutes: 60, AllMonitors: true},
		{Name: "Nightly", StartsAt: now.Add(-time.Minute), DurationMinutes: 60, Repeat: maintenance.RepeatDaily, MonitorIDs: []uuid.UUID{e.mon}},
	} {
		if _, err := e.svc.Create(ctx, e.org, in); err != nil {
			t.Fatalf("%s: %v", in.Name, err)
		}
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO maintenance_windows (organization_id, kind, name, starts_at, duration_minutes, all_monitors)
		VALUES ($1, 'deploy', 'Deploy', now() - interval '1 minute', 15, false)`, e.org); err != nil {
		t.Fatal(err)
	}
	ended, err := e.svc.EndFor(ctx, e.org, e.mon)
	if err != nil || len(ended) != 1 || ended[0].ID != quick.ID {
		t.Fatalf("only the quick window ends: %+v %v", ended, err)
	}
	list, err := e.svc.List(ctx, e.org)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range list {
		if want := map[bool]string{true: maintenance.StatusEnded, false: maintenance.StatusActive}[w.ID == quick.ID]; w.Status != want {
			t.Errorf("%s: %s, want %s", w.Name, w.Status, want)
		}
		// The page shows when a window ended early, not only the length it was planned for.
		if ended := w.EndedAt != nil; ended != (w.ID == quick.ID) {
			t.Errorf("%s: ended_at %v", w.Name, w.EndedAt)
		} else if ended && time.Since(*w.EndedAt) > time.Minute {
			t.Errorf("%s ended at %v, not just now", w.Name, *w.EndedAt)
		}
	}
	if _, err := e.svc.EndFor(ctx, e.org, e.mon); !errors.Is(err, maintenance.ErrNothingToEnd) {
		t.Fatalf("nothing of its own left to end: %v", err)
	}
	if _, err := e.svc.EndFor(ctx, uuid.New(), e.mon); !errors.Is(err, maintenance.ErrNothingToEnd) {
		t.Fatalf("another organization: %v", err)
	}
}

func TestEndMaintenanceLeavesSharedWindows(t *testing.T) {
	e := newEnv(t, "pro")
	ctx := t.Context()
	if until, endable := e.state(t, e.mon); until != nil || endable {
		t.Fatalf("no maintenance: %v %v", until, endable)
	}
	if _, err := e.svc.StartFor(ctx, e.org, e.mon, "Site", 30); err != nil {
		t.Fatal(err)
	}
	until, endable := e.state(t, e.mon)
	near(t, until, time.Now().Add(30*time.Minute), "quick window")
	if !endable {
		t.Fatal("its own window can be ended")
	}
	if _, err := e.svc.Create(ctx, e.org, maintenance.Input{Name: "Everything", StartsAt: time.Now().Add(-time.Minute), DurationMinutes: 120, AllMonitors: true}); err != nil {
		t.Fatal(err)
	}
	until, _ = e.state(t, e.mon)
	near(t, until, time.Now().Add(119*time.Minute), "the later of the two")
	if _, err := e.svc.EndFor(ctx, e.org, e.mon); err != nil {
		t.Fatal(err)
	}
	until, endable = e.state(t, e.mon)
	near(t, until, time.Now().Add(119*time.Minute), "the shared window still runs")
	if endable || !e.inMaintenance(t, e.mon, time.Now()) {
		t.Fatalf("still in the shared window, which this monitor can't end: endable %v", endable)
	}
}

func TestMaintenanceUntilForRepeatingWindows(t *testing.T) {
	e := newEnv(t, "pro")
	start := time.Now().Add(-3*24*time.Hour - 10*time.Minute)
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO maintenance_windows (organization_id, name, starts_at, duration_minutes, repeat, all_monitors)
		VALUES ($1, 'Nightly', $2, 60, 'daily', true)`, e.org, start); err != nil {
		t.Fatal(err)
	}
	until, endable := e.state(t, e.mon)
	near(t, until, time.Now().Add(50*time.Minute), "today's occurrence")
	if endable {
		t.Fatal("a repeating window isn't ended from a monitor")
	}
}

// Ended one-off windows stay listed but don't use up the limit, so quick maintenance can be used any number of times.
func TestEndedWindowsDontCountTowardTheLimit(t *testing.T) {
	e := newEnv(t, "pro")
	ctx := t.Context()
	for range maintenance.MaxWindowsPerOrganization {
		if _, err := e.svc.StartFor(ctx, e.org, e.mon, "Site", 15); err != nil {
			t.Fatal(err)
		}
		if _, err := e.svc.EndFor(ctx, e.org, e.mon); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.svc.StartFor(ctx, e.org, e.mon, "Site", 15); err != nil {
		t.Fatalf("after %d ended windows: %v", maintenance.MaxWindowsPerOrganization, err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO maintenance_windows (organization_id, name, starts_at, duration_minutes, all_monitors)
		SELECT $1, 'Later', now() + interval '1 day', 60, true FROM generate_series(1, $2)`, e.org, maintenance.MaxWindowsPerOrganization); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.StartFor(ctx, e.org, e.mon, "Site", 15); !errors.Is(err, maintenance.ErrTooMany) {
		t.Fatalf("windows not over yet still count: %v", err)
	}
}
