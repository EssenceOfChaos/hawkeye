package checkly

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"hawkeye/internal/checks"
	"hawkeye/internal/imports"
)

// kind names an assertion in a sentence. Never its value or property, which can be secrets; "" for a source we don't know.
func kind(a Assertion) string {
	if a.Regex != "" || a.Source == "TEXT_BODY" && a.Property != "" { // Checkly's CLI writes a text assertion's expression as its property
		return "regular expression"
	}
	return map[string]string{"STATUS_CODE": "status code", "JSON_BODY": "JSON body", "TEXT_BODY": "text body", "HEADERS": "header",
		"RESPONSE_TIME": "response time", "RESPONSE_CODE": "response code", "TEXT_ANSWER": "text answer", "JSON_ANSWER": "JSON answer",
		"RESPONSE_DATA": "response data"}[a.Source]
}

func dropped(text string) imports.Change {
	return imports.Change{Reason: imports.ReasonAssertionDropped, Text: text}
}

// drop is the change for an assertion HawkEye has no exact match for.
func drop(a Assertion) imports.Change {
	k := kind(a)
	if k == "" {
		return dropped("An assertion doesn't move: HawkEye doesn't know its kind.")
	}
	return dropped(fmt.Sprintf("A %s assertion doesn't move: HawkEye has no exact match for it.", k))
}

func dropAll(as []Assertion) []imports.Change {
	var out []imports.Change
	for _, a := range as {
		out = append(out, drop(a))
	}
	return out
}

// statusCodes turns the status assertions into the list of codes that meet all of them, and says which assertions it stands for. HawkEye's
// list accepts any of its codes, so it can't hold the assertions one by one. When no code meets them all, or the ones that do are too many to
// list, none move.
func statusCodes(as []Assertion, noRedirects bool) (codes []string, kept map[int]bool) {
	kept = map[int]bool{}
	var tests []func(code int) bool
	for i, a := range as {
		if a.Source != "STATUS_CODE" || a.Regex != "" {
			continue
		}
		want, err := strconv.Atoi(strings.TrimSpace(string(a.Target)))
		if err != nil {
			continue
		}
		switch a.Comparison {
		case "EQUALS":
			tests = append(tests, func(c int) bool { return c == want })
		case "NOT_EQUALS":
			tests = append(tests, func(c int) bool { return c != want })
		case "GREATER_THAN":
			tests = append(tests, func(c int) bool { return c > want })
		case "LESS_THAN":
			tests = append(tests, func(c int) bool { return c < want })
		default:
			continue
		}
		kept[i] = true
	}
	if len(tests) == 0 {
		return nil, nil
	}
	var classes, singles []string
	onlyRedirects := true
	for class := 1; class <= 5; class++ {
		var in []string
		for code := class * 100; code < class*100+100; code++ {
			ok := true
			for _, t := range tests {
				ok = ok && t(code)
			}
			if ok {
				in = append(in, strconv.Itoa(code))
			}
		}
		if len(in) > 0 && class != 3 {
			onlyRedirects = false
		}
		if len(in) == 100 {
			classes = append(classes, fmt.Sprintf("%dxx", class))
		} else {
			singles = append(singles, in...)
		}
	}
	codes = append(classes, singles...)
	// HawkEye follows redirects, so a monitor accepting only a redirect's status would always fail.
	if len(codes) == 0 || len(codes) > checks.MaxStatusCodes || noRedirects && onlyRedirects {
		return nil, nil
	}
	return codes, kept
}

// jsonOperators are the Checkly comparisons with an exact HawkEye match. NOT_NULL is apart: HawkEye's "exists" passes on null, so it becomes
// "isn't null", which also needs the value to be there. The rest (empty, null, has key, has value) have none, or treat a missing value
// differently.
var jsonOperators = map[string]string{
	"EQUALS": checks.OpEquals, "NOT_EQUALS": checks.OpNotEquals, "CONTAINS": checks.OpContains,
	"GREATER_THAN": checks.OpGreaterThan, "LESS_THAN": checks.OpLessThan,
}

// plainPath is the part of JSONPath that HawkEye reads the same way: keys and array indexes. Its parser takes some JSONPath syntax, such as *,
// for the name of a key, so it can't be the judge.
var plainPath = regexp.MustCompile(`^(\$\.?)?(\[\d+\]|[\p{L}\p{N}_-]+)(\.[\p{L}\p{N}_-]+|\[\d+\])*$`)

// bodyAssertion is the HawkEye assertion that checks exactly the same, if there is one.
func bodyAssertion(a Assertion) (checks.Assertion, bool) {
	v := string(a.Target)
	if a.Regex != "" || utf8.RuneCountInString(v) > 1000 {
		return checks.Assertion{}, false
	}
	switch a.Source {
	case "TEXT_BODY":
		if a.Property != "" || v == "" {
			return checks.Assertion{}, false
		}
		switch a.Comparison {
		case "CONTAINS":
			return checks.Assertion{Type: checks.AssertBodyContains, Value: v}, true
		case "NOT_CONTAINS":
			return checks.Assertion{Type: checks.AssertBodyNotContains, Value: v}, true
		}
	case "JSON_BODY":
		path := strings.TrimSpace(a.Property)
		if !plainPath.MatchString(path) || checks.ValidatePath(path) != nil || len(path) > 200 ||
			strings.HasSuffix(path, ".length") { // JSONPath's length of an array; HawkEye would look for a key
			return checks.Assertion{}, false
		}
		if a.Comparison == "NOT_NULL" {
			return checks.Assertion{Type: checks.AssertJSONPath, Path: path, Operator: checks.OpNotEquals, Value: "null"}, true
		}
		op, ok := jsonOperators[a.Comparison]
		if op == checks.OpGreaterThan || op == checks.OpLessThan {
			_, ok = checks.ParseNumber(v)
		}
		return checks.Assertion{Type: checks.AssertJSONPath, Path: path, Operator: op, Value: v}, ok
	}
	return checks.Assertion{}, false
}
