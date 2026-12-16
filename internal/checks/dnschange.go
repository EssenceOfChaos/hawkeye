package checks

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// DNS change alerts (docs/plan-dns-change-alerts.md): each DNS monitor keeps, per check location, the set of answers it accepts as normal (the
// baseline). A different set seen in DNSChangeConfirmations checks in a row is a confirmed change at that location; the store opens a change for
// the monitor once most of its locations have confirmed one. These are the rules for one location, kept free of the database so they can be
// tested on their own.

const (
	// DNSChangeConfirmations is how many checks in a row must see a different set before it counts as a change.
	DNSChangeConfirmations = 2
	// DNSPoolWindow is how long an A or AAAA answer stays in a location's pool of known addresses (rotation within it is not a change).
	DNSPoolWindow = 7 * 24 * time.Hour
	// DNSLearnPeriod is how long a new location learns A and AAAA addresses before comparing them, so a CDN's usual rotation is in the pool before
	// anything can alert (docs/plan-dns-rotation.md).
	DNSLearnPeriod = 24 * time.Hour
	// DNSRotationSets is how many new sets (answers with an address the location doesn't know) within DNSPoolWindow make the location rotating:
	// its new addresses then join the pool instead of alerting, until DNSPoolWindow passes without one. A hijack to one address is one new set.
	DNSRotationSets = 3
	// maxNewSets caps the new-set times kept: only their count up to DNSRotationSets and the latest one matter.
	maxNewSets = 10
	// MaxDNSAnswers and MaxDNSAnswerChars cap what is stored, so an unusual record can't bloat the tables.
	MaxDNSAnswers     = 20
	MaxDNSAnswerChars = 1000
)

// DNSLocation is one location's change-alert state.
type DNSLocation struct {
	Baseline     []string             // the accepted set (sorted); nil before the first answer
	Pending      []string             // a different set seen at the last check, not yet confirmed
	PendingCount int                  // how many checks in a row have seen Pending
	Last         []string             // the latest answers
	Changed      bool                 // this location has a confirmed change that nobody has accepted
	Seen         map[string]time.Time // A/AAAA pool: when each address was last seen
	LearnUntil   time.Time            // A/AAAA: until then every address joins the pool silently; zero for none
	NewSets      []time.Time          // A/AAAA: when each new set was seen, within DNSPoolWindow
	Rotating     bool                 // A/AAAA: new sets keep appearing, so new addresses join the pool instead of alerting
}

// DNSStep is what folding one answer changed at a location.
type DNSStep int

const (
	DNSSame        DNSStep = iota // nothing new
	DNSInitialized                // the first answer became the baseline (never alerts)
	DNSPending                    // a different set was seen, not yet confirmed
	DNSConfirmed                  // a different set was seen DNSChangeConfirmations times in a row
	DNSBack                       // a location with a confirmed change sees its baseline again
)

// NormalizeDNSAnswers sorts answers, drops duplicates and applies the caps.
func NormalizeDNSAnswers(answers []string) []string {
	out := make([]string, 0, min(len(answers), MaxDNSAnswers))
	for _, a := range answers {
		if utf8.RuneCountInString(a) > MaxDNSAnswerChars {
			a = string([]rune(a)[:MaxDNSAnswerChars])
		}
		out = append(out, a)
	}
	slices.Sort(out)
	out = slices.Compact(out)
	if len(out) > MaxDNSAnswers {
		out = out[:MaxDNSAnswers]
	}
	return out
}

// pooled reports whether a record type tolerates rotation: A and AAAA, unless the monitor is strict.
func pooled(recordType string, strict bool) bool {
	return !strict && (recordType == RecordA || recordType == RecordAAAA)
}

// FoldDNS folds one successful lookup's answers (already normalized) into a location's state. For A and AAAA (not strict) the set counts as the
// same while every address is in the location's pool: the baseline plus addresses seen in the last DNSPoolWindow. While the location is learning
// (its first DNSLearnPeriod) or rotating (DNSRotationSets new sets within DNSPoolWindow), new addresses join the pool instead; a change already
// confirmed stays for the customer to accept. Everything else is compared exactly.
func FoldDNS(s DNSLocation, answers []string, recordType string, strict bool, now time.Time) (DNSLocation, DNSStep) {
	s.Last = answers
	// A copy: the caller's state is left as it was (the store only saves the result).
	s.Seen = maps.Clone(s.Seen)
	if s.Seen == nil {
		s.Seen = map[string]time.Time{}
	}
	pool := pooled(recordType, strict)
	if s.Baseline == nil {
		s.Baseline, s.Pending, s.PendingCount, s.Changed = answers, nil, 0, false
		s.NewSets, s.Rotating, s.LearnUntil = nil, false, time.Time{}
		if pool {
			for _, a := range answers {
				s.Seen[a] = now
			}
			s.LearnUntil = now.Add(DNSLearnPeriod)
		}
		return s, DNSInitialized
	}
	// Forget addresses not seen within the window, except the baseline's.
	for a, at := range s.Seen {
		if now.Sub(at) > DNSPoolWindow && !slices.Contains(s.Baseline, a) {
			delete(s.Seen, a)
		}
	}
	unknown := func(a string) bool {
		_, known := s.Seen[a]
		return !known && !slices.Contains(s.Baseline, a)
	}
	if !pool {
		// A monitor made strict (or another record type) compares exactly: nothing to learn or rotate.
		s.NewSets, s.Rotating, s.LearnUntil = nil, false, time.Time{}
	} else {
		s.NewSets = slices.DeleteFunc(slices.Clone(s.NewSets), func(at time.Time) bool { return now.Sub(at) > DNSPoolWindow })
		// A set seen again while it waits for confirmation is the same new set, not another one.
		if slices.ContainsFunc(answers, unknown) && !slices.Equal(answers, s.Pending) {
			s.NewSets = append(s.NewSets, now)
			if len(s.NewSets) > maxNewSets {
				s.NewSets = s.NewSets[len(s.NewSets)-maxNewSets:]
			}
		}
		switch {
		case len(s.NewSets) >= DNSRotationSets:
			s.Rotating = true
		case len(s.NewSets) == 0:
			s.Rotating = false
		}
		if s.Rotating || now.Before(s.LearnUntil) {
			for _, a := range answers {
				s.Seen[a] = now
			}
			s.Pending, s.PendingCount = nil, 0
			return s, DNSSame
		}
	}
	same := slices.Equal(answers, s.Baseline)
	if pool && !same {
		same = !slices.ContainsFunc(answers, unknown)
	}
	if same {
		if pool {
			for _, a := range answers {
				s.Seen[a] = now
			}
		}
		s.Pending, s.PendingCount = nil, 0
		if s.Changed {
			s.Changed = false
			return s, DNSBack
		}
		return s, DNSSame
	}
	if slices.Equal(answers, s.Pending) {
		s.PendingCount++
	} else {
		s.Pending, s.PendingCount = answers, 1
	}
	if s.PendingCount >= DNSChangeConfirmations && !s.Changed {
		s.Changed = true
		return s, DNSConfirmed
	}
	if s.Changed {
		return s, DNSSame // still changed; the open change already says so
	}
	return s, DNSPending
}

// AcceptDNS makes the location's latest answers its baseline: the change was intended.
func AcceptDNS(s DNSLocation, recordType string, strict bool, now time.Time) DNSLocation {
	if s.Last != nil {
		s.Baseline = s.Last
	}
	s.Pending, s.PendingCount, s.Changed = nil, 0, false
	if pooled(recordType, strict) {
		s.Seen = maps.Clone(s.Seen)
		if s.Seen == nil {
			s.Seen = map[string]time.Time{}
		}
		for _, a := range s.Baseline {
			s.Seen[a] = now
		}
	}
	return s
}

// DescribeDNSChange says what changed in a few words, for the history list: "mail.example.com → mx.other.net", or "1 address added".
func DescribeDNSChange(before, after []string) string {
	if len(before) == 1 && len(after) == 1 {
		return before[0] + " → " + after[0]
	}
	var added, removed int
	for _, a := range after {
		if !slices.Contains(before, a) {
			added++
		}
	}
	for _, b := range before {
		if !slices.Contains(after, b) {
			removed++
		}
	}
	var parts []string
	if added > 0 {
		parts = append(parts, plural(added, "answer")+" added")
	}
	if removed > 0 {
		parts = append(parts, plural(removed, "answer")+" removed")
	}
	if len(parts) == 0 {
		return "answers reordered"
	}
	return strings.Join(parts, ", ")
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}
