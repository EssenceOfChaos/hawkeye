package privatelocations_test

import (
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"hawkeye/internal/audit"
	"hawkeye/internal/email"
	"hawkeye/internal/privatelocations"
	"hawkeye/internal/validation"
)

// ownedOrg makes an organization on plan with e.user as its owner (the expiry emails go to the owner).
func (e *env) ownedOrg(t *testing.T, plan string) (uuid.UUID, string) {
	t.Helper()
	org := e.org(t, plan)
	var addr string
	if err := e.pool.QueryRow(t.Context(), `INSERT INTO organization_members (organization_id, user_id, role) VALUES ($1, $2, 'owner')
		RETURNING (SELECT email FROM users WHERE id = $2)`, org, e.user).Scan(&addr); err != nil {
		t.Fatal(err)
	}
	return org, addr
}

func TestTheOwnerIsEmailedBeforeAndWhenAnAgentKeyExpires(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	org, owner := e.ownedOrg(t, "agency")
	loc, _ := e.create(t, org, "Office")
	start := time.Now()
	expires := start.Add(30 * 24 * time.Hour)
	key, _, err := e.svc.CreateKey(ctx, org, loc.ID, e.user, &expires)
	if err != nil {
		t.Fatal(err)
	}
	// A key that never expires (the first one) is never mentioned.
	mail := &email.Memory{}
	at := start
	job := privatelocations.NewKeyExpiryJob(e.pool, mail, slog.Default(), "http://app.test", time.Minute).WithClock(func() time.Time { return at }).
		WithAudit(audit.New(e.pool, slog.Default()))

	run := func(want int) {
		t.Helper()
		n, err := job.RunOnce(ctx)
		if err != nil || n != want {
			t.Fatalf("at %v: sent %d (%v), want %d", at, n, err, want)
		}
	}
	run(0)
	at = expires.Add(-6 * 24 * time.Hour)
	run(1)
	run(0) // once only
	at = expires.Add(time.Minute)
	run(1)
	run(0)

	msgs := mail.Messages()
	if len(msgs) != 2 || msgs[0].To != owner || !strings.Contains(msgs[0].Subject, "Office expires soon") ||
		!strings.Contains(msgs[1].Subject, "Office has expired") || !strings.Contains(msgs[1].Text, "http://app.test/private-locations") {
		t.Fatalf("emails: %+v", msgs)
	}
	if !strings.Contains(msgs[0].Text, key.Prefix) {
		t.Errorf("the warning doesn't name the key: %s", msgs[0].Text)
	}
	// The expiry, not the warning, is in the security log, once, as something HawkEye did.
	var n int
	var actor, prefix string
	if err := e.pool.QueryRow(ctx, `SELECT count(*), max(actor_type), max(details->>'prefix') FROM audit_events WHERE organization_id = $1 AND action = $2`,
		org, audit.AgentKeyExpired).Scan(&n, &actor, &prefix); err != nil || n != 1 || actor != "system" || prefix != key.Prefix {
		t.Fatalf("security log: %d %q %q (%v)", n, actor, prefix, err)
	}
}

func TestAKeysExpiryCanBeMovedOrCleared(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	org, _ := e.ownedOrg(t, "agency")
	loc, _ := e.create(t, org, "Office")
	soon := time.Now().Add(3 * 24 * time.Hour)
	key, _, err := e.svc.CreateKey(ctx, org, loc.ID, e.user, &soon)
	if err != nil {
		t.Fatal(err)
	}
	mail := &email.Memory{}
	at := time.Now().Add(-10 * 24 * time.Hour) // the key was made weeks before it expires, so it gets a warning
	if _, err := e.pool.Exec(ctx, `UPDATE private_location_keys SET created_at = $2 WHERE id = $1`, key.ID, at); err != nil {
		t.Fatal(err)
	}
	job := privatelocations.NewKeyExpiryJob(e.pool, mail, slog.Default(), "http://app.test", time.Minute)
	if n, _ := job.RunOnce(ctx); n != 1 {
		t.Fatalf("warning: %d", n)
	}

	// A new date starts the emails over.
	later := time.Now().Add(5 * 24 * time.Hour)
	if k, err := e.svc.SetKeyExpiry(ctx, org, loc.ID, key.ID, &later); err != nil || k.ExpiresAt == nil || !k.ExpiresAt.Equal(later.Truncate(time.Microsecond)) {
		t.Fatalf("move: %+v, %v", k, err)
	}
	if n, _ := job.RunOnce(ctx); n != 1 {
		t.Fatalf("warning for the new date: %d", n)
	}
	if k, err := e.svc.SetKeyExpiry(ctx, org, loc.ID, key.ID, nil); err != nil || k.ExpiresAt != nil {
		t.Fatalf("clear: %+v, %v", k, err)
	}
	if n, _ := job.RunOnce(ctx); n != 0 {
		t.Fatalf("a key that never expires was mentioned: %d", n)
	}

	past := time.Now().Add(-time.Minute)
	var bad *validation.Error
	if _, err := e.svc.SetKeyExpiry(ctx, org, loc.ID, key.ID, &past); !errors.As(err, &bad) {
		t.Fatalf("a date in the past: %v", err)
	}
	// An expired key stays expired: a new key is the way back.
	if _, err := e.pool.Exec(ctx, `UPDATE private_location_keys SET expires_at = now() - interval '1 minute' WHERE id = $1`, key.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SetKeyExpiry(ctx, org, loc.ID, key.ID, nil); !errors.As(err, &bad) {
		t.Fatalf("reviving an expired key: %v", err)
	}
	other := e.org(t, "agency")
	if _, err := e.svc.SetKeyExpiry(ctx, other, loc.ID, key.ID, nil); !errors.Is(err, privatelocations.ErrNotFound) {
		t.Fatalf("another organization: %v", err)
	}
}

func TestRenamingALocation(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	org := e.org(t, "agency")
	loc, _ := e.create(t, org, "Office")
	e.create(t, org, "Warehouse")
	if name, err := e.svc.Rename(ctx, org, loc.ID, "  Head office "); err != nil || name != "Head office" {
		t.Fatalf("rename: %q, %v", name, err)
	}
	var bad *validation.Error
	if _, err := e.svc.Rename(ctx, org, loc.ID, "Warehouse"); !errors.As(err, &bad) {
		t.Fatalf("a name in use: %v", err)
	}
	if _, err := e.svc.Rename(ctx, e.org(t, "agency"), loc.ID, "Mine"); !errors.Is(err, privatelocations.ErrNotFound) {
		t.Fatalf("another organization: %v", err)
	}
}

func TestANewAgentAddressIsInTheSecurityLog(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	svc := e.svc.WithAudit(audit.New(e.pool, slog.Default()))
	org := e.org(t, "agency")
	loc, _ := e.create(t, org, "Office")
	var a privatelocations.Agent
	a.LocationID, a.OrganizationID, a.Name = loc.ID, org, loc.Name
	if err := e.pool.QueryRow(ctx, `SELECT id FROM private_location_keys WHERE location_id = $1`, loc.ID).Scan(&a.KeyID); err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	for _, addr := range []string{"203.0.113.7", "203.0.113.7", "198.51.100.2", ""} {
		at = at.Add(time.Minute)
		if err := svc.Seen(ctx, a, privatelocations.Report{Address: addr, Hostname: "probe-1", Version: "1.0.0"}, at); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := e.pool.Query(ctx, `SELECT actor_type, details->>'address', COALESCE(details->>'previous', '') FROM audit_events
		WHERE organization_id = $1 AND action = $2 ORDER BY occurred_at, id`, org, audit.PrivateLocationNewAgent)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var actor, addr, prev string
		if err := rows.Scan(&actor, &addr, &prev); err != nil {
			t.Fatal(err)
		}
		got = append(got, actor+" "+addr+" "+prev)
	}
	want := []string{"system 203.0.113.7 ", "system 198.51.100.2 203.0.113.7"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("security log: %q, want %q", got, want)
	}
}
