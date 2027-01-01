package results

import (
	"hawkeye/internal/checks"
	"testing"
	"time"
)

func TestWantRecheck(t *testing.T) {
	const delay = 15 * time.Second
	// A first failure of a healthy, read-only monitor that counts, with its next check a minute away: re-checked.
	first := recheckFacts{setting: checks.RecheckAuto, readOnly: true, failed: true, counts: true, locationFailures: 1, untilNextCheck: time.Minute}
	if !wantRecheck(first, checks.Thresholds{Failure: 2, Recovery: 2}, delay) {
		t.Fatal("a first failure must be re-checked")
	}
	cases := map[string]struct {
		change    func(f *recheckFacts)
		threshold int
		delay     time.Duration
		want      bool
	}{
		"success of a healthy monitor":    {change: func(f *recheckFacts) { f.failed, f.locationSuccesses, f.locationFailures = false, 1, 0 }},
		"the re-check itself":             {change: func(f *recheckFacts) { f.fromRecheck = true }},
		"maintenance or a dropped region": {change: func(f *recheckFacts) { f.counts = false }},
		"second failure in a row":         {change: func(f *recheckFacts) { f.locationFailures = 2 }},
		"location already down":           {change: func(f *recheckFacts) { f.locationDown = true }},
		"monitor already down":            {change: func(f *recheckFacts) { f.monitorDown = true }},
		"off":                             {change: func(f *recheckFacts) { f.setting = checks.RecheckOff }},
		"auto with a write request":       {change: func(f *recheckFacts) { f.readOnly = false }},
		"always with a write request":     {change: func(f *recheckFacts) { f.readOnly, f.setting = false, checks.RecheckAlways }, want: true},
		"always and read-only":            {change: func(f *recheckFacts) { f.setting = checks.RecheckAlways }, want: true},
		"next check due about as soon":    {change: func(f *recheckFacts) { f.untilNextCheck = 30 * time.Second }},
		"next check just far enough":      {change: func(f *recheckFacts) { f.untilNextCheck = 31 * time.Second }, want: true},
		"one failure already confirms":    {change: func(*recheckFacts) {}, threshold: 1},
		"re-checks off for the install":   {change: func(*recheckFacts) {}, delay: -1},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := first
			c.change(&f)
			th, d := checks.Thresholds{Failure: 2, Recovery: 2}, delay
			if c.threshold != 0 {
				th.Failure = c.threshold
			}
			if c.delay != 0 {
				d = 0
			}
			if got := wantRecheck(f, th, d); got != c.want {
				t.Fatalf("wantRecheck = %v, want %v", got, c.want)
			}
		})
	}
}

func TestWantRecheckOnRecovery(t *testing.T) {
	const delay = 15 * time.Second
	th := checks.Thresholds{Failure: 2, Recovery: 2}
	// A first success of a down location on a down, read-only monitor, with its next check an hour away: re-checked, so the incident closes
	// in seconds rather than at the next check.
	first := recheckFacts{setting: checks.RecheckAuto, readOnly: true, counts: true, locationSuccesses: 1, locationDown: true, monitorDown: true,
		untilNextCheck: time.Hour}
	if !wantRecheck(first, th, delay) {
		t.Fatal("a first success of a down monitor must be re-checked")
	}
	cases := map[string]struct {
		change   func(f *recheckFacts)
		recovery int
		want     bool
	}{
		"the re-check itself":             {change: func(f *recheckFacts) { f.fromRecheck = true }},
		"maintenance or a dropped region": {change: func(f *recheckFacts) { f.counts = false }},
		"second success in a row":         {change: func(f *recheckFacts) { f.locationSuccesses = 2 }},
		"location already up":             {change: func(f *recheckFacts) { f.locationDown = false }},
		"monitor up, one location down":   {change: func(f *recheckFacts) { f.monitorDown = false }},
		"off":                             {change: func(f *recheckFacts) { f.setting = checks.RecheckOff }},
		"auto with a write request":       {change: func(f *recheckFacts) { f.readOnly = false }},
		"always with a write request":     {change: func(f *recheckFacts) { f.readOnly, f.setting = false, checks.RecheckAlways }, want: true},
		"next check due about as soon":    {change: func(f *recheckFacts) { f.untilNextCheck = 30 * time.Second }},
		"one success already confirms":    {change: func(*recheckFacts) {}, recovery: 1},
		"default recovery threshold":      {change: func(*recheckFacts) {}, recovery: -1, want: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := first
			c.change(&f)
			th := th
			switch {
			case c.recovery > 0:
				th.Recovery = c.recovery
			case c.recovery < 0:
				th.Recovery = 0 // unset: Normalized makes it 2
			}
			if got := wantRecheck(f, th, delay); got != c.want {
				t.Fatalf("wantRecheck = %v, want %v", got, c.want)
			}
		})
	}
	if wantRecheck(first, th, 0) {
		t.Fatal("re-checks off for the installation")
	}
}

func TestRecheckDelay(t *testing.T) {
	const base = 15 * time.Second
	cases := []struct {
		base, interval, want time.Duration
	}{
		{base, 30 * time.Second, 10 * time.Second}, // Agency's 30-second checks: confirmed after 10 to 40 s
		{base, time.Minute, base},                  // a third of the interval is longer than the delay: unchanged
		{base, time.Hour, base},
		{base, 45 * time.Second, base},
		{base, 15 * time.Second, 5 * time.Second},            // confirmed after 5 to 20 s
		{base, 9 * time.Second, 5 * time.Second},             // never below 5 s
		{5 * time.Second, 30 * time.Second, 5 * time.Second}, // a shorter installation delay is kept
		{0, 30 * time.Second, 0},                             // re-checks off stay off
	}
	for _, c := range cases {
		if got := recheckDelay(c.base, c.interval); got != c.want {
			t.Errorf("recheckDelay(%v, %v) = %v, want %v", c.base, c.interval, got, c.want)
		}
	}

	// A 30-second monitor's first failure, its next check about 28 s away: re-checked after 10 s, where a 15-second delay never fit.
	f := recheckFacts{setting: checks.RecheckAuto, readOnly: true, failed: true, counts: true, locationFailures: 1, untilNextCheck: 28 * time.Second}
	th := checks.Thresholds{Failure: 2, Recovery: 2}
	if !wantRecheck(f, th, recheckDelay(base, 30*time.Second)) || wantRecheck(f, th, base) {
		t.Fatal("a 30-second monitor's first failure must be re-checked after 10 s")
	}
	// A 15-second monitor's next check is about 13 s away: re-checked after 5 s, where 10 s would never fit.
	f.untilNextCheck = 13 * time.Second
	if !wantRecheck(f, th, recheckDelay(base, 15*time.Second)) || wantRecheck(f, th, 10*time.Second) {
		t.Fatal("a 15-second monitor's first failure must be re-checked after 5 s")
	}
	// After a check that waited out its 7-second timeout, the next scheduled check comes about as soon as a re-check would.
	f.untilNextCheck = 8 * time.Second
	if wantRecheck(f, th, recheckDelay(base, 15*time.Second)) {
		t.Fatal("a 15-second monitor's timeout is confirmed by its next scheduled check")
	}
}
