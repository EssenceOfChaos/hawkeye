package checks

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func fold(t *testing.T, s DNSLocation, answers []string, rt string, strict bool, at time.Time) (DNSLocation, DNSStep) {
	t.Helper()
	return FoldDNS(s, NormalizeDNSAnswers(answers), rt, strict, at)
}

func TestTheFirstAnswerBecomesTheBaselineSilently(t *testing.T) {
	s, step := fold(t, DNSLocation{}, []string{"mx2.example.com", "mx1.example.com"}, RecordMX, false, time.Now())
	if step != DNSInitialized || strings.Join(s.Baseline, ",") != "mx1.example.com,mx2.example.com" {
		t.Fatalf("%v %v", step, s.Baseline)
	}
}

func TestAChangeNeedsTwoChecksInARow(t *testing.T) {
	now := time.Now()
	s, _ := fold(t, DNSLocation{}, []string{"mail.example.com"}, RecordMX, false, now)
	// Order and duplicates don't matter.
	if _, step := fold(t, s, []string{"mail.example.com", "mail.example.com"}, RecordMX, false, now); step != DNSSame {
		t.Fatalf("same set: %v", step)
	}
	// A one-off odd answer is forgotten.
	s, step := fold(t, s, []string{"mx.other.net"}, RecordMX, false, now)
	if step != DNSPending {
		t.Fatalf("first sighting: %v", step)
	}
	s, step = fold(t, s, []string{"mail.example.com"}, RecordMX, false, now)
	if step != DNSSame || s.Pending != nil {
		t.Fatalf("back before confirming: %v %v", step, s.Pending)
	}
	// Two in a row confirm it, once.
	s, _ = fold(t, s, []string{"mx.other.net"}, RecordMX, false, now)
	s, step = fold(t, s, []string{"mx.other.net"}, RecordMX, false, now)
	if step != DNSConfirmed || !s.Changed {
		t.Fatalf("confirmed: %v", step)
	}
	if _, step = fold(t, s, []string{"mx.other.net"}, RecordMX, false, now); step != DNSSame {
		t.Fatalf("a confirmed change isn't confirmed again: %v", step)
	}
	// Going back to the baseline is reported, so the open change can close as reverted.
	s, step = fold(t, s, []string{"mail.example.com"}, RecordMX, false, now)
	if step != DNSBack || s.Changed {
		t.Fatalf("back: %v", step)
	}
}

func TestAddressesRotatingWithinThePoolAreNotAChange(t *testing.T) {
	start := time.Now()
	s, _ := fold(t, DNSLocation{}, []string{"203.0.113.1", "203.0.113.2"}, RecordA, false, start)
	now := start.Add(DNSLearnPeriod + time.Minute) // past the learning period
	// The CDN hands out another address; once seen twice in a row it's a change.
	s, _ = fold(t, s, []string{"203.0.113.3"}, RecordA, false, now)
	s, step := fold(t, s, []string{"203.0.113.3"}, RecordA, false, now)
	if step != DNSConfirmed {
		t.Fatalf("a never-seen address: %v", step)
	}
	s = AcceptDNS(s, RecordA, false, now)
	// After accepting, every address seen so far is known: rotating among them is fine.
	for _, set := range [][]string{{"203.0.113.1"}, {"203.0.113.2", "203.0.113.3"}, {"203.0.113.1", "203.0.113.3"}} {
		if _, step := fold(t, s, set, RecordA, false, now.Add(time.Hour)); step != DNSSame {
			t.Fatalf("%v within the pool: %v", set, step)
		}
	}
	// An address not seen for longer than the window leaves the pool (unless it's in the baseline).
	later := now.Add(DNSPoolWindow + time.Hour)
	s.Baseline = []string{"203.0.113.3"}
	if _, step := fold(t, s, []string{"203.0.113.1"}, RecordA, false, later); step != DNSPending {
		t.Fatalf("an address gone from the pool: %v", step)
	}
	// Strict monitors compare exactly.
	if _, step := fold(t, s, []string{"203.0.113.3", "203.0.113.1"}, RecordA, true, now); step != DNSPending {
		t.Fatalf("strict: %v", step)
	}
}

func TestANewLocationLearnsAddressesForADay(t *testing.T) {
	start := time.Now()
	s, _ := fold(t, DNSLocation{}, []string{"203.0.113.1"}, RecordA, false, start)
	if !s.LearnUntil.Equal(start.Add(DNSLearnPeriod)) {
		t.Fatalf("learn until %v", s.LearnUntil)
	}
	// During the first day new addresses join the pool, however often they're seen.
	for i, set := range [][]string{{"203.0.113.2", "203.0.113.4"}, {"203.0.113.2", "203.0.113.4"}, {"203.0.113.2"}} {
		var step DNSStep
		s, step = fold(t, s, set, RecordA, false, start.Add(time.Duration(i+1)*time.Hour))
		if step != DNSSame || s.Changed {
			t.Fatalf("%v while learning: %v", set, step)
		}
	}
	// Afterwards they're known, and a never-seen one is compared again.
	after := start.Add(DNSLearnPeriod + time.Minute)
	if _, step := fold(t, s, []string{"203.0.113.2", "203.0.113.4"}, RecordA, false, after); step != DNSSame {
		t.Fatalf("learned addresses: %v", step)
	}
	if _, step := fold(t, s, []string{"198.51.100.9"}, RecordA, false, after); step != DNSPending {
		t.Fatalf("a new address after learning: %v", step)
	}
	// A CDN seen handing out new sets during the first day is already known to rotate when the day ends.
	c, _ := fold(t, DNSLocation{}, []string{"203.0.113.1"}, RecordA, false, start)
	for i := range DNSRotationSets {
		c, _ = fold(t, c, []string{"198.51.100." + strconv.Itoa(i+1)}, RecordA, false, start.Add(time.Duration(i+1)*time.Hour))
	}
	if _, step := fold(t, c, []string{"198.51.100.50"}, RecordA, false, after); !c.Rotating || step != DNSSame {
		t.Fatalf("rotating after learning %v: %v", c.Rotating, step)
	}
	// Mail, name server and text records don't learn: they're compared exactly from the start.
	mx, _ := fold(t, DNSLocation{}, []string{"mail.example.com"}, RecordMX, false, start)
	if !mx.LearnUntil.IsZero() {
		t.Fatalf("MX learns until %v", mx.LearnUntil)
	}
	if _, step := fold(t, mx, []string{"mx.other.net"}, RecordMX, false, start.Add(time.Minute)); step != DNSPending {
		t.Fatalf("MX during the first day: %v", step)
	}
	// Strict monitors don't learn either.
	strict, _ := fold(t, DNSLocation{}, []string{"203.0.113.1"}, RecordA, true, start)
	if _, step := fold(t, strict, []string{"203.0.113.2"}, RecordA, true, start.Add(time.Minute)); step != DNSPending {
		t.Fatalf("strict during the first day: %v", step)
	}
}

func TestALocationWhoseAddressesKeepChangingIsRotating(t *testing.T) {
	start := time.Now()
	s, _ := fold(t, DNSLocation{}, []string{"203.0.113.1"}, RecordA, false, start)
	now := start.Add(DNSLearnPeriod + time.Minute)
	at := func(m int) time.Time { return now.Add(time.Duration(m) * time.Minute) }
	// A hijack to one address is one new set: confirmed as usual, and the location isn't rotating.
	h, _ := fold(t, s, []string{"192.0.2.66"}, RecordA, false, at(0))
	h, step := fold(t, h, []string{"192.0.2.66"}, RecordA, false, at(1))
	if step != DNSConfirmed || h.Rotating || len(h.NewSets) != 1 {
		t.Fatalf("one new set: %v rotating %v sets %d", step, h.Rotating, len(h.NewSets))
	}
	// A CDN handing out a new set each time: the third within the window makes it rotating, and nothing is confirmed.
	for i, set := range [][]string{{"198.51.100.1"}, {"198.51.100.2"}, {"198.51.100.3"}} {
		s, step = fold(t, s, set, RecordA, false, at(i))
		if step == DNSConfirmed {
			t.Fatalf("%v confirmed", set)
		}
	}
	if !s.Rotating || s.Pending != nil {
		t.Fatalf("rotating %v pending %v", s.Rotating, s.Pending)
	}
	// While rotating, new addresses join the pool instead of alerting, and the earlier ones are known too.
	for i, set := range [][]string{{"198.51.100.4"}, {"198.51.100.4"}, {"198.51.100.3"}} {
		s, step = fold(t, s, set, RecordA, false, at(10+i))
		if step != DNSSame {
			t.Fatalf("%v while rotating: %v", set, step)
		}
	}
	if _, known := s.Seen["198.51.100.4"]; !known {
		t.Fatal("a rotating location's new address isn't in its pool")
	}
	// Once the window passes without a new set it stops rotating, keeping what it learned.
	quiet := at(13).Add(DNSPoolWindow + time.Minute)
	s, step = fold(t, s, []string{"203.0.113.1"}, RecordA, false, quiet)
	if step != DNSSame || s.Rotating {
		t.Fatalf("after a quiet week: %v rotating %v", step, s.Rotating)
	}
	if _, step := fold(t, s, []string{"192.0.2.66"}, RecordA, false, quiet.Add(time.Minute)); step != DNSPending {
		t.Fatalf("a new address after rotating stopped: %v", step)
	}
	// Strict monitors never rotate.
	st, _ := fold(t, DNSLocation{}, []string{"203.0.113.1"}, RecordA, true, start)
	for i := range 5 {
		st, _ = fold(t, st, []string{"198.51.100." + strconv.Itoa(10+i)}, RecordA, true, at(i))
	}
	if st.Rotating || len(st.NewSets) != 0 {
		t.Fatalf("strict rotating %v sets %d", st.Rotating, len(st.NewSets))
	}
	// A rotating monitor made strict forgets it.
	rot := DNSLocation{Baseline: []string{"203.0.113.1"}, Rotating: true, NewSets: []time.Time{quiet, quiet, quiet}, LearnUntil: quiet.Add(time.Hour)}
	if made, _ := fold(t, rot, []string{"203.0.113.1"}, RecordA, true, quiet); made.Rotating || !made.LearnUntil.IsZero() || made.NewSets != nil {
		t.Fatalf("made strict: rotating %v", made.Rotating)
	}
}

func TestAChangeConfirmedBeforeRotatingStaysOpen(t *testing.T) {
	start := time.Now()
	s, _ := fold(t, DNSLocation{}, []string{"203.0.113.1"}, RecordA, false, start)
	now := start.Add(DNSLearnPeriod + time.Minute)
	s, _ = fold(t, s, []string{"198.51.100.1"}, RecordA, false, now)
	s, step := fold(t, s, []string{"198.51.100.1"}, RecordA, false, now.Add(time.Minute))
	if step != DNSConfirmed {
		t.Fatalf("confirmed: %v", step)
	}
	s, _ = fold(t, s, []string{"198.51.100.2"}, RecordA, false, now.Add(2*time.Minute))
	s, step = fold(t, s, []string{"198.51.100.3"}, RecordA, false, now.Add(3*time.Minute))
	if !s.Rotating || !s.Changed || step != DNSSame {
		t.Fatalf("rotating %v changed %v step %v", s.Rotating, s.Changed, step)
	}
	// Seeing the old address again doesn't send an untrue "changed back": the customer accepts the change.
	if s2, step := fold(t, s, []string{"203.0.113.1"}, RecordA, false, now.Add(4*time.Minute)); step != DNSSame || !s2.Changed {
		t.Fatalf("back while rotating: %v changed %v", step, s2.Changed)
	}
	// Accepting keeps the location rotating.
	if a := AcceptDNS(s, RecordA, false, now.Add(5*time.Minute)); a.Changed || !a.Rotating {
		t.Fatalf("accepted: changed %v rotating %v", a.Changed, a.Rotating)
	}
}

func TestNormalizeDNSAnswersCaps(t *testing.T) {
	var many []string
	for i := range 30 {
		many = append(many, string(rune('a'+i%26))+string(rune('a'+i/26))+strings.Repeat("x", 1200))
	}
	got := NormalizeDNSAnswers(many)
	if len(got) != MaxDNSAnswers || len([]rune(got[0])) != MaxDNSAnswerChars {
		t.Fatalf("%d answers, first %d characters", len(got), len([]rune(got[0])))
	}
}

func TestDescribeDNSChange(t *testing.T) {
	for _, c := range []struct {
		before, after []string
		want          string
	}{
		{[]string{"mail.example.com"}, []string{"mx.other.net"}, "mail.example.com → mx.other.net"},
		{[]string{"a", "b"}, []string{"a", "b", "c"}, "1 answer added"},
		{[]string{"a", "b"}, []string{"c"}, "1 answer added, 2 answers removed"},
	} {
		if got := DescribeDNSChange(c.before, c.after); got != c.want {
			t.Errorf("%v → %v: %q, want %q", c.before, c.after, got, c.want)
		}
	}
}
