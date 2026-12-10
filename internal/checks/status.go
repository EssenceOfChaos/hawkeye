package checks

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// MaxStatusCodes is how many entries an expected-status list may have.
const MaxStatusCodes = 10

// StatusCodes are the HTTP statuses a check accepts: exact codes ("200", "401") and whole classes ("2xx"). Empty means the default rule, any
// status below 400. A list is kept normalized by ParseStatusCodes: classes first, then codes in order, lower case, no duplicates, and no code its
// class already covers.
type StatusCodes []string

// ParseStatusCodes normalizes what a person or a client sent. bad is a field message when an entry is not a code from 100 to 599 or a class
// from 1xx to 5xx, or when there are too many.
func ParseStatusCodes(in []string) (StatusCodes, string) {
	if len(in) > MaxStatusCodes {
		return nil, "must be at most 10 codes"
	}
	var classes, codes []string
	for _, raw := range in {
		e := strings.ToLower(strings.TrimSpace(raw))
		switch {
		case isClass(e):
			classes = append(classes, e)
		case isCode(e):
			codes = append(codes, e)
		default:
			return nil, "must be a status code from 100 to 599, or a class such as 2xx"
		}
	}
	slices.Sort(classes)
	slices.Sort(codes) // three digits each, so text order is number order
	out := StatusCodes(slices.Compact(classes))
	for _, c := range slices.Compact(codes) {
		if !slices.Contains(out, c[:1]+"xx") {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return nil, ""
	}
	return out, ""
}

func isClass(e string) bool { return len(e) == 3 && e[0] >= '1' && e[0] <= '5' && e[1:] == "xx" }

func isCode(e string) bool {
	n, err := strconv.Atoi(e)
	return err == nil && len(e) == 3 && n >= 100 && n <= 599
}

// StatusCodesFrom reads a stored monitor or step: the list when there is one, otherwise the single code of rows saved before lists existed.
func StatusCodesFrom(single *int, list []string) StatusCodes {
	if len(list) > 0 {
		return StatusCodes(list)
	}
	if single != nil {
		return StatusCodes{strconv.Itoa(*single)}
	}
	return nil
}

// Match reports whether code passes: in the list, or below 400 when there is no list.
func (s StatusCodes) Match(code int) bool {
	if len(s) == 0 {
		return code < 400
	}
	exact := strconv.Itoa(code)
	for _, e := range s {
		if e == exact || isClass(e) && e[0] == exact[0] && len(exact) == 3 {
			return true
		}
	}
	return false
}

// Single is the one exact code, for the expected_status_code column and API field that older readers use; nil for no list, several entries or
// a class.
func (s StatusCodes) Single() *int {
	if len(s) != 1 || isClass(s[0]) {
		return nil
	}
	n, _ := strconv.Atoi(s[0])
	return &n
}

// Words lists the entries as a sentence ends them: "200", "200 or 401", "2xx, 401 or 403".
func (s StatusCodes) Words() string {
	if len(s) <= 1 {
		return strings.Join(s, "")
	}
	return strings.Join(s[:len(s)-1], ", ") + " or " + s[len(s)-1]
}

// MarshalJSON writes no statuses as [] rather than null, so API clients always get a list.
func (c StatusCodes) MarshalJSON() ([]byte, error) {
	if c == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]string(c))
}
