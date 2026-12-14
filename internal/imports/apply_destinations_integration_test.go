package imports_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"hawkeye/internal/email"
	"hawkeye/internal/imports"
	"hawkeye/internal/imports/uptimerobot"
	"hawkeye/internal/notifications"
	"hawkeye/internal/testutil"
)

// chatReceiver stands in for Slack and the other chat services: every request goes to it, whatever the host, and it answers with status.
type chatReceiver struct {
	srv    *httptest.Server
	mu     sync.Mutex
	status int
	hit    func() // called on each request, when set
}

func newChatReceiver(t *testing.T, status int) *chatReceiver {
	t.Helper()
	c := &chatReceiver{status: status}
	c.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.hit != nil {
			c.hit()
		}
		w.WriteHeader(c.status)
	}))
	t.Cleanup(c.srv.Close)
	return c
}

func (c *chatReceiver) client() *http.Client {
	base := c.srv.Client().Transport
	u, _ := url.Parse(c.srv.URL)
	return &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		req = req.Clone(req.Context())
		req.URL.Host = u.Host
		return base.RoundTrip(req)
	})}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type nullMail struct{}

func (nullMail) Send(context.Context, email.Message) error { return nil }

// withDestinations wires the notification service, with chat requests going to rcv.
func (e *applyEnv) withDestinations(t *testing.T, rcv *chatReceiver) *applyEnv {
	t.Helper()
	dests := notifications.NewService(e.pool, nullMail{}, slog.New(slog.NewTextHandler(io.Discard, nil)), "https://app.test", "alerts@example.com",
		notifications.WithSecretBox(testutil.SecretBox()), notifications.WithHTTPClient(rcv.client()))
	e.deps.Destinations = dests
	e.svc = imports.NewService(e.pool, testutil.SecretBox(), e.deps, nil)
	return e
}

// slack is the Slack integration from the spec fixtures (id 3001).
func slack() uptimerobot.Integration {
	return uptimerobot.Integration{ID: 3001, Type: "Slack", Status: "Active", FriendlyName: "Slack alerts",
		Value: "https://hooks.slack.com/services/T00000000/B00000000/slackplaceholder"}
}

func assign(mons []uptimerobot.Monitor, i int, ids ...int64) {
	mons[i].AssignedAlertContacts = nil
	for _, id := range ids {
		mons[i].AssignedAlertContacts = append(mons[i].AssignedAlertContacts, uptimerobot.AssignedContact{AlertContactID: id})
	}
}

func (e *applyEnv) apply(t *testing.T, a *uptimerobot.Account, actor imports.Actor) imports.Result {
	t.Helper()
	st, answers := e.preview(t, a)
	res, err := e.svc.Apply(t.Context(), e.org, actor, st.ID, imports.ApplyInput{Answers: answers})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestEmailDestinationReusedOrCreated(t *testing.T) {
	e := newApplyEnv(t, "pro").withDestinations(t, newChatReceiver(t, 200))
	if _, err := e.deps.Destinations.Create(t.Context(), e.org, notifications.Actor{ID: e.owner.ID, Email: e.owner.Email}, "ops@example.com"); err != nil {
		t.Fatal(err)
	}
	mons := fixtureMonitors(t, "monitors_keyword.json")
	assign(mons, 0, 1, 2)
	a := &uptimerobot.Account{Monitors: mons, Contacts: []uptimerobot.Contact{
		{ID: 1, Type: "Email", Status: "Active", Value: "OPS@example.com"},
		{ID: 2, Type: "Email", Status: "Active", Value: "oncall@example.com"}}}
	res := e.apply(t, a, e.owner)
	if got := refs(res.Existing); len(got) != 1 || got[0] != "ur:contact:1" {
		t.Errorf("existing %v", got)
	}
	if !strings.Contains(strings.Join(refs(res.Created), " "), "ur:contact:2") ||
		!strings.Contains(strings.Join(res.ToDo, "\n"), "Confirm oncall@example.com") {
		t.Errorf("created %v, to do %v", refs(res.Created), res.ToDo)
	}
	if n := e.count(t, `SELECT count(*) FROM notification_settings WHERE organization_id = $1 AND monitor_scope = 'all'`, e.org); n != 2 {
		t.Errorf("%d destinations alert for all monitors, want both (the existing one untouched, the new one used by every monitor)", n)
	}
}

func TestRoutingAllOrByTag(t *testing.T) {
	e := newApplyEnv(t, "pro").withDestinations(t, newChatReceiver(t, 200))
	mons := fixtureMonitors(t, "monitors_keyword.json", "monitors_basic_auth.json")
	discord := uptimerobot.Integration{ID: 3003, Type: "Discord", Status: "Active", FriendlyName: "Discord alerts",
		Value: "https://discord.com/api/webhooks/000/discord-placeholder"}
	assign(mons, 0, 3001, 3003)
	assign(mons, 1, 3001)
	res := e.apply(t, &uptimerobot.Account{Monitors: mons, Integrations: []uptimerobot.Integration{slack(), discord}}, e.owner)
	if len(res.Failed) != 0 {
		t.Fatalf("failed %+v", res.Failed)
	}
	if n := e.count(t, `SELECT count(*) FROM notification_settings WHERE organization_id = $1 AND import_source_id = 'ur:integration:3001' AND monitor_scope = 'all'`,
		e.org); n != 1 {
		t.Error("the Slack destination used by every monitor should alert for all monitors")
	}
	if n := e.count(t, `SELECT count(*) FROM notification_settings s JOIN notification_setting_tags nt ON nt.setting_id = s.id JOIN tags g ON g.id = nt.tag_id
		WHERE s.organization_id = $1 AND s.import_source_id = 'ur:integration:3003' AND s.monitor_scope = 'tags' AND g.name = 'alerts: Discord alerts'`, e.org); n != 1 {
		t.Error("the Discord destination should alert by its routing tag")
	}
	if n := e.count(t, `SELECT count(*) FROM monitors m JOIN monitor_tags mt ON mt.monitor_id = m.id JOIN tags g ON g.id = mt.tag_id
		WHERE m.organization_id = $1 AND g.name = 'alerts: Discord alerts'`, e.org); n != 1 {
		t.Errorf("%d monitors carry the Discord routing tag, want 1", n)
	}
}

func TestFailedTestMessage(t *testing.T) {
	e := newApplyEnv(t, "pro").withDestinations(t, newChatReceiver(t, 410))
	mons := fixtureMonitors(t, "monitors_keyword.json", "monitors_basic_auth.json")
	assign(mons, 0, 3001)
	res := e.apply(t, &uptimerobot.Account{Monitors: mons, Integrations: []uptimerobot.Integration{slack()}}, e.owner)
	if len(res.Failed) != 1 || res.Failed[0].Ref != "ur:integration:3001" || res.Failed[0].Text == "" {
		t.Fatalf("failed %+v", res.Failed)
	}
	if len(res.Created) != 2 {
		t.Errorf("created %v", refs(res.Created))
	}
	if n := e.count(t, `SELECT count(*) FROM tags WHERE organization_id = $1 AND name LIKE 'alerts:%'`, e.org); n != 0 {
		t.Error("a routing tag was made for a destination that doesn't exist")
	}
}

func TestMemberCannotAddDestinations(t *testing.T) {
	e := newApplyEnv(t, "pro").withDestinations(t, newChatReceiver(t, 200))
	mons := fixtureMonitors(t, "monitors_keyword.json")
	assign(mons, 0, 3001)
	member := e.owner
	member.Owner = false
	res := e.apply(t, &uptimerobot.Account{Monitors: mons, Integrations: []uptimerobot.Integration{slack()}}, member)
	if len(res.Failed) != 1 || !strings.Contains(res.Failed[0].Text, "owner") || len(res.Created) != 1 {
		t.Errorf("failed %+v, created %v", res.Failed, refs(res.Created))
	}
}

func TestWebhookSecretReturnedNotStored(t *testing.T) {
	e := newApplyEnv(t, "pro").withDestinations(t, newChatReceiver(t, 200))
	mons := fixtureMonitors(t, "monitors_keyword.json")
	assign(mons, 0, 3005)
	hook := uptimerobot.Integration{ID: 3005, Type: "Webhook", Status: "Active", FriendlyName: "Webhook alerts",
		Value: "https://hooks.example.com/uptime-webhook-placeholder"}
	st, answers := e.preview(t, &uptimerobot.Account{Monitors: mons, Integrations: []uptimerobot.Integration{hook}})
	res, err := e.svc.Apply(t.Context(), e.org, e.owner, st.ID, imports.ApplyInput{Answers: answers})
	if err != nil {
		t.Fatal(err)
	}
	secret := res.WebhookSecrets["ur:integration:3005"]
	if secret == "" {
		t.Fatalf("no signing secret: %+v", res)
	}
	var stored string
	if err := e.pool.QueryRow(t.Context(), `SELECT result::text FROM imports WHERE id = $1`, st.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, secret) || strings.Contains(stored, "placeholder") {
		t.Errorf("the stored result holds a secret: %s", stored)
	}
	// The response shows the secret; a summary read back later (a lost response, a reload) can't, so it says how to get a new one.
	if strings.Contains(strings.Join(res.ToDo, "\n"), "signing secret") {
		t.Errorf("the response's to do repeats the secret it shows: %q", res.ToDo)
	}
	g, err := e.svc.Get(t.Context(), e.org, st.ID)
	if err != nil {
		t.Fatal(err)
	}
	if todo := strings.Join(g.Result.ToDo, "\n"); !strings.Contains(todo, "Webhook alerts: its signing secret") || !strings.Contains(todo, "add it again") {
		t.Errorf("the stored to do doesn't explain the lost secret: %q", g.Result.ToDo)
	}
}

// routed counts the monitors carrying the routing tag of the destination imported from ref, which must route by tag.
func (e *applyEnv) routed(t *testing.T, ref string) int {
	t.Helper()
	return e.count(t, `SELECT count(*) FROM monitor_tags mt
		JOIN notification_setting_tags nst ON nst.tag_id = mt.tag_id
		JOIN notification_settings ns ON ns.id = nst.setting_id
		WHERE ns.organization_id = $1 AND ns.import_source_id = $2 AND ns.monitor_scope = 'tags'`, e.org, ref)
}

func TestApplyOutlivesTheRequest(t *testing.T) {
	rcv := newChatReceiver(t, 200)
	e := newApplyEnv(t, "pro").withDestinations(t, rcv)
	mons := fixtureMonitors(t, "monitors_keyword.json", "monitors_basic_auth.json")
	assign(mons, 0, 3001)
	st, answers := e.preview(t, &uptimerobot.Account{Monitors: mons, Integrations: []uptimerobot.Integration{slack()}})

	// The person closes the tab (or the request times out) while the destination's test message is being sent, before any monitor is made.
	ctx, cancel := context.WithCancel(t.Context())
	rcv.hit = cancel
	res, err := e.svc.Apply(ctx, e.org, e.owner, st.ID, imports.ApplyInput{Answers: answers})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Created) != 3 || len(res.Failed) != 0 {
		t.Fatalf("created %v, failed %+v", refs(res.Created), res.Failed)
	}
	if n := e.count(t, `SELECT count(*) FROM imports WHERE id = $1 AND result IS NOT NULL AND secrets IS NULL`, st.ID); n != 1 {
		t.Fatal("the result wasn't stored or the credentials weren't cleared")
	}
}

func TestMemberThenOwnerRoutesDestinations(t *testing.T) {
	e := newApplyEnv(t, "pro").withDestinations(t, newChatReceiver(t, 200))
	mons := fixtureMonitors(t, "monitors_keyword.json", "monitors_basic_auth.json")
	assign(mons, 0, 3001)
	assign(mons, 1)
	account := &uptimerobot.Account{Monitors: mons, Integrations: []uptimerobot.Integration{slack()}}
	member := e.owner
	member.Owner = false
	if res := e.apply(t, account, member); len(res.Created) != 2 {
		t.Fatalf("the member's apply created %v", refs(res.Created))
	}
	res := e.apply(t, account, e.owner)
	if len(res.Created) != 1 || res.Created[0].Ref != "ur:integration:3001" {
		t.Fatalf("the owner's apply created %v", refs(res.Created))
	}
	if n := e.routed(t, "ur:integration:3001"); n != 1 {
		t.Fatalf("the destination alerts for %d monitors, want the one that used it", n)
	}
}

func TestReapplyRoutesNewMonitorsToExistingDestinations(t *testing.T) {
	e := newApplyEnv(t, "pro").withDestinations(t, newChatReceiver(t, 200))
	mons := fixtureMonitors(t, "monitors_keyword.json", "monitors_basic_auth.json", "monitors_bearer_auth.json")
	assign(mons, 0, 3001)
	assign(mons, 1)
	assign(mons, 2, 3001)
	e.apply(t, &uptimerobot.Account{Monitors: mons[:2], Integrations: []uptimerobot.Integration{slack()}}, e.owner)
	if n := e.routed(t, "ur:integration:3001"); n != 1 {
		t.Fatalf("after the first apply the destination alerts for %d monitors", n)
	}
	res := e.apply(t, &uptimerobot.Account{Monitors: mons, Integrations: []uptimerobot.Integration{slack()}}, e.owner)
	if len(res.Created) != 1 || len(res.Existing) != 3 {
		t.Fatalf("created %v, existing %v", refs(res.Created), refs(res.Existing))
	}
	if n := e.routed(t, "ur:integration:3001"); n != 2 {
		t.Fatalf("the destination alerts for %d monitors, want both that used it", n)
	}
}
