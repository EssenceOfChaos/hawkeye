package privatelocations_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/auth"
	"hawkeye/internal/plans"
	"hawkeye/internal/privatelocations"
	"hawkeye/internal/testutil"
	"hawkeye/internal/validation"
)

type env struct {
	pool *pgxpool.Pool
	svc  *privatelocations.Service
	user uuid.UUID
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := testutil.NewPool(t)
	var user uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO users (email, password_hash) VALUES ($1, 'x') RETURNING id`,
		uuid.NewString()+"@example.com").Scan(&user); err != nil {
		t.Fatal(err)
	}
	return &env{pool: pool, svc: privatelocations.NewService(pool, plans.NewService("http://app.test")), user: user}
}

func (e *env) org(t *testing.T, plan string) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(t.Context(), `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO subscriptions (organization_id, plan_id, status) SELECT $1, id, 'active' FROM plans WHERE code = $2`,
		id, plan); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *env) create(t *testing.T, org uuid.UUID, name string) (privatelocations.Location, string) {
	t.Helper()
	loc, key, err := e.svc.Create(t.Context(), org, e.user, name)
	if err != nil {
		t.Fatal(err)
	}
	return loc, key
}

func TestLocationsFollowThePlan(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()

	free := e.org(t, "free")
	var limit *plans.LimitError
	if _, _, err := e.svc.Create(ctx, free, e.user, "Office"); !errors.As(err, &limit) || limit.Kind != plans.LimitPrivateLocs {
		t.Fatalf("free plan: %v, want a private locations limit", err)
	}

	pro := e.org(t, "pro")
	e.create(t, pro, "Office")
	if _, _, err := e.svc.Create(ctx, pro, e.user, "Second"); !errors.As(err, &limit) || limit.Limit != 1 {
		t.Fatalf("second on pro: %v, want the limit of 1", err)
	}

	agency := e.org(t, "agency")
	for i := range 5 {
		e.create(t, agency, "Site "+string(rune('A'+i)))
	}
	if _, _, err := e.svc.Create(ctx, agency, e.user, "Sixth"); !errors.As(err, &limit) || limit.Limit != 5 {
		t.Fatalf("sixth on agency: %v, want the limit of 5", err)
	}
}

func TestADeletedLocationFreesItsPlaceAndName(t *testing.T) {
	e := newEnv(t)
	org := e.org(t, "pro")
	loc, _ := e.create(t, org, "Office")
	if err := e.svc.Delete(t.Context(), org, loc.ID); err != nil {
		t.Fatal(err)
	}
	e.create(t, org, "office") // the same name, any case, and the one place the plan allows
	list, err := e.svc.List(t.Context(), org)
	if err != nil || len(list) != 1 || list[0].Name != "office" {
		t.Fatalf("list = %+v, %v", list, err)
	}
}

func TestNamesAreCheckedAndUnique(t *testing.T) {
	e := newEnv(t)
	org := e.org(t, "agency")
	e.create(t, org, "  Office  ")
	cases := map[string]string{"": "required", strings.Repeat("x", 61): "at most", "a\nb": "control", "OFFICE": "already used"}
	for name, want := range cases {
		_, _, err := e.svc.Create(t.Context(), org, e.user, name)
		var ve *validation.Error
		if !errors.As(err, &ve) || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want a name error containing %q", name, err, want)
		}
	}
	list, _ := e.svc.List(t.Context(), org)
	if len(list) != 1 || list[0].Name != "Office" {
		t.Fatalf("list = %+v", list)
	}
}

func TestTheKeyIsShownOnceAndStoredHashed(t *testing.T) {
	e := newEnv(t)
	org := e.org(t, "pro")
	loc, key := e.create(t, org, "Office")
	if !privatelocations.LooksLikeKey(key) || len(key) < 40 {
		t.Fatalf("key %q", key)
	}
	var hash []byte
	var prefix string
	if err := e.pool.QueryRow(t.Context(), `SELECT key_hash, prefix FROM private_location_keys WHERE location_id = $1`, loc.ID).Scan(&hash, &prefix); err != nil {
		t.Fatal(err)
	}
	if string(hash) != string(auth.HashToken(key)) || !strings.HasPrefix(key, prefix) || len(prefix) >= len(key)/2 {
		t.Fatalf("stored %x with prefix %q", hash, prefix)
	}
	keys, err := e.svc.Keys(t.Context(), org, loc.ID)
	if err != nil || len(keys) != 1 || keys[0].Prefix != prefix || keys[0].ExpiresAt != nil {
		t.Fatalf("keys = %+v, %v", keys, err)
	}
}

func TestAuthenticate(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	org := e.org(t, "agency")
	loc, key := e.create(t, org, "Office")

	a, err := e.svc.Authenticate(ctx, key, privatelocations.Report{Version: "1.0.0", Hostname: "probe-1", Address: "203.0.113.7", Capabilities: []string{"http", "dns"}})
	if err != nil || a.LocationID != loc.ID || a.OrganizationID != org || a.Region() != "pl:"+loc.ID.String() {
		t.Fatalf("agent = %+v, %v", a, err)
	}
	if id, ok := privatelocations.FromRegion(a.Region()); !ok || id != loc.ID {
		t.Fatalf("FromRegion(%q) = %v, %v", a.Region(), id, ok)
	}
	list, _ := e.svc.List(ctx, org)
	if l := list[0]; l.LastSeenAt == nil || l.AgentVersion != "1.0.0" || l.Hostname != "probe-1" || l.Address != "203.0.113.7" || len(l.Capabilities) != 2 {
		t.Fatalf("location after a request: %+v", l)
	}

	for _, bad := range []string{"", "hk_" + key[4:], key + "x", "hka_" + strings.Repeat("a", 300)} {
		if _, err := e.svc.Authenticate(ctx, bad, privatelocations.Report{}); !errors.Is(err, privatelocations.ErrInvalid) {
			t.Errorf("%q: %v, want ErrInvalid", bad, err)
		}
	}

	// An expired key says so, so the agent can tell the customer what to do.
	soon := time.Now().Add(time.Hour)
	k2, raw2, err := e.svc.CreateKey(ctx, org, loc.ID, e.user, &soon)
	if err != nil {
		t.Fatal(err)
	}
	later := e.svc.WithClock(func() time.Time { return time.Now().Add(2 * time.Hour) })
	if _, err := later.Authenticate(ctx, raw2, privatelocations.Report{}); !errors.Is(err, privatelocations.ErrExpired) {
		t.Fatalf("expired key: %v", err)
	}
	e.svc.WithClock(time.Now)

	// A revoked key stops at once; the other key keeps working.
	if err := e.svc.RevokeKey(ctx, org, loc.ID, k2.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Authenticate(ctx, raw2, privatelocations.Report{}); !errors.Is(err, privatelocations.ErrInvalid) {
		t.Fatalf("revoked key: %v", err)
	}
	if _, err := e.svc.Authenticate(ctx, key, privatelocations.Report{}); err != nil {
		t.Fatalf("the other key: %v", err)
	}

	// Deleting the location ends every key.
	if err := e.svc.Delete(ctx, org, loc.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Authenticate(ctx, key, privatelocations.Report{}); !errors.Is(err, privatelocations.ErrInvalid) {
		t.Fatalf("deleted location: %v", err)
	}
}

func TestAtMostTwoLiveKeys(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	org := e.org(t, "pro")
	loc, _ := e.create(t, org, "Office")
	second, _, err := e.svc.CreateKey(ctx, org, loc.ID, e.user, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.CreateKey(ctx, org, loc.ID, e.user, nil); !errors.Is(err, privatelocations.ErrTooManyKeys) {
		t.Fatalf("third key: %v", err)
	}
	if err := e.svc.RevokeKey(ctx, org, loc.ID, second.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.RevokeKey(ctx, org, loc.ID, second.ID); !errors.Is(err, privatelocations.ErrNotFound) {
		t.Fatalf("revoking twice: %v", err)
	}
	if _, _, err := e.svc.CreateKey(ctx, org, loc.ID, e.user, nil); err != nil {
		t.Fatalf("after revoking one: %v", err)
	}
	past := time.Now().Add(-time.Minute)
	if _, _, err := e.svc.CreateKey(ctx, org, loc.ID, e.user, &past); err == nil {
		t.Fatal("a key that has already expired was created")
	}
}

func TestAnotherOrganizationCannotTouchALocation(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	org, other := e.org(t, "pro"), e.org(t, "pro")
	loc, _ := e.create(t, org, "Office")
	keys, _ := e.svc.Keys(ctx, org, loc.ID)
	if _, err := e.svc.Keys(ctx, other, loc.ID); !errors.Is(err, privatelocations.ErrNotFound) {
		t.Errorf("Keys: %v", err)
	}
	if _, _, err := e.svc.CreateKey(ctx, other, loc.ID, e.user, nil); !errors.Is(err, privatelocations.ErrNotFound) {
		t.Errorf("CreateKey: %v", err)
	}
	if err := e.svc.RevokeKey(ctx, other, loc.ID, keys[0].ID); !errors.Is(err, privatelocations.ErrNotFound) {
		t.Errorf("RevokeKey: %v", err)
	}
	if err := e.svc.Delete(ctx, other, loc.ID); !errors.Is(err, privatelocations.ErrNotFound) {
		t.Errorf("Delete: %v", err)
	}
	if list, _ := e.svc.List(ctx, other); len(list) != 0 {
		t.Errorf("List: %+v", list)
	}
}

func TestALocationInUseIsNotDeleted(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	org := e.org(t, "pro")
	loc, _ := e.create(t, org, "Office")
	var mon uuid.UUID
	if err := e.pool.QueryRow(ctx, `INSERT INTO monitors (organization_id, name, url, check_interval_seconds, private_location_ids)
		VALUES ($1, 'Intranet', 'https://intranet.example', 300, ARRAY[$2::uuid]) RETURNING id`, org, loc.ID).Scan(&mon); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Delete(ctx, org, loc.ID); !errors.Is(err, privatelocations.ErrInUse) {
		t.Fatalf("delete in use: %v", err)
	}
	if names, err := e.svc.MonitorsUsing(ctx, org, loc.ID); err != nil || len(names) != 1 || names[0] != "Intranet" {
		t.Fatalf("MonitorsUsing = %v, %v", names, err)
	}

	// Once no monitor uses it, it goes, and so do its queued jobs.
	e.pool.Exec(ctx, `UPDATE monitors SET private_location_ids = '{}' WHERE id = $1`, mon)
	if _, err := e.pool.Exec(ctx, `INSERT INTO check_jobs (monitor_id, region) VALUES ($1, $2)`, mon, privatelocations.Region(loc.ID)); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Delete(ctx, org, loc.ID); err != nil {
		t.Fatal(err)
	}
	var jobs int
	e.pool.QueryRow(ctx, `SELECT count(*) FROM check_jobs WHERE region = $1`, privatelocations.Region(loc.ID)).Scan(&jobs)
	if jobs != 0 {
		t.Fatalf("%d jobs left for the deleted location", jobs)
	}
}

func TestWhatTheAgentReportsIsBounded(t *testing.T) {
	e := newEnv(t)
	org := e.org(t, "pro")
	loc, key := e.create(t, org, "Office")
	caps := make([]string, 30)
	for i := range caps {
		caps[i] = "http"
	}
	caps[0] = strings.Repeat("x", 41)
	_, err := e.svc.Authenticate(t.Context(), key, privatelocations.Report{Version: strings.Repeat("9", 100), Hostname: "a\x00b\x1bc" + strings.Repeat("é", 200),
		Address: strings.Repeat("1", 100), Capabilities: caps})
	if err != nil {
		t.Fatal(err)
	}
	var version, host, addr string
	var stored []string
	e.pool.QueryRow(t.Context(), `SELECT agent_version, agent_hostname, agent_addr, capabilities FROM private_locations WHERE id = $1`, loc.ID).
		Scan(&version, &host, &addr, &stored)
	if len(version) != 40 || len(addr) != 64 || len(stored) != 20 || stored[0] != "http" {
		t.Fatalf("version %d bytes, address %d bytes, %d capabilities (%q first)", len(version), len(addr), len(stored), stored[0])
	}
	if !strings.HasPrefix(host, "abc") || len(host) > 255 || !strings.HasSuffix(host, "é") {
		t.Fatalf("hostname %q (%d bytes)", host, len(host))
	}
}
