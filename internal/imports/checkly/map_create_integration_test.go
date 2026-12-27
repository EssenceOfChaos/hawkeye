package checkly

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"hawkeye/internal/imports"
	"hawkeye/internal/monitors"
	"hawkeye/internal/plans"
	"hawkeye/internal/regions"
	"hawkeye/internal/testutil"
)

// TestDraftsCanBeCreated creates every draft with the real monitor service, which refuses more than the mapping can see at a glance (reserved
// headers, timeouts over half the interval, body checks on HEAD).
func TestDraftsCanBeCreated(t *testing.T) {
	pool := testutil.NewPool(t)
	regs, err := regions.Parse("us-east:New York:US,eu-central:Amsterdam:NL,us-west:Los Angeles:US")
	if err != nil {
		t.Fatal(err)
	}
	ps := plans.NewService("http://app.test")
	svc := monitors.NewService(pool, ps, monitors.WithSecretBox(testutil.SecretBox()), monitors.WithRegions(regs))

	var cs []Check
	for _, c := range recordedChecks(t) {
		c.Activated = true
		cs = append(cs, c)
	}
	for name := range reservedHeaders {
		cs = append(cs, plain(func(c *Check) { c.Request.Headers = []KeyValue{{Key: name, Value: "x"}} }))
	}
	assertion := func(source, property, cmp, target string) Assertion {
		return Assertion{Source: source, Property: property, Comparison: cmp, Target: text(target)}
	}
	cs = append(cs,
		plain(func(c *Check) {
			c.Request.URL = "https://u:{{HAWKEYE_TEST_SECRET}}@example.com/{{HAWKEYE_TEST_LOCKED}}?q={{HAWKEYE_TEST_SECRET}}"
			c.Request.Headers = []KeyValue{{Key: "X-Api-Key", Value: "k"}, {Key: "x-api-key", Value: "k"}, {Key: "X-A", Value: "{{HAWKEYE_TEST_LOCKED}}"}}
		}),
		plain(func(c *Check) {
			c.Request.Method, c.Request.BodyType, c.Request.Body = "POST", "GRAPHQL", "{{HAWKEYE_TEST_SECRET}}"
		}),
		plain(func(c *Check) { c.Name = strings.Repeat("n", 150) }),
		plain(func(c *Check) { c.Name = " " }),
		plain(func(c *Check) {
			c.Frequency, c.FrequencyOffset, c.MaxResponseTime, c.DegradedTime = ptr(0), 10, 30000, 29000
		}),
		plain(func(c *Check) { c.Request.Method, c.Request.Body, c.Request.BodyType = "GET", "left over", "RAW" }),
		plain(func(c *Check) { c.Request.Method, c.Request.Body, c.Request.BodyType = "PUT", "query { a }", "GRAPHQL" }),
		plain(func(c *Check) { c.Request.Method, c.Request.BodyType = "POST", "GRAPHQL" }),
		plain(func(c *Check) { c.Request.BasicAuth = &BasicAuth{Username: "a:b", Password: "p"} }),
		plain(func(c *Check) {
			c.Request.Headers = []KeyValue{{Key: "Authorization", Value: strings.Repeat("a", 3000)}}
		}),
		plain(func(c *Check) {
			c.Request.Headers = []KeyValue{{Key: "bad name", Value: "x"}, {Key: "X-Bad", Value: "a\nb"}, {Key: "X-Long", Value: strings.Repeat("a", 1025)}}
			for i := range 25 {
				c.Request.Headers = append(c.Request.Headers, KeyValue{Key: "X-" + strings.Repeat("a", i+1), Value: "x"})
			}
		}),
		plain(func(c *Check) {
			c.Request.Method = "HEAD"
			c.Request.Assertions = []Assertion{assertion("TEXT_BODY", "", "CONTAINS", "x"), assertion("JSON_BODY", "$.a", "NOT_NULL", "")}
		}),
		plain(func(c *Check) {
			c.Request.Assertions = []Assertion{assertion("STATUS_CODE", "", "GREATER_THAN", "99"), assertion("JSON_BODY", "$.a[0].b-c", "LESS_THAN", " 3 ")}
		}),
		recorded(t, "tcp", func(c *Check) { c.Request.Port = 5432 }),
		recorded(t, "dns", func(c *Check) { c.Request.RecordType, c.Request.Query = "TXT", "_dmarc.example.com" }),
		recorded(t, "heartbeat cron", func(c *Check) { c.Heartbeat.Timezone = "UTC" }),
	)

	for _, code := range []string{"pro", "agency"} {
		var org uuid.UUID
		if err := pool.QueryRow(t.Context(), `INSERT INTO organizations (name) VALUES ('o') RETURNING id`).Scan(&org); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(t.Context(), `INSERT INTO subscriptions (organization_id, plan_id, status) SELECT $1, id, 'active' FROM plans WHERE code = $2`,
			org, code); err != nil {
			t.Fatal(err)
		}
		all, err := plans.List(t.Context(), pool)
		if err != nil {
			t.Fatal(err)
		}
		plan := all[slices.IndexFunc(all, func(p plans.Plan) bool { return p.Code == code })]
		made := 0
		for _, c := range cs {
			p, s := Map(&Account{Variables: accountVars(t), Checks: []Check{c}}, Target{Plan: plan, Regions: serverRegions})
			it := p.Items[0]
			if it.Outcome == imports.OutcomeCantMove {
				continue
			}
			in := it.Monitor.Input
			if it.Monitor.HasSecret {
				v := s[it.Ref]
				in.Auth.Secret = &v
			}
			m, err := svc.Create(t.Context(), org, in)
			if err != nil {
				t.Errorf("%s: %q (%s): %v\n%+v", code, it.Name, c.Type, err, in)
				continue
			}
			made++
			if err := svc.Delete(t.Context(), org, m.ID); err != nil {
				t.Fatal(err)
			}
		}
		if made < 25 {
			t.Errorf("%s: only %d drafts to create", code, made)
		}
	}
}
