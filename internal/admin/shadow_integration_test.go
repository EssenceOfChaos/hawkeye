package admin_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"hawkeye/internal/admin"
)

// shadowMonitor adds a monitor named "Acme Billing" with a ready baseline and n shadow slowdowns, each `minutes` long, the last of them open
// when open is true.
func (f fixture) shadowMonitor(t *testing.T, n, minutes int, open bool) uuid.UUID {
	t.Helper()
	var mon uuid.UUID
	if err := f.pool.QueryRow(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds) VALUES ($1, 'Acme Billing', 'https://secret.example.com', 60)
		RETURNING id`, f.org).Scan(&mon); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO monitor_baselines (monitor_id, status, computed_at, fingerprint, checks, p50_ms, p90_ms, limit_ms)
		VALUES ($1, 'ready', now(), 'fp', 5000, array_fill(100, ARRAY[24]), array_fill(300, ARRAY[24]), array_fill(500, ARRAY[24]))`, mon); err != nil {
		t.Fatal(err)
	}
	for i := range n {
		last := open && i == n-1
		if _, err := f.pool.Exec(t.Context(), `INSERT INTO slowdown_shadows (monitor_id, started_at, resolved_at, status, ended_reason, limit_ms, usual_p50_ms, usual_p90_ms, peak_ms)
			SELECT $1, s, CASE WHEN $3 THEN NULL ELSE s + make_interval(mins => $2) END, CASE WHEN $3 THEN 'open' ELSE 'resolved' END,
				CASE WHEN $3 THEN NULL ELSE 'recovered' END, 500, 100, 300, 900
			FROM (SELECT now() - make_interval(days => $4, mins => $2) AS s) x`, mon, minutes, last, i); err != nil {
			t.Fatal(err)
		}
	}
	return mon
}

func TestShadowSlowdownsAreSummedUpAgainstTheReleaseBar(t *testing.T) {
	f := setup(t)
	if _, err := f.pool.Exec(t.Context(), `UPDATE slowdown_shadow_state SET last_id = 0, started_at = now() - interval '10 days'`); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		f.shadowMonitor(t, 0, 0, false) // quiet
	}
	noisy := f.shadowMonitor(t, 4, 5, false) // 4 in 10 days: 12 a month
	f.shadowMonitor(t, 1, 45, true)          // 1 in 10 days: 3 a month, still open
	// An outage on the noisy monitor while its last shadow slowdown was open.
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO incidents (monitor_id, started_at) VALUES ($1, now() - interval '2 minutes')`, noisy); err != nil {
		t.Fatal(err)
	}

	o, err := admin.Load(t.Context(), f.pool)
	if err != nil {
		t.Fatal(err)
	}
	s := o.Shadow
	if s.Since == nil || s.Days < 9.9 || s.Days > 10.1 {
		t.Fatalf("since %v, %f days", s.Since, s.Days)
	}
	if s.Opened != 5 || s.Open != 1 || s.LastedHalfHour != 1 || s.WithOutage != 1 || s.NewNormal != 0 {
		t.Fatalf("%+v", s)
	}
	// 3 of the 5 monitors with a baseline would get fewer than 2 a month.
	if s.Monitors != 5 || s.UnderTwoAMonth == nil || *s.UnderTwoAMonth != 0.6 {
		t.Fatalf("monitors %d, under two a month %v", s.Monitors, s.UnderTwoAMonth)
	}
	if s.Baselines["ready"] != 5 {
		t.Fatalf("baselines %+v", s.Baselines)
	}
	if len(s.Top) != 2 || s.Top[0].Count != 4 || s.Top[0].Kind != "http" || s.Top[0].Org != f.org.String()[:8] {
		t.Fatalf("top %+v", s.Top)
	}
	raw, _ := json.Marshal(o)
	for _, secret := range []string{"Acme Billing", "secret.example.com", f.org.String(), noisy.String()} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("the overview carries %q", secret)
		}
	}
}

func TestShadowModeNotStarted(t *testing.T) {
	f := setup(t)
	o, err := admin.Load(t.Context(), f.pool)
	if err != nil {
		t.Fatal(err)
	}
	if o.Shadow.Since != nil || o.Shadow.UnderTwoAMonth != nil || o.Shadow.Top == nil {
		t.Fatalf("%+v", o.Shadow)
	}
}
