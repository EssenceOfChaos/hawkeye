package monitors

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"hawkeye/internal/checks"
)

// The cases are shared with web/src/graphqlOperation.test.ts, so the form and the server agree on what a request reads or writes.
type graphqlCase struct {
	Case          string `json:"case"`
	Query         string `json:"query"`
	OperationName string `json:"operation_name"`
	Want          string `json:"want"`
	Error         string `json:"error"`
}

func TestGraphQLOperation(t *testing.T) {
	data, err := os.ReadFile("testdata/graphql_operations.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []graphqlCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Case, func(t *testing.T) {
			op, reason := graphqlOperation(c.Query, c.OperationName)
			if c.Error != "" {
				if !strings.Contains(reason, c.Error) {
					t.Fatalf("got %q, %q; want an error containing %q", op, reason, c.Error)
				}
				return
			}
			if reason != "" || op != c.Want {
				t.Fatalf("got %q, %q; want %q", op, reason, c.Want)
			}
		})
	}
}

func TestBuildGraphQL(t *testing.T) {
	name := " Health "
	body, op, reason := buildGraphQL(GraphQLInput{Query: "query Health { status }", Variables: json.RawMessage(`{ "region": "us" }`), OperationName: &name})
	if reason != "" || op != GraphQLQuery {
		t.Fatalf("got %q, %q", op, reason)
	}
	if want := `{"query":"query Health { status }","operationName":"Health","variables":{"region":"us"}}`; body != want {
		t.Fatalf("body %s, want %s", body, want)
	}
	g := graphqlFromBody(&body, op)
	if g.Query != "query Health { status }" || *g.OperationName != "Health" || string(g.Variables) != `{"region":"us"}` || g.Operation != GraphQLQuery {
		t.Fatalf("read back %+v", g)
	}

	body, _, reason = buildGraphQL(GraphQLInput{Query: "{ status }", Variables: json.RawMessage("null")})
	if reason != "" || body != `{"query":"{ status }"}` {
		t.Fatalf("no variables: %s, %q", body, reason)
	}
	if g := graphqlFromBody(&body, GraphQLQuery); string(g.Variables) != "null" || g.OperationName != nil {
		t.Fatalf("no variables read back %+v", g)
	}

	for _, bad := range []GraphQLInput{
		{Query: "  "},
		{Query: "{ a }", Variables: json.RawMessage(`[1]`)},
		{Query: "{ a }", Variables: json.RawMessage(`{"a":`)},
		{Query: "subscription { a }"},
	} {
		if _, _, reason := buildGraphQL(bad); reason == "" {
			t.Errorf("%+v was accepted", bad)
		}
	}
}

func TestSendsWrite(t *testing.T) {
	for _, c := range []struct {
		method, op string
		want       bool
	}{
		{"GET", "", false}, {"POST", "", true}, {"post", "", true}, {"POST", GraphQLQuery, false}, {"POST", GraphQLMutation, true},
		{"DELETE", "", true}, {"HEAD", "", false},
	} {
		if got := SendsWrite(c.method, c.op); got != c.want {
			t.Errorf("SendsWrite(%q, %q) = %v", c.method, c.op, got)
		}
	}
}

func TestWithGraphQLErrorsCheck(t *testing.T) {
	added := WithGraphQLErrorsCheck(nil)
	if len(added) != 1 || added[0] != GraphQLErrorsCheck() {
		t.Fatalf("added %+v", added)
	}
	own := []checks.Assertion{{Type: checks.AssertJSONPath, Path: "$.errors", Operator: checks.OpNotExists}}
	if got := WithGraphQLErrorsCheck(own); len(got) != 1 {
		t.Fatalf("a check of errors already there: %+v", got)
	}
	full := make([]checks.Assertion, MaxAssertions)
	if got := WithGraphQLErrorsCheck(full); len(got) != MaxAssertions {
		t.Fatalf("no room: %d checks", len(got))
	}
}
