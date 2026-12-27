package checkly

import (
	"regexp"
	"slices"
	"strings"
)

// vars are the variables a check can use, by name.
type vars map[string]Variable

// newVars overlays the account's variables with a check's own, which hold its group's. The first of a repeated name wins: Checkly lists what
// is closest to the check first.
func newVars(account, own []Variable) vars {
	v := vars{}
	for _, x := range account {
		v[x.Key] = x
	}
	mine := map[string]bool{}
	for _, x := range own {
		if !mine[x.Key] {
			mine[x.Key] = true
			v[x.Key] = x
		}
	}
	return v
}

// fillState is what filling in a text took, the worst last.
type fillState int

const (
	filled    fillState = iota
	sensitive           // a locked variable was used, so the text is a credential
	missing             // a secret was used, whose value Checkly doesn't give
	unknown             // a built-in, a helper or an undefined name was used
)

// fill replaces the variables in s with their values. A missing one leaves nothing in its place; an unknown one stays as it is written.
func (v vars) fill(s string) (out string, st fillState) {
	f := &filler{vars: v}
	marked := f.mark(s)
	out, lost := f.reveal(marked)
	switch {
	case len(f.unknown) > 0:
		return out, unknown
	case lost:
		return out, missing
	case f.hides(marked):
		return out, sensitive
	}
	return out, filled
}

// filler fills in the texts of one check in two steps, so its address can be taken apart, and shown, without its credentials. mark puts in
// ordinary values and leaves a marker where a locked or secret one goes; then reveal gives the full text, for Secrets only, and strip gives
// the text without them, for the preview.
type filler struct {
	vars    vars
	hidden  []Variable // marker n stands for hidden[n]
	unknown []string   // as written, without the braces
}

// Markers are private use characters, which no address, header or script needs.
const (
	firstMarker = '\ue000'
	lastMarker  = '\uf8ff'
)

var (
	reference    = regexp.MustCompile(`(?s)\{\{\{(.*?)\}\}\}|\{\{(.*?)\}\}`)
	variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)
)

func isMarker(r rune) bool { return r >= firstMarker && r <= lastMarker }

// mark goes over s once: a value that looks like a reference is not filled in again.
func (f *filler) mark(s string) string {
	return reference.ReplaceAllStringFunc(f.strip(s), func(ref string) string {
		name := strings.TrimSpace(strings.Trim(ref, "{}"))
		x, ok := f.vars[name]
		if !ok {
			f.unknown = append(f.unknown, name)
			return ref
		}
		if !x.Secret && !x.Locked && x.Value != nil {
			return f.strip(*x.Value)
		}
		i := slices.IndexFunc(f.hidden, func(h Variable) bool { return h.Key == name })
		if i < 0 {
			i = len(f.hidden)
			f.hidden = append(f.hidden, x)
		}
		return string(firstMarker + rune(i))
	})
}

func (f *filler) hides(marked string) bool { return strings.ContainsFunc(marked, isMarker) }

// strip leaves the hidden values out.
func (f *filler) strip(marked string) string {
	return strings.Map(func(r rune) rune {
		if isMarker(r) {
			return -1
		}
		return r
	}, marked)
}

// reveal puts the hidden values in. lost says one wasn't there to put in.
func (f *filler) reveal(marked string) (full string, lost bool) {
	var b strings.Builder
	for _, r := range marked {
		switch {
		case !isMarker(r):
			b.WriteRune(r)
		case f.hidden[r-firstMarker].Secret || f.hidden[r-firstMarker].Value == nil:
			lost = true
		default:
			b.WriteString(*f.hidden[r-firstMarker].Value)
		}
	}
	return b.String(), lost
}

// names are the hidden variables the texts use, for a sentence: "A and B".
func (f *filler) names(marked ...string) string {
	var out []string
	for _, r := range strings.Join(marked, "") {
		if isMarker(r) && !slices.Contains(out, f.hidden[r-firstMarker].Key) {
			out = append(out, f.hidden[r-firstMarker].Key)
		}
	}
	return and(out)
}

func and(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// whyUnknown says which variables stop a check from moving. Only a plain name is shown: a helper's text can hold anything.
func (f *filler) whyUnknown(refused bool) string {
	var names []string
	for _, n := range f.unknown {
		if variableName.MatchString(n) && !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	switch {
	case len(names) == 0:
		return "It uses one of Checkly's built-in variables or helper functions, which HawkEye doesn't have."
	case refused:
		return "It uses " + and(names) + ", and this key couldn't read your variables."
	}
	return "It uses " + and(names) + ", which isn't among your variables in Checkly."
}

// camelCase finds where a new word starts: authToken, APIToken.
var camelCase = regexp.MustCompile(`([a-z0-9])([A-Z])|([A-Z])([A-Z][a-z])`)

// namesCredential reports whether a header or query parameter of this name usually holds a credential: by its last word, or by how
// that ends when it runs its words together (sessiontoken).
func namesCredential(name string) bool {
	n := camelCase.ReplaceAllString(strings.TrimSpace(name), "$1$3-$2$4")
	n = strings.ReplaceAll(strings.ToLower(n), "_", "-")
	last := n[strings.LastIndexByte(n, '-')+1:]
	switch last {
	case "token", "key", "secret", "auth", "authorization", "cookie", "password", "passwd", "pwd", "pass", "sig", "signature", "jwt",
		"credential", "credentials":
		return true
	}
	return slices.ContainsFunc([]string{"token", "secret", "password", "apikey", "accesskey", "secretkey", "privatekey", "subscriptionkey"},
		func(end string) bool { return strings.HasSuffix(last, end) })
}
