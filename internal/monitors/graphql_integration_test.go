package monitors_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"hawkeye/internal/monitors"
	"hawkeye/internal/validation"
)

func graphqlIn(name, query string) monitors.CreateInput {
	in := newIn(name)
	in.URL = "https://api.example.com/graphql"
	in.GraphQL = &monitors.GraphQLInput{Query: query}
	return in
}

func graphqlFieldErr(t *testing.T, err error, field string) string {
	t.Helper()
	var ve *validation.Error
	if !errors.As(err, &ve) || ve.Fields[field] == "" {
		t.Fatalf("want an error on %s, got %v", field, err)
	}
	return ve.Fields[field]
}

func TestAGraphQLQueryIsAReadAtThePlansInterval(t *testing.T) {
	svc, pool, org := setup(t, "pro", "active")
	ctx := t.Context()
	in := graphqlIn("API", "query Health($region: String) { status(region: $region) { ok } }")
	in.GraphQL.Variables = json.RawMessage(`{"region": "us"}`)
	m, err := svc.Create(ctx, org, in)
	if err != nil {
		t.Fatal(err)
	}
	if m.Method != "POST" || m.CheckIntervalSeconds != 60 || m.BodyFormat != "graphql" || m.GraphQL == nil || m.GraphQL.Operation != "query" ||
		string(m.GraphQL.Variables) != `{"region":"us"}` || m.GraphQL.OperationName != nil {
		t.Fatalf("%+v %+v", m, m.GraphQL)
	}
	// The stored body is the request as sent; the API shows it once, as graphql.
	var body, op string
	if err := pool.QueryRow(ctx, `SELECT request_body, graphql_operation FROM monitors WHERE id = $1`, m.ID).Scan(&body, &op); err != nil {
		t.Fatal(err)
	}
	if body != `{"query":"query Health($region: String) { status(region: $region) { ok } }","variables":{"region":"us"}}` || op != "query" {
		t.Fatalf("stored %s %s", body, op)
	}
	out, _ := json.Marshal(m)
	var shown map[string]any
	json.Unmarshal(out, &shown)
	if shown["body"] != nil || shown["body_format"] != "graphql" || shown["graphql"].(map[string]any)["operation"] != "query" {
		t.Fatalf("API view: %s", out)
	}

	// An edit that leaves the request alone keeps it, and the interval can go to the plan's minimum.
	name, sixty := "Renamed", 60
	if m, err = svc.Update(ctx, org, m.ID, monitors.UpdateInput{Name: &name, CheckIntervalSeconds: &sixty}); err != nil || m.GraphQL == nil || m.GraphQL.Operation != "query" {
		t.Fatalf("rename: %+v %v", m, err)
	}
	// Cloning keeps it a GraphQL query.
	c, err := svc.Clone(ctx, org, m.ID)
	if err != nil || c.BodyFormat != "graphql" || c.GraphQL == nil || c.GraphQL.Query != m.GraphQL.Query || c.CheckIntervalSeconds != 60 {
		t.Fatalf("clone: %+v %v", c, err)
	}
}

func TestAGraphQLMutationIsAWrite(t *testing.T) {
	svc, _, org := setup(t, "pro", "active")
	ctx := t.Context()
	// Without an interval it gets the slower default for writes; a faster one is refused with the reason.
	m, err := svc.Create(ctx, org, graphqlIn("Restart", "mutation Restart { restart { ok } }"))
	if err != nil || m.CheckIntervalSeconds != monitors.MinWriteIntervalSeconds || m.GraphQL.Operation != "mutation" {
		t.Fatalf("%+v %v", m, err)
	}
	in := graphqlIn("Restart", "mutation { restart { ok } }")
	sixty := 60
	in.CheckIntervalSeconds = &sixty
	_, err = svc.Create(ctx, org, in)
	if msg := graphqlFieldErr(t, err, "check_interval_seconds"); !strings.Contains(msg, "GraphQL mutation") {
		t.Fatalf("message %q", msg)
	}

	// A query that becomes a mutation in an edit is held to the same rule.
	q, err := svc.Create(ctx, org, graphqlIn("Read", "{ status }"))
	if err != nil || q.CheckIntervalSeconds != 60 {
		t.Fatalf("%+v %v", q, err)
	}
	_, err = svc.Update(ctx, org, q.ID, monitors.UpdateInput{GraphQL: &monitors.GraphQLInput{Query: "mutation { restart }"}})
	graphqlFieldErr(t, err, "check_interval_seconds")
}

func TestGraphQLRequestsAreChecked(t *testing.T) {
	svc, _, org := setup(t, "pro", "active")
	ctx := t.Context()
	two := "query A { a } query B { b }"
	missing := "C"
	for _, c := range []struct {
		name  string
		in    func() monitors.CreateInput
		field string
	}{
		{"no query", func() monitors.CreateInput { return graphqlIn("x", " ") }, "graphql.query"},
		{"a subscription", func() monitors.CreateInput { return graphqlIn("x", "subscription { events }") }, "graphql.query"},
		{"a schema", func() monitors.CreateInput { return graphqlIn("x", "type Query { a: Int }") }, "graphql.query"},
		{"variables that aren't an object", func() monitors.CreateInput {
			in := graphqlIn("x", "{ a }")
			in.GraphQL.Variables = json.RawMessage(`["us"]`)
			return in
		}, "graphql.variables"},
		{"several operations, none chosen", func() monitors.CreateInput { return graphqlIn("x", two) }, "graphql.operation_name"},
		{"a name that isn't there", func() monitors.CreateInput {
			in := graphqlIn("x", two)
			in.GraphQL.OperationName = &missing
			return in
		}, "graphql.operation_name"},
		{"with a body too", func() monitors.CreateInput {
			in := graphqlIn("x", "{ a }")
			in.Body = strp(`{"query":"{ a }"}`)
			return in
		}, "graphql"},
		{"with GET", func() monitors.CreateInput {
			in := graphqlIn("x", "{ a }")
			in.Method = strp("GET")
			return in
		}, "graphql"},
		{"on a heartbeat", func() monitors.CreateInput {
			return monitors.CreateInput{Type: monitors.TypeHeartbeat, Name: "Job", GraphQL: &monitors.GraphQLInput{Query: "{ a }"}}
		}, "graphql"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := svc.Create(ctx, org, c.in())
			graphqlFieldErr(t, err, c.field)
		})
	}

	// The chosen operation decides.
	in := graphqlIn("Two", "query A { a } mutation B { b }")
	a := "A"
	in.GraphQL.OperationName = &a
	m, err := svc.Create(ctx, org, in)
	if err != nil || m.GraphQL.Operation != "query" || *m.GraphQL.OperationName != "A" || m.CheckIntervalSeconds != 60 {
		t.Fatalf("%+v %v", m, err)
	}
}

func TestSendingABodyMakesAGraphQLRequestTextAgain(t *testing.T) {
	svc, pool, org := setup(t, "pro", "active")
	ctx := t.Context()
	m, err := svc.Create(ctx, org, graphqlIn("API", "{ status }"))
	if err != nil {
		t.Fatal(err)
	}
	// As text, the same POST is a write again, so it needs the slower interval.
	_, err = svc.Update(ctx, org, m.ID, monitors.UpdateInput{Body: monitors.Nullable[string]{Set: true, Value: strp(`{"ping":true}`)}})
	graphqlFieldErr(t, err, "check_interval_seconds")
	five := 300
	m, err = svc.Update(ctx, org, m.ID, monitors.UpdateInput{Body: monitors.Nullable[string]{Set: true, Value: strp(`{"ping":true}`)}, CheckIntervalSeconds: &five})
	if err != nil || m.BodyFormat != "text" || m.GraphQL != nil || m.Body == nil || *m.Body != `{"ping":true}` {
		t.Fatalf("%+v %v", m, err)
	}
	var op *string
	if err := pool.QueryRow(ctx, `SELECT graphql_operation FROM monitors WHERE id = $1`, m.ID).Scan(&op); err != nil || op != nil {
		t.Fatalf("operation left behind: %v %v", op, err)
	}
	// Switching the method away from POST drops a GraphQL request with a clear error rather than sending it as something else.
	m, _ = svc.Create(ctx, org, graphqlIn("API 2", "{ status }"))
	get := "GET"
	_, err = svc.Update(ctx, org, m.ID, monitors.UpdateInput{Method: &get})
	graphqlFieldErr(t, err, "graphql")
}

func TestGraphQLSteps(t *testing.T) {
	svc, _, org := setup(t, "pro", "active")
	ctx := t.Context()
	sixty := 60
	in := monitors.CreateInput{Type: monitors.TypeWorkflow, Name: "Sign in, then read", CheckIntervalSeconds: &sixty, Steps: []monitors.StepInput{
		{Name: "Home", Method: "GET", URL: "https://api.example.com/"},
		{Name: "Query", URL: "https://api.example.com/graphql", GraphQL: &monitors.GraphQLInput{Query: "query { me { name } }"}},
	}}
	m, err := svc.Create(ctx, org, in)
	if err != nil {
		t.Fatal(err)
	}
	st := m.Workflow.Steps[1]
	if st.Method != "POST" || st.BodyFormat != "graphql" || st.GraphQL == nil || st.GraphQL.Operation != "query" || m.CheckIntervalSeconds != 60 {
		t.Fatalf("%+v %+v", st, st.GraphQL)
	}
	out, _ := json.Marshal(st)
	if !strings.Contains(string(out), `"body":null`) || !strings.Contains(string(out), `"operation":"query"`) {
		t.Fatalf("API view of the step: %s", out)
	}
	// Read back, and kept by an edit that leaves the steps alone.
	got, err := svc.Get(ctx, org, m.ID)
	if err != nil || got.Workflow.Steps[1].GraphQL == nil || got.Workflow.Steps[1].GraphQL.Query != "query { me { name } }" {
		t.Fatalf("%+v %v", got.Workflow, err)
	}
	c, err := svc.Clone(ctx, org, m.ID)
	if err != nil || c.Workflow.Steps[1].GraphQL == nil || c.CheckIntervalSeconds != 60 {
		t.Fatalf("clone: %+v %v", c, err)
	}

	// A mutation step makes the whole check a write.
	in.Steps[1].GraphQL = &monitors.GraphQLInput{Query: "mutation { touch }"}
	_, err = svc.Create(ctx, org, in)
	graphqlFieldErr(t, err, "check_interval_seconds")
	in.Steps[1].GraphQL = &monitors.GraphQLInput{Query: "subscription { x }"}
	_, err = svc.Create(ctx, org, in)
	graphqlFieldErr(t, err, "steps[1].graphql.query")

	// Without a method or an interval, a mutation step is a POST, and the default interval is raised as for any write.
	write := monitors.CreateInput{Type: monitors.TypeWorkflow, Name: "Touch", Steps: []monitors.StepInput{
		{Name: "Touch", URL: "https://api.example.com/graphql", GraphQL: &monitors.GraphQLInput{Query: "mutation { touch }"}}}}
	if !monitors.StepsWrite(write.Steps) {
		t.Fatal("a mutation step without a method counts as a read")
	}
	if w, err := svc.Create(ctx, org, write); err != nil || w.CheckIntervalSeconds != monitors.MinWriteIntervalSeconds || w.Workflow.Steps[0].Method != "POST" {
		t.Fatalf("mutation step without a method: %+v %v", w, err)
	}

	// A value the step can't have is reported on the part of the GraphQL request that uses it.
	in.Steps[1].GraphQL = &monitors.GraphQLInput{Query: "query { me { name } }", Variables: json.RawMessage(`{"token":"{{token}}"}`)}
	_, err = svc.Create(ctx, org, in)
	graphqlFieldErr(t, err, "steps[1].graphql.variables")
	in.Steps[1].GraphQL = &monitors.GraphQLInput{Query: `query { me(key: "{{secret.key}}") { name } }`}
	_, err = svc.Create(ctx, org, in)
	graphqlFieldErr(t, err, "steps[1].graphql.query")
}

// Sending graphql to a GET monitor makes it a POST, as creating one does.
func TestGraphQLSentToAGETMonitorMakesItAPOST(t *testing.T) {
	svc, _, org := setup(t, "pro", "active")
	m, err := svc.Create(t.Context(), org, newIn("Site"))
	if err != nil {
		t.Fatal(err)
	}
	m, err = svc.Update(t.Context(), org, m.ID, monitors.UpdateInput{GraphQL: &monitors.GraphQLInput{Query: "{ status }"}})
	if err != nil || m.Method != "POST" || m.GraphQL == nil || m.GraphQL.Operation != "query" {
		t.Fatalf("%+v %v", m, err)
	}
}
