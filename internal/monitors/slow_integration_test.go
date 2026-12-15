package monitors_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"hawkeye/internal/monitors"
	"hawkeye/internal/validation"
)

func ptr[T any](v T) *T { return &v }

func TestSlowResponseSettingsAreValidated(t *testing.T) {
	svc, _, org := setup(t, "pro", "active")
	m, err := svc.Create(t.Context(), org, newIn("Site"))
	if err != nil || m.SlowThresholdMs != nil || m.SlowChecks != monitors.DefaultSlowChecks || m.SlowSince != nil {
		t.Fatalf("off by default, three checks when turned on: %+v %v", m, err)
	}
	in := newIn("Slow")
	in.SlowThresholdMs, in.SlowChecks = ptr(1500), ptr(5)
	if m, err := svc.Create(t.Context(), org, in); err != nil || *m.SlowThresholdMs != 1500 || m.SlowChecks != 5 {
		t.Fatalf("%+v %v", m, err)
	}
	for name, c := range map[string]struct {
		threshold, checks, timeout *int
		field                      string
	}{
		"too low":             {ptr(50), nil, nil, "slow_threshold_ms"},
		"not under timeout":   {ptr(10000), nil, nil, "slow_threshold_ms"}, // the default timeout is 10 s
		"under short timeout": {ptr(3000), nil, ptr(3), "slow_threshold_ms"},
		"one check":           {ptr(1000), ptr(1), nil, "slow_checks"},
		"too many checks":     {ptr(1000), ptr(11), nil, "slow_checks"},
	} {
		in := newIn(name)
		in.SlowThresholdMs, in.SlowChecks, in.TimeoutSeconds = c.threshold, c.checks, c.timeout
		_, err := svc.Create(t.Context(), org, in)
		var verr *validation.Error
		if !errors.As(err, &verr) || verr.Fields[c.field] == "" {
			t.Errorf("%s: want an error on %s, got %v", name, c.field, err)
		}
	}
}

func TestChangingTheThresholdQuietlyClosesASlowdown(t *testing.T) {
	svc, pool, org := setup(t, "pro", "active")
	in := newIn("Site")
	in.SlowThresholdMs = ptr(1000)
	m, _ := svc.Create(t.Context(), org, in)
	pool.Exec(t.Context(), `UPDATE monitors SET slow_streak = 2 WHERE id = $1`, m.ID)
	pool.Exec(t.Context(), `INSERT INTO slowdowns (monitor_id, started_at, threshold_ms, peak_ms) VALUES ($1, now(), 1000, 2500)`, m.ID)
	if got, _ := svc.Get(t.Context(), org, m.ID); got.SlowSince == nil {
		t.Fatal("slow_since shows an open slowdown")
	}

	// Renaming the monitor changes nothing about its speed.
	if got, err := svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{Name: ptr("Shop")}); err != nil || got.SlowSince == nil {
		t.Fatalf("%+v %v", got.SlowSince, err)
	}
	// A new threshold starts over, without a "back to normal" alert.
	var up monitors.UpdateInput
	if err := json.Unmarshal([]byte(`{"slow_threshold_ms": 3000}`), &up); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Update(t.Context(), org, m.ID, up)
	if err != nil || got.SlowSince != nil || *got.SlowThresholdMs != 3000 {
		t.Fatalf("%+v %v", got, err)
	}
	var streak, open, alerts int
	pool.QueryRow(t.Context(), `SELECT slow_streak FROM monitors WHERE id = $1`, m.ID).Scan(&streak)
	pool.QueryRow(t.Context(), `SELECT count(*) FROM slowdowns WHERE status = 'open'`).Scan(&open)
	pool.QueryRow(t.Context(), `SELECT count(*) FROM notification_deliveries`).Scan(&alerts)
	if streak != 0 || open != 0 || alerts != 0 {
		t.Fatalf("streak=%d open=%d alerts=%d", streak, open, alerts)
	}
	// null turns the alerts off.
	json.Unmarshal([]byte(`{"slow_threshold_ms": null}`), &up)
	if got, err := svc.Update(t.Context(), org, m.ID, up); err != nil || got.SlowThresholdMs != nil {
		t.Fatalf("%+v %v", got.SlowThresholdMs, err)
	}
}

// A "slower than usual" slowdown closed quietly by a settings change must not leave its baseline frozen: nothing would unfreeze it.
func TestChangingTheSettingsUnfreezesTheBaseline(t *testing.T) {
	svc, pool, org := setup(t, "pro", "active")
	m, _ := svc.Create(t.Context(), org, newIn("Site"))
	pool.Exec(t.Context(), `UPDATE monitors SET slow_usual = true, slow_checks = 5 WHERE id = $1`, m.ID)
	if _, err := pool.Exec(t.Context(), `INSERT INTO monitor_baselines (monitor_id, status, computed_at, fingerprint, checks, p50_ms, p90_ms, limit_ms)
		VALUES ($1, 'frozen', now(), 'x', 1000, array_fill(180, ARRAY[24]), array_fill(420, ARRAY[24]), array_fill(630, ARRAY[24]))`, m.ID); err != nil {
		t.Fatal(err)
	}
	pool.Exec(t.Context(), `INSERT INTO slowdowns (monitor_id, started_at, threshold_ms, peak_ms, kind, usual_p50_ms, usual_p90_ms)
		VALUES ($1, now(), 630, 2500, 'usual', 180, 420)`, m.ID)
	var up monitors.UpdateInput
	if err := json.Unmarshal([]byte(`{"slow_checks": 6}`), &up); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(t.Context(), org, m.ID, up); err != nil {
		t.Fatal(err)
	}
	var status string
	var due bool
	var open, alerts, ended int
	pool.QueryRow(t.Context(), `SELECT status, computed_at = 'epoch' FROM monitor_baselines WHERE monitor_id = $1`, m.ID).Scan(&status, &due)
	pool.QueryRow(t.Context(), `SELECT count(*) FILTER (WHERE status = 'open'), count(*) FILTER (WHERE ended_reason IS NOT NULL) FROM slowdowns`).Scan(&open, &ended)
	pool.QueryRow(t.Context(), `SELECT count(*) FROM notification_deliveries`).Scan(&alerts)
	if status != "ready" || !due || open != 0 || ended != 0 || alerts != 0 {
		t.Fatalf("baseline %s due %v, open %d, ended with a reason %d, alerts %d", status, due, open, ended, alerts)
	}
}

func TestSlowerThanUsualIsAMode(t *testing.T) {
	svc, _, org := setup(t, "pro", "active")
	in := newIn("Site")
	in.SlowUsual = ptr(true)
	m, err := svc.Create(t.Context(), org, in)
	if err != nil || !m.SlowUsual || m.SlowChecks != 5 || m.SlowThresholdMs != nil {
		t.Fatalf("five checks by default in this mode: %+v %v", m, err)
	}
	in = newIn("Three")
	in.SlowUsual, in.SlowChecks = ptr(true), ptr(3)
	if m, err := svc.Create(t.Context(), org, in); err != nil || m.SlowChecks != 3 {
		t.Fatalf("%+v %v", m, err)
	}
	flow, err := svc.Create(t.Context(), org, monitors.CreateInput{Type: monitors.TypeWorkflow, Name: "Flow", SlowUsual: ptr(true),
		Steps: []monitors.StepInput{{Name: "Home", Method: "GET", URL: "https://api.example.com/"}}})
	if err != nil || !flow.SlowUsual || flow.SlowChecks != 5 {
		t.Fatalf("workflows take it too: %+v %v", flow, err)
	}
	if got, err := svc.Get(t.Context(), org, m.ID); err != nil || !got.SlowUsual {
		t.Fatalf("read back: %+v %v", got, err)
	}
	if c, err := svc.Clone(t.Context(), org, m.ID); err != nil || !c.SlowUsual || c.SlowChecks != 5 {
		t.Fatalf("a copy keeps the mode: %+v %v", c, err)
	}
}

func TestBothModesAreRefusedWithChooseOne(t *testing.T) {
	svc, _, org := setup(t, "pro", "active")
	in := newIn("Both")
	in.SlowUsual, in.SlowThresholdMs = ptr(true), ptr(1500)
	_, err := svc.Create(t.Context(), org, in)
	var verr *validation.Error
	if !errors.As(err, &verr) || !strings.Contains(verr.Fields["slow_usual"], "choose one") {
		t.Fatalf("create with both: %v", err)
	}

	in = newIn("Threshold")
	in.SlowThresholdMs = ptr(1500)
	m, err := svc.Create(t.Context(), org, in)
	if err != nil || m.SlowChecks != 3 {
		t.Fatalf("%+v %v", m, err)
	}
	var up monitors.UpdateInput
	json.Unmarshal([]byte(`{"slow_usual": true}`), &up)
	_, err = svc.Update(t.Context(), org, m.ID, up)
	if !errors.As(err, &verr) || !strings.Contains(verr.Fields["slow_usual"], "choose one") {
		t.Fatalf("turning it on beside a threshold: %v", err)
	}
	up = monitors.UpdateInput{}
	json.Unmarshal([]byte(`{"slow_usual": true, "slow_threshold_ms": null}`), &up)
	got, err := svc.Update(t.Context(), org, m.ID, up)
	if err != nil || !got.SlowUsual || got.SlowThresholdMs != nil || got.SlowChecks != 5 {
		t.Fatalf("switching modes: %+v %v", got, err)
	}
	// And back: a threshold brings back its own default, unless slow_checks is sent.
	up = monitors.UpdateInput{}
	json.Unmarshal([]byte(`{"slow_usual": false, "slow_threshold_ms": 1500}`), &up)
	if got, err := svc.Update(t.Context(), org, m.ID, up); err != nil || got.SlowUsual || got.SlowChecks != 3 {
		t.Fatalf("back to a threshold: %+v %v", got, err)
	}
	up = monitors.UpdateInput{}
	json.Unmarshal([]byte(`{"slow_usual": true, "slow_threshold_ms": null, "slow_checks": 4}`), &up)
	if got, err := svc.Update(t.Context(), org, m.ID, up); err != nil || got.SlowChecks != 4 {
		t.Fatalf("a value sent wins: %+v %v", got, err)
	}
}

func TestSlowerThanUsualIsNotForDNSOrHeartbeats(t *testing.T) {
	svc, _, org := setup(t, "pro", "active")
	for name, c := range map[string]struct {
		in   monitors.CreateInput
		want string
	}{
		"dns":       {monitors.CreateInput{Type: monitors.TypeDNS, Name: "DNS", URL: "example.com", SlowUsual: ptr(true)}, "is not used by DNS monitors"},
		"heartbeat": {monitors.CreateInput{Type: monitors.TypeHeartbeat, Name: "Backup", CheckIntervalSeconds: ptr(3600), SlowUsual: ptr(true)}, "not used"},
	} {
		_, err := svc.Create(t.Context(), org, c.in)
		var verr *validation.Error
		if !errors.As(err, &verr) || !strings.Contains(verr.Fields["slow_usual"], c.want) {
			t.Errorf("%s: want %q on slow_usual, got %v", name, c.want, err)
		}
	}
}

func TestSwitchingModesStartsOver(t *testing.T) {
	svc, pool, org := setup(t, "pro", "active")
	in := newIn("Site")
	in.SlowUsual = ptr(true)
	m, err := svc.Create(t.Context(), org, in)
	if err != nil {
		t.Fatal(err)
	}
	frozenAndSlow := func() {
		t.Helper()
		if _, err := pool.Exec(t.Context(), `INSERT INTO monitor_baselines (monitor_id, status, computed_at, fingerprint, checks, p50_ms, p90_ms, limit_ms)
			VALUES ($1, 'frozen', now(), 'x', 1000, array_fill(180, ARRAY[24]), array_fill(420, ARRAY[24]), array_fill(630, ARRAY[24]))
			ON CONFLICT (monitor_id) DO UPDATE SET status = 'frozen'`, m.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(t.Context(), `INSERT INTO slowdowns (monitor_id, started_at, threshold_ms, peak_ms, kind, usual_p50_ms, usual_p90_ms)
			VALUES ($1, now(), 630, 2500, 'usual', 180, 420)`, m.ID); err != nil {
			t.Fatal(err)
		}
	}
	check := func(step string) {
		t.Helper()
		var status string
		var open, alerts int
		pool.QueryRow(t.Context(), `SELECT status FROM monitor_baselines WHERE monitor_id = $1`, m.ID).Scan(&status)
		pool.QueryRow(t.Context(), `SELECT count(*) FROM slowdowns WHERE status = 'open'`).Scan(&open)
		pool.QueryRow(t.Context(), `SELECT count(*) FROM notification_deliveries`).Scan(&alerts)
		if status != "ready" || open != 0 || alerts != 0 {
			t.Fatalf("%s: baseline %s, open %d, alerts %d", step, status, open, alerts)
		}
	}

	frozenAndSlow()
	var up monitors.UpdateInput
	json.Unmarshal([]byte(`{"slow_usual": false}`), &up)
	if got, err := svc.Update(t.Context(), org, m.ID, up); err != nil || got.SlowUsual || got.SlowSince != nil {
		t.Fatalf("usual -> off: %+v %v", got, err)
	}
	check("usual -> off")

	up = monitors.UpdateInput{}
	json.Unmarshal([]byte(`{"slow_threshold_ms": 1500}`), &up)
	if _, err := svc.Update(t.Context(), org, m.ID, up); err != nil {
		t.Fatal(err)
	}
	frozenAndSlow()
	up = monitors.UpdateInput{}
	json.Unmarshal([]byte(`{"slow_usual": true, "slow_threshold_ms": null}`), &up)
	if got, err := svc.Update(t.Context(), org, m.ID, up); err != nil || !got.SlowUsual || got.SlowSince != nil {
		t.Fatalf("threshold -> usual: %+v %v", got, err)
	}
	check("threshold -> usual")
}

func TestGetCarriesTheUsualResponse(t *testing.T) {
	svc, pool, org := setup(t, "pro", "active")
	m, _ := svc.Create(t.Context(), org, newIn("New"))
	if got, err := svc.Get(t.Context(), org, m.ID); err != nil || got.UsualResponse == nil || got.UsualResponse.Status != "learning" ||
		got.UsualResponse.DaysLeft == nil || *got.UsualResponse.DaysLeft != 3 {
		t.Fatalf("a new website monitor is learning: %+v %v", got.UsualResponse, err)
	}

	known, _ := svc.Create(t.Context(), org, newIn("Known"))
	if _, err := pool.Exec(t.Context(), `INSERT INTO monitor_baselines (monitor_id, status, computed_at, fingerprint, checks, p50_ms, p90_ms, limit_ms)
		VALUES ($1, 'ready', now(), 'x', 9000, array_fill(180, ARRAY[24]), array_fill(420, ARRAY[24]), array_fill(630, ARRAY[24]))`, known.ID); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(t.Context(), org, known.ID)
	if u := got.UsualResponse; err != nil || u == nil || u.Status != "ready" || u.DaysLeft != nil || u.P50Ms == nil || *u.P50Ms != 180 ||
		*u.P90Ms != 420 || *u.LimitMs != 630 || len(u.P50ByHour) != 24 || len(u.P90ByHour) != 24 {
		t.Fatalf("a ready baseline: %+v %v", u, err)
	}

	dns, err := svc.Create(t.Context(), org, monitors.CreateInput{Type: monitors.TypeDNS, Name: "DNS", URL: "example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := svc.Get(t.Context(), org, dns.ID); err != nil || got.UsualResponse != nil {
		t.Fatalf("DNS monitors have no usual response: %+v %v", got.UsualResponse, err)
	}
}

// A baseline needs 500 checks within the plan's history window (at most 14 days): a monitor checked less often could never learn, and would
// show a countdown that never ends.
func TestSlowerThanUsualNeedsChecksOftenEnoughToLearn(t *testing.T) {
	svc, _, org := setup(t, "pro", "active")
	in := newIn("Hourly")
	in.SlowUsual, in.CheckIntervalSeconds = ptr(true), ptr(3600)
	_, err := svc.Create(t.Context(), org, in)
	var verr *validation.Error
	if !errors.As(err, &verr) || !strings.Contains(verr.Fields["slow_usual"], "at least every 40 minutes") {
		t.Fatalf("hourly: %v", err)
	}
	in.CheckIntervalSeconds = ptr(1800)
	m, err := svc.Create(t.Context(), org, in)
	if err != nil {
		t.Fatalf("every 30 minutes learns within 14 days: %v", err)
	}
	var up monitors.UpdateInput
	json.Unmarshal([]byte(`{"check_interval_seconds": 7200}`), &up)
	if _, err := svc.Update(t.Context(), org, m.ID, up); !errors.As(err, &verr) || verr.Fields["slow_usual"] == "" {
		t.Fatalf("slowing the checks down past it: %v", err)
	}

	free, _, freeOrg := setup(t, "free", "active")
	in = newIn("Free")
	in.SlowUsual, in.CheckIntervalSeconds = ptr(true), ptr(1800)
	if _, err := free.Create(t.Context(), freeOrg, in); !errors.As(err, &verr) || !strings.Contains(verr.Fields["slow_usual"], "at least every 20 minutes") {
		t.Fatalf("Free keeps 7 days: %v", err)
	}
}
