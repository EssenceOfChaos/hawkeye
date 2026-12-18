package notifications_test

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hawkeye/internal/notifications"
	"hawkeye/internal/testutil"
)

func (e *env) emailTo(t *testing.T, addr string, tags ...uuid.UUID) {
	t.Helper()
	var id uuid.UUID
	scope := "all"
	if len(tags) > 0 {
		scope = "tags"
	}
	if err := e.pool.QueryRow(t.Context(), `INSERT INTO notification_settings (organization_id, channel, destination, verified_at, monitor_scope)
		VALUES ($1, 'email', $2, now(), $3) RETURNING id`, e.org, addr, scope).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, tag := range tags {
		if _, err := e.pool.Exec(t.Context(), `INSERT INTO notification_setting_tags (setting_id, tag_id) VALUES ($1, $2)`, id, tag); err != nil {
			t.Fatal(err)
		}
	}
}

// looseTag is a tag no monitor carries yet.
func (e *env) looseTag(t *testing.T, name string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(t.Context(), `INSERT INTO tags (organization_id, name) VALUES ($1, $2) RETURNING id`, e.org, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestLocationAlertsReachTheMonitorsDestinations(t *testing.T) {
	e := newEnv(t, 5)
	ctx := t.Context()
	var loc uuid.UUID
	if err := e.pool.QueryRow(ctx, `INSERT INTO private_locations (organization_id, name, agent_hostname) VALUES ($1, 'Office', 'ops-box') RETURNING id`,
		e.org).Scan(&loc); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE monitors SET private_location_ids = $2 WHERE id = $1`, e.monitor, []uuid.UUID{loc}); err != nil {
		t.Fatal(err)
	}
	intranet, other := e.tag(t, e.inc, "intranet"), e.looseTag(t, "other")
	e.emailTo(t, "ops@example.com")
	e.emailTo(t, "it@example.com", intranet)
	e.emailTo(t, "client@example.com", other) // routed to monitors the location doesn't serve

	rcv := newReceiver(t, 200)
	box := testutil.SecretBox()
	hook := uuid.New()
	sealed, _ := box.Seal("https://hooks.example.com/in/x", hook.String())
	secret := notifications.NewSigningSecret()
	sealedSecret, _ := box.Seal(secret, hook.String())
	if _, err := e.pool.Exec(ctx, `INSERT INTO notification_settings (id, organization_id, channel, destination, label, fingerprint, signing_secret, verified_at)
		VALUES ($1, $2, 'webhook', $3, 'hooks.example.com/…', $4, $5, now())`, hook, e.org, sealed, uuid.NewString(), sealedSecret); err != nil {
		t.Fatal(err)
	}

	started := time.Now().Add(-5 * time.Minute).UTC().Truncate(time.Second)
	var outage uuid.UUID
	if err := e.pool.QueryRow(ctx, `INSERT INTO private_location_outages (location_id, started_at) VALUES ($1, $2) RETURNING id`, loc, started).Scan(&outage); err != nil {
		t.Fatal(err)
	}
	enqueue := func(event string) int {
		t.Helper()
		var n int
		if err := pgx.BeginFunc(ctx, e.pool, func(tx pgx.Tx) (err error) {
			n, err = notifications.EnqueueLocation(ctx, tx, e.org, loc, outage, event)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	s := &scriptedSender{}
	d := dispatcher(e, s, notifications.DispatcherConfig{}).WithSecrets(box).WithHTTPClient(rcv.client())
	drain := func() {
		t.Helper()
		for {
			worked, err := d.ProcessOne(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if !worked {
				return
			}
		}
	}
	sent := func(from int) []string {
		var out []string
		for _, m := range s.sent[from:] {
			out = append(out, m.To+" "+m.Subject)
		}
		sort.Strings(out)
		return out
	}
	payload := func(i int) notifications.WebhookPayload {
		t.Helper()
		got := rcv.requests()
		if len(got) <= i {
			t.Fatalf("%d webhook requests", len(got))
		}
		var p notifications.WebhookPayload
		if err := json.Unmarshal(got[i].Body, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}

	// The agent went quiet because HawkEye refuses it as too old: the alerts say to update it.
	if _, err := e.pool.Exec(ctx, `UPDATE private_locations SET agent_version = '0.9.3', update_needed_since = now() WHERE id = $1`, loc); err != nil {
		t.Fatal(err)
	}
	if n := enqueue(notifications.EventLocationOffline); n != 3 {
		t.Fatalf("offline queued for %d destinations, want ops, it and the webhook", n)
	}
	if n := enqueue(notifications.EventLocationOffline); n != 0 {
		t.Fatalf("enqueued twice: %d", n)
	}
	drain()
	if got, want := sent(0), []string{"it@example.com HawkEye alert: private location Office is offline",
		"ops@example.com HawkEye alert: private location Office is offline"}; !equalStrings(got, want) {
		t.Fatalf("sent %v, want %v", got, want)
	}
	p := payload(0)
	if p.Event != "location_offline" || p.Monitor != nil || p.Location == nil || p.Location.ID != loc.String() || p.Location.Name != "Office" ||
		p.Location.Host != "ops-box" || p.Location.Monitors != 1 || !p.Location.LastSeen.Equal(started) || p.Location.BackAt != nil {
		t.Fatalf("%+v %+v", p, p.Location)
	}
	if !p.Location.UpdateNeeded || p.Location.Version != "0.9.3" || !strings.Contains(s.sent[0].Text, "runs version 0.9.3, older than HawkEye supports") {
		t.Fatalf("update needed: %+v\n%s", p.Location, s.sent[0].Text)
	}

	back := started.Add(4 * time.Minute)
	if _, err := e.pool.Exec(ctx, `UPDATE private_location_outages SET ended_at = $2 WHERE id = $1`, outage, back); err != nil {
		t.Fatal(err)
	}
	if n := enqueue(notifications.EventLocationOnline); n != 3 {
		t.Fatalf("online queued for %d", n)
	}
	drain()
	if got, want := sent(2), []string{"it@example.com HawkEye: private location Office is back online",
		"ops@example.com HawkEye: private location Office is back online"}; !equalStrings(got, want) {
		t.Fatalf("sent %v, want %v", got, want)
	}
	if p := payload(1); p.Event != "location_online" || p.Location == nil || p.Location.BackAt == nil || !p.Location.BackAt.Equal(back) {
		t.Fatalf("%+v %+v", p, p.Location)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
