package imports_test

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hawkeye/internal/imports"
	"hawkeye/internal/imports/checkly"
	"hawkeye/internal/imports/uptimerobot"
	"hawkeye/internal/metrics"
	"hawkeye/internal/monitors"
	"hawkeye/internal/plans"
	"hawkeye/internal/testutil"
	"hawkeye/internal/validation"
)

// applyEnv is an organization on a plan, with the import service wired to the real services.
type applyEnv struct {
	pool   *pgxpool.Pool
	svc    *imports.Service
	org    uuid.UUID
	owner  imports.Actor
	deps   imports.Deps
	target plans.Plan // the plan the preview is mapped for; proLike when zero
}

func newApplyEnv(t *testing.T, plan string) *applyEnv {
	t.Helper()
	pool := testutil.NewPoolSize(t, 10)
	p := plans.NewService("http://app.test")
	box := testutil.SecretBox()
	deps := imports.Deps{Monitors: monitors.NewService(pool, p, monitors.WithSecretBox(box)), AppBaseURL: "https://app.test"}
	e := &applyEnv{pool: pool, deps: deps, svc: imports.NewService(pool, box, deps, metrics.New())}
	e.org = newOrg(t, pool)
	if _, err := pool.Exec(t.Context(), `INSERT INTO subscriptions (organization_id, plan_id, status) SELECT $1, id, 'active' FROM plans WHERE code = $2`,
		e.org, plan); err != nil {
		t.Fatal(err)
	}
	var user uuid.UUID
	if err := pool.QueryRow(t.Context(), `INSERT INTO users (email, password_hash, email_verified_at) VALUES ($1, 'x', now()) RETURNING id`,
		uuid.NewString()+"@example.com").Scan(&user); err != nil {
		t.Fatal(err)
	}
	e.owner = imports.Actor{ID: user, Email: "owner@example.com", Owner: true}
	return e
}

// fixtureMonitors reads the Step 0 monitors from Step 1's fixtures.
func fixtureMonitors(t *testing.T, names ...string) []uptimerobot.Monitor {
	t.Helper()
	var out []uptimerobot.Monitor
	for _, n := range names {
		raw, err := os.ReadFile("uptimerobot/testdata/" + n)
		if err != nil {
			t.Fatal(err)
		}
		var page struct{ Data []uptimerobot.Monitor }
		if err := json.Unmarshal(raw, &page); err != nil {
			t.Fatal(err)
		}
		out = append(out, page.Data...)
	}
	return out
}

var proLike = plans.Plan{MinimumCheckIntervalSeconds: 60, TCPEnabled: true, MaintenanceEnabled: true, MaxStatusPages: 3}

// preview maps an account and saves it, returning the stored import and answers that take every suggestion.
func (e *applyEnv) preview(t *testing.T, a *uptimerobot.Account) (imports.Stored, imports.Answers) {
	t.Helper()
	plan := e.target
	if plan.MinimumCheckIntervalSeconds == 0 {
		plan = proLike
	}
	p, sec := uptimerobot.Map(a, uptimerobot.Target{Plan: plan})
	st, err := e.svc.Save(t.Context(), e.org, e.owner.ID, p, sec)
	if err != nil {
		t.Fatal(err)
	}
	answers := imports.Answers{}
	for _, q := range p.Questions {
		answers[q.ID] = imports.OptionMove
	}
	return st, answers
}

func (e *applyEnv) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func refs(items []imports.ResultItem) []string {
	out := []string{}
	for _, it := range items {
		out = append(out, it.Ref)
	}
	return out
}

func TestApplyCreatesMonitorsWithTagsAndSecrets(t *testing.T) {
	e := newApplyEnv(t, "pro")
	mons := fixtureMonitors(t, "monitors_basic_auth.json", "monitors.json")
	mons[1].Status = "PAUSED"
	st, answers := e.preview(t, &uptimerobot.Account{Monitors: mons})
	res, err := e.svc.Apply(t.Context(), e.org, e.owner, st.ID, imports.ApplyInput{Answers: answers})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Created) != len(mons) || len(res.Failed) != 0 {
		t.Fatalf("created %v, failed %+v", refs(res.Created), res.Failed)
	}
	if n := e.count(t, `SELECT count(*) FROM monitors WHERE organization_id = $1 AND auth_secret LIKE 'enc:v1:%' AND import_source_id = 'ur:monitor:1023'`, e.org); n != 1 {
		t.Error("the basic-auth monitor's password was not stored, sealed")
	}
	if n := e.count(t, `SELECT count(*) FROM monitors m JOIN monitor_tags mt ON mt.monitor_id = m.id JOIN tags g ON g.id = mt.tag_id
		WHERE m.organization_id = $1 AND g.name = 'uptimerobot'`, e.org); n != len(mons) {
		t.Errorf("%d monitors carry the uptimerobot tag", n)
	}
	if n := e.count(t, `SELECT count(*) FROM monitors WHERE organization_id = $1 AND NOT enabled AND import_source_id = $2`, e.org,
		"ur:monitor:"+jsonID(mons[1].ID)); n != 1 {
		t.Error("the paused monitor wasn't created paused")
	}
}

func jsonID(id int64) string { b, _ := json.Marshal(id); return string(b) }

func TestApplyTwiceCreatesNothing(t *testing.T) {
	e := newApplyEnv(t, "pro")
	a := &uptimerobot.Account{Monitors: fixtureMonitors(t, "monitors.json")}
	first, answers := e.preview(t, a)
	if _, err := e.svc.Apply(t.Context(), e.org, e.owner, first.ID, imports.ApplyInput{Answers: answers}); err != nil {
		t.Fatal(err)
	}
	second, answers := e.preview(t, a)
	res, err := e.svc.Apply(t.Context(), e.org, e.owner, second.ID, imports.ApplyInput{Answers: answers})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Created) != 0 || len(res.Existing) != len(a.Monitors) {
		t.Errorf("created %v, existing %v", refs(res.Created), refs(res.Existing))
	}
}

func TestApplyRefusesAppliedOrExpired(t *testing.T) {
	e := newApplyEnv(t, "pro")
	a := &uptimerobot.Account{Monitors: fixtureMonitors(t, "monitors_keyword.json")}
	st, answers := e.preview(t, a)
	if _, err := e.svc.Apply(t.Context(), e.org, e.owner, st.ID, imports.ApplyInput{Answers: answers}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Apply(t.Context(), e.org, e.owner, st.ID, imports.ApplyInput{Answers: answers}); !errors.Is(err, imports.ErrApplied) {
		t.Errorf("applied twice: %v", err)
	}
	old, answers := e.preview(t, a)
	if _, err := e.pool.Exec(t.Context(), `UPDATE imports SET expires_at = now() - interval '1 minute' WHERE id = $1`, old.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Apply(t.Context(), e.org, e.owner, old.ID, imports.ApplyInput{Answers: answers}); !errors.Is(err, imports.ErrExpired) {
		t.Errorf("expired: %v", err)
	}
}

func TestConcurrentApplies(t *testing.T) {
	e := newApplyEnv(t, "pro")
	a := &uptimerobot.Account{Monitors: fixtureMonitors(t, "monitors.json")}
	one, answersOne := e.preview(t, a)
	two, answersTwo := e.preview(t, a)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, job := range []struct {
		id uuid.UUID
		a  imports.Answers
	}{{one.ID, answersOne}, {two.ID, answersTwo}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.svc.Apply(t.Context(), e.org, e.owner, job.id, imports.ApplyInput{Answers: job.a})
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM monitors WHERE organization_id = $1 AND deleted_at IS NULL`, e.org); n != len(a.Monitors) {
		t.Errorf("%d monitors, want %d", n, len(a.Monitors))
	}
}

func TestLeaveAndSkip(t *testing.T) {
	e := newApplyEnv(t, "pro")
	mons := fixtureMonitors(t, "monitors.json", "monitors_ping.json")
	st, answers := e.preview(t, &uptimerobot.Account{Monitors: mons})
	for id := range answers {
		answers[id] = imports.OptionSkip // the ping question
	}
	leave := "ur:monitor:" + jsonID(mons[0].ID)
	res, err := e.svc.Apply(t.Context(), e.org, e.owner, st.ID, imports.ApplyInput{Answers: answers, Leave: []string{leave}})
	if err != nil {
		t.Fatal(err)
	}
	skipped := map[string]imports.Reason{}
	for _, it := range res.Skipped {
		skipped[it.Ref] = it.Reason
	}
	if _, ok := skipped[leave]; !ok || skipped["ur:monitor:1021"] != imports.ReasonPing || len(res.Created) != len(mons)-2 {
		t.Errorf("skipped %v, created %v", skipped, refs(res.Created))
	}
}

func TestPlanLimitHalfway(t *testing.T) {
	e := newApplyEnv(t, "free")
	max := e.count(t, `SELECT max_monitors FROM plans WHERE code = 'free'`)
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO monitors (organization_id, name, url, check_interval_seconds)
		SELECT $1, 'Existing', 'https://example.com', 300 FROM generate_series(1, $2)`, e.org, max-2); err != nil {
		t.Fatal(err)
	}
	a := &uptimerobot.Account{Monitors: fixtureMonitors(t, "monitors.json")}
	st, answers := e.preview(t, a)
	res, err := e.svc.Apply(t.Context(), e.org, e.owner, st.ID, imports.ApplyInput{Answers: answers})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Created) != 2 || len(res.Failed) != len(a.Monitors)-2 {
		t.Fatalf("created %v, failed %+v", refs(res.Created), res.Failed)
	}
	for _, f := range res.Failed {
		if f.Reason != imports.ReasonOverMonitorLimit {
			t.Errorf("%s: %s %q", f.Ref, f.Reason, f.Text)
		}
	}
}

func TestSecretsClearedAfterApply(t *testing.T) {
	e := newApplyEnv(t, "pro")
	mons := fixtureMonitors(t, "monitors_basic_auth.json", "monitors_bearer_auth.json")
	st, answers := e.preview(t, &uptimerobot.Account{Monitors: mons})
	if _, err := e.svc.Apply(t.Context(), e.org, e.owner, st.ID, imports.ApplyInput{Answers: answers}); err != nil {
		t.Fatal(err)
	}
	var secrets *string
	var result string
	if err := e.pool.QueryRow(t.Context(), `SELECT secrets, result::text FROM imports WHERE id = $1`, st.ID).Scan(&secrets, &result); err != nil {
		t.Fatal(err)
	}
	if secrets != nil {
		t.Error("secrets are still stored")
	}
	for _, m := range mons {
		if m.HTTPPassword != "" && strings.Contains(result, m.HTTPPassword) {
			t.Errorf("monitor %d: its secret is in the stored result", m.ID)
		}
	}
}

func TestMissingAnswersChangeNothing(t *testing.T) {
	e := newApplyEnv(t, "pro")
	st, _ := e.preview(t, &uptimerobot.Account{Monitors: fixtureMonitors(t, "monitors_ping.json")})
	_, err := e.svc.Apply(t.Context(), e.org, e.owner, st.ID, imports.ApplyInput{Answers: imports.Answers{}})
	var ve *validation.Error
	if !errors.As(err, &ve) {
		t.Fatalf("want a validation error, got %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM imports WHERE id = $1 AND applied_at IS NULL`, st.ID); n != 1 {
		t.Error("the import was claimed")
	}
	if n := e.count(t, `SELECT count(*) FROM monitors WHERE organization_id = $1`, e.org); n != 0 {
		t.Errorf("%d monitors made", n)
	}
}

func TestApplyStoppedPartwayCanBeFinished(t *testing.T) {
	e := newApplyEnv(t, "pro")
	mons := fixtureMonitors(t, "monitors_basic_auth.json", "monitors_keyword.json")
	st, answers := e.preview(t, &uptimerobot.Account{Monitors: mons})

	// An apply claimed a moment ago with no result is still running: a second one waits its turn.
	if _, err := e.pool.Exec(t.Context(), `UPDATE imports SET applied_at = now() WHERE id = $1`, st.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Apply(t.Context(), e.org, e.owner, st.ID, imports.ApplyInput{Answers: answers}); !errors.Is(err, imports.ErrApplied) {
		t.Fatalf("an apply still running: %v", err)
	}

	// One claimed longer ago than any apply runs, with no result, stopped partway (a restart): it can be applied again, with its credentials.
	if _, err := e.pool.Exec(t.Context(), `UPDATE imports SET applied_at = now() - interval '11 minutes' WHERE id = $1`, st.ID); err != nil {
		t.Fatal(err)
	}
	if g, err := e.svc.Get(t.Context(), e.org, st.ID); err != nil || g.AppliedAt != nil {
		t.Fatalf("a stopped apply should read as not applied: %v %v", g.AppliedAt, err)
	}
	res, err := e.svc.Apply(t.Context(), e.org, e.owner, st.ID, imports.ApplyInput{Answers: answers})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Created) != 2 || len(res.Failed) != 0 {
		t.Fatalf("created %v, failed %+v", refs(res.Created), res.Failed)
	}
	if n := e.count(t, `SELECT count(*) FROM monitors WHERE organization_id = $1 AND auth_secret IS NOT NULL AND deleted_at IS NULL`, e.org); n != 1 {
		t.Errorf("%d monitors have their password, want 1", n)
	}
}

func TestUnreadableCredentialsEndTheImportClearly(t *testing.T) {
	e := newApplyEnv(t, "pro")
	st, answers := e.preview(t, &uptimerobot.Account{Monitors: fixtureMonitors(t, "monitors_basic_auth.json")})
	if _, err := e.pool.Exec(t.Context(), `UPDATE imports SET secrets = 'not-a-sealed-value' WHERE id = $1`, st.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Apply(t.Context(), e.org, e.owner, st.ID, imports.ApplyInput{Answers: answers}); !errors.Is(err, imports.ErrSecretsUnreadable) {
		t.Fatalf("want ErrSecretsUnreadable, got %v", err)
	}
	if n := e.count(t, `SELECT count(*) FROM monitors WHERE organization_id = $1`, e.org); n != 0 {
		t.Errorf("%d monitors were made without their credentials", n)
	}
	g, err := e.svc.Get(t.Context(), e.org, st.ID)
	if err != nil {
		t.Fatal(err)
	}
	if g.Result == nil || len(g.Result.ToDo) != 1 || !strings.Contains(g.Result.ToDo[0], "Read your UptimeRobot account again") {
		t.Fatalf("result %+v", g.Result)
	}
	if n := e.count(t, `SELECT count(*) FROM imports WHERE id = $1 AND secrets IS NULL`, st.ID); n != 1 {
		t.Error("the unreadable value is still stored")
	}
}

func TestTagsOverTheLimitAreListed(t *testing.T) {
	e := newApplyEnv(t, "pro")
	mons := fixtureMonitors(t, "monitors_keyword.json")
	for i := range 12 {
		mons[0].Tags = append(mons[0].Tags, uptimerobot.Tag{ID: int64(i + 1), Name: "team-" + string(rune('a'+i))})
	}
	res := e.apply(t, &uptimerobot.Account{Monitors: mons}, e.owner)
	if len(res.Created) != 1 {
		t.Fatalf("created %v", refs(res.Created))
	}
	found := false
	for _, line := range res.ToDo {
		if strings.Contains(line, "team-l") && strings.Contains(line, "team-k") && strings.Contains(line, "10 tags") {
			found = true
		}
	}
	if !found {
		t.Errorf("no to-do line names the tags left off: %q", res.ToDo)
	}
}

func TestHeartbeatToDoSaysToResume(t *testing.T) {
	e := newApplyEnv(t, "pro")
	mons := fixtureMonitors(t, "spec/monitors_heartbeat.json")
	st, answers := e.preview(t, &uptimerobot.Account{Monitors: mons})
	res, err := e.svc.Apply(t.Context(), e.org, e.owner, st.ID, imports.ApplyInput{Answers: answers})
	if err != nil {
		t.Fatal(err)
	}
	todo := strings.Join(res.ToDo, "\n")
	if !strings.Contains(todo, "/ping/") || !strings.Contains(todo, "then resume the monitor") {
		t.Errorf("the heartbeat to do doesn't say to resume the paused monitor: %q", res.ToDo)
	}
}

func TestAToDoComesWithItsMonitor(t *testing.T) {
	e := newApplyEnv(t, "pro")
	item := func(ref, name string) imports.Item {
		return imports.Item{Ref: ref, Kind: imports.KindMonitor, Name: name, Outcome: imports.OutcomeAsIs, Paused: true,
			Monitor: &imports.MonitorDraft{Input: monitors.CreateInput{Name: name, URL: "https://example.com/"}, ToDo: "enter its password, then resume the monitor."}}
	}
	p := imports.Preview{Source: "uptimerobot", Items: []imports.Item{item("ur:monitor:1", "Shop"), item("ur:monitor:2", "Blog")}}
	st, err := e.svc.Save(t.Context(), e.org, e.owner.ID, p, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := e.svc.Apply(t.Context(), e.org, e.owner, st.ID, imports.ApplyInput{Leave: []string{"ur:monitor:2"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Created) != 1 || len(res.ToDo) != 1 || res.ToDo[0] != "Shop: enter its password, then resume the monitor." {
		t.Errorf("created %v, to do %q, failed %+v", refs(res.Created), res.ToDo, res.Failed)
	}
}

// A Checkly secret's value isn't in its API: the monitor is still made, paused, and the result says which value to enter.
func TestApplyAChecklyMonitorWithoutItsSecret(t *testing.T) {
	e := newApplyEnv(t, "pro")
	every := 10
	p, sec := checkly.Map(&checkly.Account{Variables: []checkly.Variable{{Key: "TOKEN", Secret: true}}, Checks: []checkly.Check{{
		ID: "c1", Name: "Orders", Type: "API", Frequency: &every, Activated: true, Request: &checkly.Request{Method: "GET", URL: "https://example.com/",
			Headers: []checkly.KeyValue{{Key: "Authorization", Value: "Bearer {{TOKEN}}"}}}}}}, checkly.Target{Plan: proLike})
	st, err := e.svc.Save(t.Context(), e.org, e.owner.ID, p, sec)
	if err != nil {
		t.Fatal(err)
	}
	res, err := e.svc.Apply(t.Context(), e.org, e.owner, st.ID, imports.ApplyInput{Answers: imports.Answers{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Created) != 1 || len(res.Failed) != 0 {
		t.Fatalf("created %v, failed %+v", refs(res.Created), res.Failed)
	}
	if want := "Orders: enter the value of TOKEN as its bearer token, then resume the monitor."; len(res.ToDo) != 1 || res.ToDo[0] != want {
		t.Errorf("to do %q", res.ToDo)
	}
	if n := e.count(t, `SELECT count(*) FROM monitors WHERE organization_id = $1 AND NOT enabled AND auth_type = 'none' AND import_source_id = 'ck:monitor:c1'`,
		e.org); n != 1 {
		t.Error("the monitor wasn't created paused, without a credential")
	}
}

// A check that changes data every minute keeps its speed, slows to 5 minutes or stays behind, as the person answers.
func TestApplyAFastWriteAsAnswered(t *testing.T) {
	for _, tc := range []struct {
		answer            string
		interval, created int
		safe              bool
	}{
		{imports.OptionMove, 60, 1, true},
		{imports.OptionSlow, 300, 1, false},
		{imports.OptionSkip, 0, 0, false},
	} {
		t.Run(tc.answer, func(t *testing.T) {
			e := newApplyEnv(t, "pro")
			every := 1
			p, sec := checkly.Map(&checkly.Account{Checks: []checkly.Check{{ID: "c1", Name: "Orders", Type: "API", Frequency: &every, Activated: true,
				Request: &checkly.Request{Method: "POST", URL: "https://example.com/orders"}}}}, checkly.Target{Plan: proLike})
			st, err := e.svc.Save(t.Context(), e.org, e.owner.ID, p, sec)
			if err != nil {
				t.Fatal(err)
			}
			res, err := e.svc.Apply(t.Context(), e.org, e.owner, st.ID, imports.ApplyInput{Answers: imports.Answers{p.Questions[0].ID: tc.answer}})
			if err != nil || len(res.Created) != tc.created || len(res.Failed) != 0 {
				t.Fatalf("%+v %v", res, err)
			}
			if n := e.count(t, `SELECT count(*) FROM monitors WHERE organization_id = $1 AND check_interval_seconds = $2 AND repeat_safe = $3`,
				e.org, tc.interval, tc.safe); n != tc.created {
				t.Errorf("%d monitors every %d seconds, safe to repeat %v", n, tc.interval, tc.safe)
			}
		})
	}
}
