package httpapi_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// A client link through the API: the address is shown once and only its hash is kept; edits, replacing and revoking; only the owner changes
// links; another organization never sees them; the plan's limit; deleting the tag ends the link; and the security log.
func TestClientLinksOverHTTP(t *testing.T) {
	e, owner, org := teamEnv(t) // Agency
	ctx := t.Context()
	tag := owner.call("POST", "/api/v1/tags", map[string]any{"name": "Acme"}).Body["tag"].(map[string]any)["id"].(string)
	mon := owner.call("POST", "/api/v1/monitors", monitorBody("Acme shop")).Body["monitor"].(map[string]any)["id"].(string)
	owner.call("POST", "/api/v1/monitors/bulk", map[string]any{"monitor_ids": []string{mon}, "action": "add_tags", "tag_ids": []string{tag}})

	r := owner.call("POST", "/api/v1/client-links", map[string]any{"name": "  Acme   Corp ", "tag_id": tag})
	if r.Status != 201 {
		t.Fatalf("create: %d %v", r.Status, r.Body)
	}
	link := r.Body["client_link"].(map[string]any)
	addr := r.Body["url"].(string)
	token := strings.TrimPrefix(addr, "http://app.test/client#")
	if len(token) != 22 || link["name"] != "Acme Corp" || link["tag_name"] != "Acme" || link["monitors"] != float64(1) ||
		link["token_hint"] != token[:6] || link["show_causes"] != false || link["show_reports"] != true || link["expires_at"] != nil ||
		link["created_by"] != "owner@example.com" {
		t.Fatalf("created: %s %v", addr, link)
	}
	id := link["id"].(string)

	// Only the hash is stored, and the address is never returned again.
	var stored []byte
	if err := e.pool.QueryRow(ctx, `SELECT token_hash FROM client_links WHERE id = $1`, id).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256([]byte(token)); !bytes.Equal(stored, sum[:]) {
		t.Fatal("the stored hash isn't the token's SHA-256")
	}
	var plain int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM client_links WHERE row_to_json(client_links)::text LIKE '%' || $1 || '%'`, token).Scan(&plain); err != nil || plain != 0 {
		t.Fatalf("the token is stored in the clear: %d %v", plain, err)
	}
	for _, path := range []string{"/api/v1/client-links", "/api/v1/client-links/" + id} {
		got := owner.call("GET", path, nil)
		raw, _ := json.Marshal(got.Body)
		if got.Status != 200 || strings.Contains(string(raw), token) || strings.Contains(string(raw), `"url"`) {
			t.Fatalf("GET %s shows the address: %d %s", path, got.Status, raw)
		}
	}
	// The tags list says how many links use each tag, so deleting one can warn first.
	if tg := owner.call("GET", "/api/v1/tags", nil).Body["tags"].([]any)[0].(map[string]any); tg["client_links"] != float64(1) {
		t.Fatalf("tag: %v", tg)
	}
	if l := owner.call("GET", "/api/v1/client-links", nil); l.Body["limit"] != float64(50) {
		t.Fatalf("Agency's limit: %v", l.Body)
	}

	// Edits: the name, the switches and the expiry; an expiry in the past is refused, and null removes it.
	later := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	u := owner.call("PATCH", "/api/v1/client-links/"+id, map[string]any{"name": "Acme", "show_causes": true, "show_reports": false, "expires_at": later})
	if ul := u.Body["client_link"].(map[string]any); u.Status != 200 || ul["name"] != "Acme" || ul["show_causes"] != true || ul["show_reports"] != false || ul["expires_at"] == nil {
		t.Fatalf("edit: %d %v", u.Status, u.Body)
	}
	if past := owner.call("PATCH", "/api/v1/client-links/"+id, map[string]any{"expires_at": "2020-01-01T00:00:00Z"}); past.Status != 400 || errCode(past) != "VALIDATION_ERROR" {
		t.Fatalf("an expiry in the past: %d %v", past.Status, past.Body)
	}
	if clr := owner.call("PATCH", "/api/v1/client-links/"+id, map[string]any{"expires_at": nil}); clr.Body["client_link"].(map[string]any)["expires_at"] != nil {
		t.Fatalf("clearing the expiry: %v", clr.Body)
	}
	for _, bad := range []map[string]any{{"name": "", "tag_id": tag}, {"name": "x", "tag_id": "00000000-0000-0000-0000-000000000000"}} {
		if b := owner.call("POST", "/api/v1/client-links", bad); b.Status != 400 {
			t.Fatalf("%v: %d %v", bad, b.Status, b.Body)
		}
	}

	// Replacing gives a new address; the stored hash changes with it.
	rp := owner.call("POST", "/api/v1/client-links/"+id+"/replace", nil)
	newToken := strings.TrimPrefix(rp.Body["url"].(string), "http://app.test/client#")
	if rp.Status != 200 || newToken == token || rp.Body["client_link"].(map[string]any)["replaced_at"] == nil {
		t.Fatalf("replace: %d %v", rp.Status, rp.Body)
	}
	if err := e.pool.QueryRow(ctx, `SELECT token_hash FROM client_links WHERE id = $1`, id).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256([]byte(newToken)); !bytes.Equal(stored, sum[:]) {
		t.Fatal("replacing didn't store the new address's hash")
	}

	// A member can read the list but change nothing.
	member, _ := e.join(t, "member@example.com", e.invite(t, owner, org, "member@example.com"))
	if l := member.callIn(org, "GET", "/api/v1/client-links", nil); l.Status != 200 || len(l.Body["client_links"].([]any)) != 1 {
		t.Fatalf("member list: %d %v", l.Status, l.Body)
	}
	for _, call := range [][2]string{{"POST", "/api/v1/client-links"}, {"PATCH", "/api/v1/client-links/" + id}, {"POST", "/api/v1/client-links/" + id + "/replace"},
		{"DELETE", "/api/v1/client-links/" + id}} {
		if r := member.callIn(org, call[0], call[1], map[string]any{"name": "x", "tag_id": tag}); r.Status != 403 {
			t.Fatalf("member %s %s: %d %v", call[0], call[1], r.Status, r.Body)
		}
	}

	// Another organization neither sees the link nor can use its own link on this organization's tag.
	other, _ := e.register(t, "other@example.com")
	if g := other.call("GET", "/api/v1/client-links/"+id, nil); g.Status != 404 {
		t.Fatalf("another organization's link: %d", g.Status)
	}
	if c := other.call("POST", "/api/v1/client-links", map[string]any{"name": "x", "tag_id": tag}); c.Status != 403 && c.Status != 400 {
		t.Fatalf("another organization's tag: %d %v", c.Status, c.Body)
	}
	// Free has no client links.
	if c := other.call("POST", "/api/v1/client-links", map[string]any{"name": "x", "tag_id": tag}); c.Status != 403 || errCode(c) != "PLAN_LIMIT_REACHED" {
		t.Fatalf("Free: %d %v", c.Status, c.Body)
	}

	// Deleting the tag ends the link; revoking deletes another.
	tag2 := owner.call("POST", "/api/v1/tags", map[string]any{"name": "Globex"}).Body["tag"].(map[string]any)["id"].(string)
	id2 := owner.call("POST", "/api/v1/client-links", map[string]any{"name": "Globex", "tag_id": tag2}).Body["client_link"].(map[string]any)["id"].(string)
	if d := owner.call("DELETE", "/api/v1/tags/"+tag2, nil); d.Status != 204 {
		t.Fatalf("delete tag: %d", d.Status)
	}
	if g := owner.call("GET", "/api/v1/client-links/"+id2, nil); g.Status != 404 {
		t.Fatalf("a link whose tag was deleted: %d", g.Status)
	}
	if d := owner.call("DELETE", "/api/v1/client-links/"+id, nil); d.Status != 204 {
		t.Fatalf("revoke: %d", d.Status)
	}
	if g := owner.call("GET", "/api/v1/client-links/"+id, nil); g.Status != 404 {
		t.Fatalf("a revoked link: %d", g.Status)
	}

	got := actions(logOf(t, owner, "/api/v1/security-log"))
	for _, want := range []string{"client_link.created", "client_link.changed", "client_link.replaced", "client_link.revoked"} {
		if !slices.Contains(got, want) {
			t.Errorf("the security log has no %s: %v", want, got)
		}
	}
}

// Pro includes three links; the fourth is refused, and after a downgrade existing links can still be edited.
func TestClientLinkPlanLimits(t *testing.T) {
	e := newEnv(t, 1000)
	owner, org := e.register(t, "pro@example.com")
	e.setOrgPlan(t, org, "pro")
	tag := owner.call("POST", "/api/v1/tags", map[string]any{"name": "Acme"}).Body["tag"].(map[string]any)["id"].(string)
	var first string
	for i := range 3 {
		r := owner.call("POST", "/api/v1/client-links", map[string]any{"name": "Client", "tag_id": tag})
		if r.Status != 201 {
			t.Fatalf("link %d: %d %v", i+1, r.Status, r.Body)
		}
		if first == "" {
			first = r.Body["client_link"].(map[string]any)["id"].(string)
		}
	}
	if r := owner.call("POST", "/api/v1/client-links", map[string]any{"name": "Client", "tag_id": tag}); r.Status != 403 || errCode(r) != "PLAN_LIMIT_REACHED" {
		t.Fatalf("the fourth on Pro: %d %v", r.Status, r.Body)
	}
	e.setOrgPlan(t, org, "free")
	if r := owner.call("PATCH", "/api/v1/client-links/"+first, map[string]any{"name": "Renamed"}); r.Status != 200 {
		t.Fatalf("editing after a downgrade: %d %v", r.Status, r.Body)
	}
}

// publicGet requests a client link's public address as a visitor would: no session, no cookies.
func (e *env) publicGet(t *testing.T, path string) (int, http.Header, string) {
	t.Helper()
	res, err := http.Get(e.srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, res.Header, string(b)
}

// The public page: only the tag's monitors, no addresses or error text, the privacy headers, causes only when the link allows them, reports for
// the link's monitors only, and an address that stops working at once when it is replaced, revoked or expired.
func TestClientLinkPublicPage(t *testing.T) {
	e, owner, _ := teamEnv(t) // Agency: reports, 365 days of history
	ctx := t.Context()
	tag := owner.call("POST", "/api/v1/tags", map[string]any{"name": "Acme"}).Body["tag"].(map[string]any)["id"].(string)
	shop := owner.call("POST", "/api/v1/monitors", map[string]any{"name": "Acme shop", "url": "https://secret-acme-shop.example.com/"}).Body["monitor"].(map[string]any)["id"].(string)
	other := owner.call("POST", "/api/v1/monitors", map[string]any{"name": "Globex site", "url": "https://secret-globex.example.com/"}).Body["monitor"].(map[string]any)["id"].(string)
	owner.call("POST", "/api/v1/monitors/bulk", map[string]any{"monitor_ids": []string{shop}, "action": "add_tags", "tag_ids": []string{tag}})
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := e.pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range []string{shop, other} {
		exec(`INSERT INTO check_results (monitor_id, checked_at, finished_at, success, response_time_ms)
			SELECT $1, now() - make_interval(hours => g), now() - make_interval(hours => g), true, 240 FROM generate_series(1, 48) g`, m)
		exec(`INSERT INTO incidents (monitor_id, started_at, resolved_at, status, cause_category, summary)
			VALUES ($1, now() - interval '3 hours', now() - interval '2 hours', 'resolved', 'http_status', 'Received HTTP 503 from https://secret-acme-shop.example.com/')`, m)
	}

	r := owner.call("POST", "/api/v1/client-links", map[string]any{"name": "Acme Corp", "tag_id": tag})
	token := strings.TrimPrefix(r.Body["url"].(string), "http://app.test/client#")
	id := r.Body["client_link"].(map[string]any)["id"].(string)

	code, h, body := e.publicGet(t, "/api/v1/public/client?token="+token)
	if code != 200 {
		t.Fatalf("page: %d %s", code, body)
	}
	if h.Get("Cache-Control") != "private, no-store" || h.Get("Referrer-Policy") != "no-referrer" || h.Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Fatalf("headers: %v", h)
	}
	for _, secret := range []string{"secret-", "Globex", "example.com", "Received HTTP"} {
		if strings.Contains(body, secret) {
			t.Errorf("the page shows %q: %s", secret, body)
		}
	}
	var page struct {
		ClientLink struct {
			Name, Organization string
			PoweredBy          bool `json:"powered_by"`
			Monitors           []struct {
				ID, Name, Kind, State string
				Uptime                map[string]*float64
				AvgMs                 *int `json:"avg_ms"`
				Days                  []struct{ Status string }
			}
			Incidents []struct{ Monitor, Cause string }
			Reports   []string
		} `json:"client_link"`
	}
	if err := json.Unmarshal([]byte(body), &page); err != nil {
		t.Fatal(err)
	}
	p := page.ClientLink
	if p.Name != "Acme Corp" || p.PoweredBy || len(p.Monitors) != 1 || p.Monitors[0].Name != "Acme shop" || p.Monitors[0].Kind != "website" ||
		len(p.Monitors[0].Uptime) != 4 || p.Monitors[0].Uptime["24h"] == nil || *p.Monitors[0].Uptime["24h"] != 100 || p.Monitors[0].AvgMs == nil ||
		*p.Monitors[0].AvgMs != 240 || len(p.Monitors[0].Days) != 90 {
		t.Fatalf("page: %+v", p)
	}
	if len(p.Incidents) != 1 || p.Incidents[0].Monitor != "Acme shop" || p.Incidents[0].Cause != "" || len(p.Reports) != 3 {
		t.Fatalf("incidents and reports: %+v", p)
	}
	var viewed *time.Time
	if err := e.pool.QueryRow(ctx, `SELECT last_viewed_at FROM client_links WHERE id = $1`, id).Scan(&viewed); err != nil || viewed == nil {
		t.Fatalf("last viewed: %v %v", viewed, err)
	}

	// Causes appear as soon as the link allows them (the cache is cleared), in fixed words.
	owner.call("PATCH", "/api/v1/client-links/"+id, map[string]any{"show_causes": true})
	if _, _, body = e.publicGet(t, "/api/v1/public/client?token="+token); !strings.Contains(body, `"cause":"Server error (503)"`) || strings.Contains(body, "secret-") {
		t.Fatalf("causes: %s", body)
	}

	// Reports: only the link's monitors and the months offered.
	if code, h, _ := e.publicGet(t, "/api/v1/public/client/reports/"+shop+"/"+p.Reports[0]+"?token="+token); code != 200 || h.Get("Content-Type") != "application/pdf" {
		t.Fatalf("report: %d %v", code, h)
	}
	for _, path := range []string{"/reports/" + other + "/" + p.Reports[0], "/reports/" + shop + "/2020-01", "/reports/" + shop + "/nonsense", "/reports/x/" + p.Reports[0]} {
		if code, _, _ := e.publicGet(t, "/api/v1/public/client"+path+"?token="+token); code != 404 {
			t.Errorf("%s: %d", path, code)
		}
	}
	owner.call("PATCH", "/api/v1/client-links/"+id, map[string]any{"show_reports": false})
	if code, _, _ := e.publicGet(t, "/api/v1/public/client/reports/"+shop+"/"+p.Reports[0]+"?token="+token); code != 404 {
		t.Fatalf("a report after reports were turned off: %d", code)
	}

	// Unknown, malformed, replaced and revoked addresses all get the same 404, at once.
	_, _, unknown := e.publicGet(t, "/api/v1/public/client?token=AAAAAAAAAAAAAAAAAAAAAA")
	rp := owner.call("POST", "/api/v1/client-links/"+id+"/replace", nil)
	fresh := strings.TrimPrefix(rp.Body["url"].(string), "http://app.test/client#")
	for _, tok := range []string{"AAAAAAAAAAAAAAAAAAAAAA", "not-a-token", token} {
		if code, _, b := e.publicGet(t, "/api/v1/public/client?token="+tok); code != 404 || b != unknown {
			t.Errorf("%q: %d %s", tok, code, b)
		}
	}
	if code, _, _ := e.publicGet(t, "/api/v1/public/client?token="+fresh); code != 200 {
		t.Fatalf("the new address: %d", code)
	}
	owner.call("DELETE", "/api/v1/client-links/"+id, nil)
	if code, _, b := e.publicGet(t, "/api/v1/public/client?token="+fresh); code != 404 || b != unknown {
		t.Fatalf("a revoked address: %d %s", code, b)
	}

	// An expired link is gone too.
	r = owner.call("POST", "/api/v1/client-links", map[string]any{"name": "Acme", "tag_id": tag})
	expiring := strings.TrimPrefix(r.Body["url"].(string), "http://app.test/client#")
	exec(`UPDATE client_links SET expires_at = now() - interval '1 minute' WHERE id = $1`, r.Body["client_link"].(map[string]any)["id"])
	if code, _, b := e.publicGet(t, "/api/v1/public/client?token="+expiring); code != 404 || b != unknown {
		t.Fatalf("an expired address: %d %s", code, b)
	}
}
