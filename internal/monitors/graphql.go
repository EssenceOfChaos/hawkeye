package monitors

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"hawkeye/internal/checks"
)

// GraphQL requests (docs/plan-graphql.md). The stored body is the request exactly as it is sent, the JSON document
// {"query", "operationName", "variables"}, so the checker and the private location agent need nothing new. What the format adds is
// knowing whether the request reads or writes: the server works out the operation's type when the monitor is saved and stores it.
const (
	BodyText    = "text"    // the body is sent as written (the default)
	BodyGraphQL = "graphql" // the body is a GraphQL request built from GraphQLInput

	GraphQLQuery    = "query"
	GraphQLMutation = "mutation"
)

// GraphQLInput is a GraphQL request as a client sends it, in place of body.
type GraphQLInput struct {
	Query         string          `json:"query"`
	Variables     json.RawMessage `json:"variables,omitempty"`      // a JSON object; null or left out: none
	OperationName *string         `json:"operation_name,omitempty"` // which operation to run when the query holds several
}

// GraphQL is a stored GraphQL request as the API shows it. Operation is what the server worked out: query (read-only) or mutation.
type GraphQL struct {
	Query         string          `json:"query"`
	Variables     json.RawMessage `json:"variables"`
	OperationName *string         `json:"operation_name"`
	Operation     string          `json:"operation"`
}

// GraphQLErrorsCheck is the check a GraphQL request gets by default: GraphQL reports most failures with HTTP 200 and an errors list. It fails
// when the list has an entry and passes when errors is missing, null or empty.
func GraphQLErrorsCheck() checks.Assertion {
	return checks.Assertion{Type: checks.AssertJSONPath, Path: "errors[0]", Operator: checks.OpNotExists}
}

// WithGraphQLErrorsCheck adds GraphQLErrorsCheck to a request's checks unless one already looks at errors or there is no room, as the app's form
// does (web/src/graphqlOperation.ts withErrorsCheck).
func WithGraphQLErrorsCheck(as []checks.Assertion) []checks.Assertion {
	for _, a := range as {
		p := strings.TrimPrefix(strings.TrimSpace(a.Path), "$.")
		if a.Type == checks.AssertJSONPath && (p == "errors" || strings.HasPrefix(p, "errors[") || strings.HasPrefix(p, "errors.")) {
			return as
		}
	}
	if len(as) >= MaxAssertions {
		return as
	}
	return append(as[:len(as):len(as)], GraphQLErrorsCheck())
}

// SendsWrite reports whether a request may change state on its target: a POST, PUT, PATCH or DELETE, except a GraphQL query, which only
// reads. Such requests need a verified email address, run at most every MinWriteIntervalSeconds (or MinRepeatSafeIntervalSeconds), and are re-checked only when asked.
func SendsWrite(method, graphqlOperation string) bool {
	return checks.WriteMethod(method) && graphqlOperation != GraphQLQuery
}

// RequestWrites reports whether a request a client sent may change state on its target, for the API's verified-email rule: its method, or
// POST when only graphql is sent, unless it is a GraphQL query. A GraphQL request whose operation can't be told counts as a read here,
// because saving it fails with the reason anyway.
func RequestWrites(method *string, gql *GraphQLInput) bool {
	m := "GET"
	switch {
	case method != nil:
		m = *method
	case gql != nil:
		m = "POST"
	}
	if gql == nil {
		return SendsWrite(m, "")
	}
	op := gql.operation()
	if op == "" {
		return false
	}
	return SendsWrite(m, op)
}

// UpdateWrites reports whether a monitor will send a write once a change is saved, from the method and body it will then have: the change's,
// or the stored ones it leaves alone. A plain body sent to a GraphQL query monitor makes its POST a text request again, and so a write. Steps are
// judged by StepsWrite.
func UpdateWrites(cur Monitor, in UpdateInput) bool {
	method := cur.Method
	switch {
	case in.Method != nil:
		method = *in.Method
	case in.GraphQL != nil:
		method = "POST"
	}
	switch {
	case in.GraphQL != nil:
		return RequestWrites(&method, in.GraphQL)
	case in.Body.Set, cur.GraphQL == nil:
		return SendsWrite(method, "")
	default:
		return SendsWrite(method, cur.GraphQL.Operation)
	}
}

// Writes reports whether a stored monitor's request, or any of its steps, may change state on its target.
func (m Monitor) Writes() bool {
	op := ""
	if m.GraphQL != nil {
		op = m.GraphQL.Operation
	}
	if m.Type == TypeHTTP && SendsWrite(m.Method, op) {
		return true
	}
	if m.Workflow != nil {
		for _, st := range m.Workflow.Steps {
			if st.writes() {
				return true
			}
		}
	}
	return false
}

// graphqlRequest is the body sent for a GraphQL request, in this key order.
type graphqlRequest struct {
	Query         string          `json:"query"`
	OperationName string          `json:"operationName,omitempty"`
	Variables     json.RawMessage `json:"variables,omitempty"`
}

// validateGraphQL builds and checks the body of a GraphQL request (sent in this change, or already stored) and works out its operation. It
// leaves a text body alone. Field errors go into bad under graphql.*.
func (f *fields) validateGraphQL(bad map[string]string) {
	f.graphqlOp = ""
	if f.bodyFormat != BodyGraphQL {
		f.bodyFormat = BodyText
		return
	}
	if strings.ToUpper(strings.TrimSpace(f.method)) != "POST" {
		bad["graphql"] = "is sent with POST: set the method to POST, or send a body instead"
		return
	}
	var op, field, reason string
	if f.graphqlIn != nil {
		var body string
		body, op, field, reason = buildGraphQLField(*f.graphqlIn)
		if reason == "" {
			f.body = &body
		}
	} else {
		field = "query"
		op, reason = classifyStoredGraphQL(f.body)
	}
	switch {
	case reason != "":
		bad["graphql."+field] = reason
	case len(*f.body) > MaxBodyBytes:
		bad["graphql.query"] = fmt.Sprintf("must be at most %d KB, with the variables", MaxBodyBytes>>10)
	default:
		f.graphqlOp = op
	}
}

// operation is the type of the request's operation, or "" when it can't be told (validation then says why). Used before validation, to
// choose a default interval.
func (in *GraphQLInput) operation() string {
	if in == nil {
		return ""
	}
	_, op, _ := buildGraphQL(*in)
	return op
}

// buildGraphQL turns a client's GraphQL request into the body to send and the type of its operation. reason says what is wrong, for the
// field error, and is "" when it is fine.
func buildGraphQL(in GraphQLInput) (body, operation, reason string) {
	body, operation, _, reason = buildGraphQLField(in)
	return body, operation, reason
}

// buildGraphQLField is buildGraphQL that also names the field a problem is in: query, variables or operation_name.
func buildGraphQLField(in GraphQLInput) (body, operation, field, reason string) {
	name := ""
	if in.OperationName != nil {
		name = strings.TrimSpace(*in.OperationName)
	}
	if strings.TrimSpace(in.Query) == "" {
		return "", "", "query", "is required"
	}
	vars := bytes.TrimSpace(in.Variables)
	if len(vars) > 0 && string(vars) != "null" {
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(vars, &obj); err != nil {
			return "", "", "variables", "must be a JSON object, such as {\"id\": 42}"
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, vars); err != nil {
			return "", "", "variables", "must be a JSON object, such as {\"id\": 42}"
		}
		vars = compact.Bytes()
	} else {
		vars = nil
	}
	op, reason := graphqlOperation(in.Query, name)
	if reason != "" {
		field := "query"
		if strings.HasPrefix(reason, "has no operation named") || strings.HasPrefix(reason, "holds several operations") {
			field = "operation_name"
		}
		return "", "", field, reason
	}
	b, err := json.Marshal(graphqlRequest{Query: in.Query, OperationName: name, Variables: vars})
	if err != nil {
		return "", "", "query", "could not be encoded"
	}
	return string(b), op, "", ""
}

// graphqlFromBody reads a stored GraphQL body back into what the API shows. It returns nil when the body isn't one (which saving prevents).
func graphqlFromBody(body *string, operation string) *GraphQL {
	if body == nil {
		return nil
	}
	var r graphqlRequest
	if err := json.Unmarshal([]byte(*body), &r); err != nil {
		return nil
	}
	g := &GraphQL{Query: r.Query, Variables: r.Variables, Operation: operation}
	if r.OperationName != "" {
		g.OperationName = &r.OperationName
	}
	if len(g.Variables) == 0 {
		g.Variables = json.RawMessage("null")
	}
	return g
}

// input is the request again as a client would send it (to clone a monitor or keep a step).
func (g *GraphQL) input() *GraphQLInput {
	if g == nil {
		return nil
	}
	in := &GraphQLInput{Query: g.Query, OperationName: g.OperationName}
	if string(g.Variables) != "null" {
		in.Variables = g.Variables
	}
	return in
}

// classifyStoredGraphQL works out the operation of a GraphQL body already stored (an edit that keeps the request as it is).
func classifyStoredGraphQL(body *string) (operation, reason string) {
	g := graphqlFromBody(body, "")
	if g == nil {
		return "", "is not a GraphQL request"
	}
	name := ""
	if g.OperationName != nil {
		name = *g.OperationName
	}
	return graphqlOperation(g.Query, name)
}

// graphqlOperation finds the type of the operation a GraphQL document runs: the one called name, or its only operation. It is not a parser:
// it reads the document's top-level definitions, skipping comments and strings and everything inside brackets, which is all that takes. A
// query the server refuses fails its check, and testing the request in the form shows the server's own message.
//
// web/src/graphqlOperation.ts gives the same answers; both are tested with testdata/graphql_operations.json.
func graphqlOperation(doc, name string) (operation, reason string) {
	toks, reason := graphqlTokens(doc)
	if reason != "" {
		return "", reason
	}
	type op struct{ kind, name string }
	var ops []op
	for i := 0; i < len(toks); {
		t := toks[i]
		switch {
		case t == "{":
			ops = append(ops, op{kind: GraphQLQuery})
			i = skipBlock(toks, i)
		case t == "query" || t == "mutation" || t == "subscription" || t == "fragment":
			o := op{kind: t}
			i++
			if i < len(toks) && isGraphQLName(toks[i]) {
				o.name = toks[i]
				i++
			}
			// Variable definitions, a fragment's type condition and directives come before the selection set.
			for i < len(toks) && toks[i] != "{" {
				if toks[i] == "(" || toks[i] == "[" {
					if i = skipBlock(toks, i); i < 0 {
						return "", "isn't valid GraphQL: a bracket is never closed"
					}
					continue
				}
				if toks[i] == "}" || toks[i] == ")" || toks[i] == "]" {
					return "", "isn't valid GraphQL: a bracket is closed that was never opened"
				}
				i++
			}
			if i == len(toks) {
				return "", fmt.Sprintf("isn't valid GraphQL: the %s has no { … } of fields", t)
			}
			i = skipBlock(toks, i)
			if t != "fragment" {
				ops = append(ops, o)
			}
		case isGraphQLName(t):
			return "", "is a schema or another kind of GraphQL document, not a query or mutation"
		default:
			return "", "isn't valid GraphQL: expected query, mutation or {"
		}
		if i < 0 {
			return "", "isn't valid GraphQL: a bracket is never closed"
		}
	}

	var chosen *op
	switch {
	case name != "":
		for k := range ops {
			if ops[k].name == name {
				chosen = &ops[k]
				break
			}
		}
		if chosen == nil {
			return "", fmt.Sprintf("has no operation named %s", name)
		}
	case len(ops) == 0:
		return "", "has no query or mutation"
	case len(ops) > 1:
		return "", "holds several operations: choose the one to run"
	default:
		chosen = &ops[0]
	}
	if chosen.kind == "subscription" {
		return "", "is a subscription, which HawkEye can't check: it sends one request and reads one response"
	}
	return chosen.kind, ""
}

// skipBlock returns the index after the bracket opened at toks[i] is closed, or -1 when it never is.
func skipBlock(toks []string, i int) int {
	depth := 0
	for ; i < len(toks); i++ {
		switch toks[i] {
		case "{", "(", "[":
			depth++
		case "}", ")", "]":
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return -1
}

func isGraphQLName(t string) bool {
	if t == "" {
		return false
	}
	c := t[0]
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// graphqlTokens splits a document into names, brackets and other punctuation. Whitespace, commas and comments are dropped, and strings,
// numbers and variables become a placeholder token, so nothing written inside them can look like a definition.
func graphqlTokens(doc string) ([]string, string) {
	var toks []string
	doc = strings.TrimPrefix(doc, "\ufeff") // a byte order mark, which GraphQL ignores
	for i := 0; i < len(doc); {
		c := doc[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == ',':
			i++
		case c == '#':
			for i < len(doc) && doc[i] != '\n' && doc[i] != '\r' {
				i++
			}
		case strings.HasPrefix(doc[i:], `"""`):
			end := -1
			for j := i + 3; j+3 <= len(doc); j++ {
				if doc[j] == '\\' && strings.HasPrefix(doc[j+1:], `"""`) {
					j += 3
					continue
				}
				if strings.HasPrefix(doc[j:], `"""`) {
					end = j + 3
					break
				}
			}
			if end < 0 {
				return nil, "isn't valid GraphQL: a \"\"\" string is never closed"
			}
			toks = append(toks, `""`)
			i = end
		case c == '"':
			j := i + 1
			for j < len(doc) && doc[j] != '"' && doc[j] != '\n' {
				if doc[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(doc) || doc[j] != '"' {
				return nil, "isn't valid GraphQL: a string is never closed"
			}
			toks = append(toks, `""`)
			i = j + 1
		case isGraphQLName(string(c)):
			j := i + 1
			for j < len(doc) && (isGraphQLName(string(doc[j])) || (doc[j] >= '0' && doc[j] <= '9')) {
				j++
			}
			toks = append(toks, doc[i:j])
			i = j
		case c == '$':
			j := i + 1
			for j < len(doc) && (isGraphQLName(string(doc[j])) || (doc[j] >= '0' && doc[j] <= '9')) {
				j++
			}
			toks = append(toks, "$")
			i = j
		case c == '-' || (c >= '0' && c <= '9'):
			j := i + 1
			for j < len(doc) && strings.IndexByte("0123456789.eE+-", doc[j]) >= 0 {
				j++
			}
			toks = append(toks, "0")
			i = j
		default:
			toks = append(toks, string(c))
			i++
		}
	}
	return toks, ""
}

// MarshalJSON shows a GraphQL request once, as graphql: body stays the request as sent for the checker, and is null in the API.
func (m Monitor) MarshalJSON() ([]byte, error) {
	type plain Monitor
	p := plain(m)
	if p.GraphQL != nil {
		p.Body = nil
	}
	return json.Marshal(p)
}

// MarshalJSON does the same for a step of a multi-step check.
func (st Step) MarshalJSON() ([]byte, error) {
	type plain Step
	p := plain(st)
	if p.GraphQL != nil {
		p.Body = nil
	}
	return json.Marshal(p)
}
