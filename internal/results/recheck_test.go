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
