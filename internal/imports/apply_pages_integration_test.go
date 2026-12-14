package imports_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"hawkeye/internal/imports"
	"hawkeye/internal/imports/uptimerobot"
	"hawkeye/internal/maintenance"
	"hawkeye/internal/plans"
	"hawkeye/internal/statuspage"
	"hawkeye/internal/statuspagedomains"
	"hawkeye/internal/testutil"
)

const pagesTarget = "pages.hawkeye.test"

// withPages wires the maintenance, status page and domain services.
func (e *applyEnv) withPages(t *testing.T) *applyEnv {
	t.Helper()
	p := plans.NewService("http://app.test")
	e.deps.Maintenance = maintenance.NewService(e.pool, p)
	e.deps.StatusPages = statuspage.NewService(e.pool, p)
	e.deps.PageDomains = statuspagedomains.NewService(e.pool, p, &statuspagedomains.Verifier{Target: pagesTarget + "."})
	e.svc = imports.NewService(e.pool, testutil.SecretBox(), e.deps, nil)
	return e
}

func window(id int64, monitorIDs ...int64) uptimerobot.MaintenanceWindow {
	date := "2030-01-15"
	return uptimerobot.MaintenanceWindow{ID: id, Name: "Upgrade", Interval: "once", Date: &date, Time: "02:00:00", Duration: 60,
		MonitorIDs: monitorIDs, Status: "active"}
}

func TestWindowsLinkMovedMonitors(t *testing.T) {
	e := newApplyEnv(t, "pro").withPages(t)
	mons := fixtureMonitors(t, "monitors_keyword.json", "monitors_basic_auth.json")
	a := &uptimerobot.Account{Monitors: mons, Maintenance: []uptimerobot.MaintenanceWindow{window(1, mons[0].ID, mons[1].ID), window(2, mons[1].ID)}}
	st, answers := e.preview(t, a)
	leave := "ur:monitor:" + jsonID(mons[1].ID)
	res, err := e.svc.Apply(t.Context(), e.org, e.owner, st.ID, imports.ApplyInput{Answers: answers, Leave: []string{leave}})
	if err != nil {
		t.Fatal(err)
	}
	if n := e.count(t, `SELECT count(*) FROM maintenance_windows w JOIN maintenance_window_monitors wm ON wm.window_id = w.id
		WHERE w.organization_id = $1 AND w.import_source_id = 'ur:maintenance:1'`, e.org); n != 1 {
		t.Errorf("window 1 links %d monitors, want the 1 that moved", n)
	}
	var skipped bool
	for _, it := range res.Skipped {
		skipped = skipped || (it.Ref == "ur:maintenance:2" && strings.Contains(it.Text, "None of its monitors"))
	}
	if !skipped {
		t.Errorf("window 2 should be skipped: %+v", res.Skipped)
	}
}

func fixturePages(t *testing.T) []uptimerobot.StatusPage {
	t.Helper()
	raw, err := os.ReadFile("uptimerobot/testdata/psps.json")
	if err != nil {
		t.Fatal(err)
	}
	var page struct{ Data []uptimerobot.StatusPage }
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatal(err)
	}
	return page.Data
}

func TestStatusPageUnpublishedWithMonitors(t *testing.T) {
	e := newApplyEnv(t, "pro").withPages(t)
	mons := fixtureMonitors(t, "monitors.json")
	res := e.apply(t, &uptimerobot.Account{Monitors: mons, StatusPages: fixturePages(t)}, e.owner)
	if len(res.Failed) != 0 {
		t.Fatalf("failed %+v", res.Failed)
	}
	if n := e.count(t, `SELECT count(*) FROM status_pages WHERE organization_id = $1 AND NOT published AND title = 'Example 10' AND slug = 'example-10'`,
		e.org); n != 1 {
		t.Error("no unpublished page named Example 10 at example-10")
	}
	if n := e.count(t, `SELECT count(*) FROM status_page_monitors spm JOIN status_pages p ON p.id = spm.page_id WHERE p.organization_id = $1`,
		e.org); n != len(mons) {
		t.Errorf("the page lists %d monitors, want all %d", n, len(mons))
	}
}

func TestSlugTaken(t *testing.T) {
	e := newApplyEnv(t, "pro").withPages(t)
	other := newOrg(t, e.pool)
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO status_pages (organization_id, slug, title) VALUES ($1, 'example-10', 'Theirs')`, other); err != nil {
		t.Fatal(err)
	}
	e.apply(t, &uptimerobot.Account{Monitors: fixtureMonitors(t, "monitors_keyword.json"), StatusPages: fixturePages(t)}, e.owner)
	if n := e.count(t, `SELECT count(*) FROM status_pages WHERE organization_id = $1 AND slug = 'example-10-2'`, e.org); n != 1 {
		t.Error("the imported page should take example-10-2")
	}
}

func TestCustomDomainOnAgency(t *testing.T) {
	e := newApplyEnv(t, "agency").withPages(t)
	e.target = proLike
	e.target.MaxStatusPageDomains = 50
	pages := fixturePages(t)
	domain := "status.example.com"
	pages[0].CustomDomain = &domain
	res := e.apply(t, &uptimerobot.Account{Monitors: fixtureMonitors(t, "monitors_keyword.json"), StatusPages: pages}, e.owner)
	if !strings.Contains(strings.Join(res.ToDo, "\n"), "Point status.example.com at "+pagesTarget) {
		t.Errorf("to do: %v (failed %+v)", res.ToDo, res.Failed)
	}
	if n := e.count(t, `SELECT count(*) FROM status_page_domains d JOIN status_pages p ON p.id = d.page_id WHERE p.organization_id = $1 AND d.hostname = $2`,
		e.org, domain); n != 1 {
		t.Error("the domain wasn't claimed")
	}
}

func TestMemberCannotAddPagesOrWindows(t *testing.T) {
	e := newApplyEnv(t, "pro").withPages(t)
	mons := fixtureMonitors(t, "monitors_keyword.json")
	member := e.owner
	member.Owner = false
	res := e.apply(t, &uptimerobot.Account{Monitors: mons, StatusPages: fixturePages(t),
		Maintenance: []uptimerobot.MaintenanceWindow{window(1, mons[0].ID)}}, member)
	var texts []string
	for _, f := range res.Failed {
		texts = append(texts, f.Text)
	}
	joined := strings.Join(texts, "\n")
	if len(res.Failed) != 2 || !strings.Contains(joined, "maintenance windows") || !strings.Contains(joined, "status pages") {
		t.Errorf("failed %+v", res.Failed)
	}
}
