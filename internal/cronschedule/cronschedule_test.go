package cronschedule

import (
	"strings"
	"testing"
	"time"
)

func mustParse(t *testing.T, expr, tz string) *Schedule {
	t.Helper()
	s, err := Parse(expr, tz)
	if err != nil {
		t.Fatalf("%s in %q: %v", expr, tz, err)
	}
	return s
}

func at(t *testing.T, tz string, y int, mo time.Month, d, h, mi int) time.Time {
	t.Helper()
	loc, err := Location(tz)
	if err != nil {
		t.Fatal(err)
	}
	return time.Date(y, mo, d, h, mi, 0, 0, loc)
}

func TestParseReadsKubernetesCronAndExplainsMistakes(t *testing.T) {
	for _, ok := range []string{"0 9 * * 1-5", "*/15 * * * *", "0 3 1 * *", "30 2 * JAN-MAR MON,FRI", "@daily", "@hourly", "@weekly", "@monthly", "@yearly",
		"  0   9 * * *  "} {
		if _, err := Parse(ok, "America/New_York"); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for expr, want := range map[string]string{
		"":                                     "enter a cron expression",
		"0 9 * *":                              "five fields",
		"0 0 9 * * *":                          "five fields",
		"61 * * * *":                           "can read",
		"@every 5m":                            "choose “Every”",
		"CRON_TZ=Europe/London 0 9 * * *":      "time zone separately",
		strings.Repeat("1,", 60) + "1 * * * *": "at most 100",
	} {
		_, err := Parse(expr, "")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", expr, err, want)
		}
	}
	for _, tz := range []string{"Mars/Olympus", "Local", "America/New York"} {
		if _, err := Parse("0 9 * * *", tz); err == nil || !strings.Contains(err.Error(), "time zone") {
			t.Errorf("%q: %v", tz, err)
		}
	}
}

func TestCheckRefusesSchedulesThatNeverRunAndReturnsTheShortestGap(t *testing.T) {
	from := at(t, "UTC", 2027, 1, 4, 12, 0)
	for expr, want := range map[string]time.Duration{
		"0 9 * * 1-5":  24 * time.Hour, // weekday to weekday; the weekend gap is longer
		"*/15 * * * *": 15 * time.Minute,
		"* * * * *":    time.Minute,
		"0 0 1 * *":    28 * 24 * time.Hour, // February
		"@yearly":      365 * 24 * time.Hour,
	} {
		got, err := mustParse(t, expr, "").Check(from)
		if err != nil || got != want {
			t.Errorf("%q: got %v, %v; want %v", expr, got, err, want)
		}
	}
	// February 30th never comes, and the next February 29th (2028) is more than 400 days away.
	for _, never := range []string{"0 0 30 2 *", "0 0 29 2 *"} {
		if _, err := mustParse(t, never, "").Check(from); err == nil || !strings.Contains(err.Error(), "never runs") {
			t.Errorf("%q: %v", never, err)
		}
	}
}

// When clocks go back, a fixed-hour job runs once (at the first 1:30), and an every-hour job runs in both copies of the hour. When they go forward,
// the skipped run isn't expected that day.
func TestClockChangesFollowCron(t *testing.T) {
	for _, tz := range []string{"America/New_York", "Europe/London"} {
		var back, forward time.Time // the clock-change days of 2027
		if tz == "America/New_York" {
			back, forward = at(t, tz, 2027, 11, 6, 12, 0), at(t, tz, 2027, 3, 13, 12, 0)
		} else {
			back, forward = at(t, tz, 2027, 10, 30, 12, 0), at(t, tz, 2027, 3, 27, 12, 0)
		}
		daily := mustParse(t, "30 1 * * *", tz)
		// The same whatever zone the caller's times are in: the sweeper's come from the database and the server's clock, in UTC.
		for _, from := range []time.Time{back, back.UTC()} {
			runs := daily.NextRuns(from, 3)
			for i := 1; i < len(runs); i++ {
				if gap := runs[i].Sub(runs[i-1]); gap < 23*time.Hour {
					t.Errorf("%s from %v: a 1:30 job runs twice when clocks go back: %v", tz, from.Location(), runs)
				}
			}
		}
		half := mustParse(t, "*/30 * * * *", tz)
		var ones int
		for _, r := range half.NextRuns(back.Add(12*time.Hour), 10) {
			if r.Hour() == 1 {
				ones++
			}
		}
		if ones != 4 {
			t.Errorf("%s: an every-30-minutes job runs %d times in the repeated hour, want 4", tz, ones)
		}
		// Spring: the 1:30 (London) or 2:30 (New York) run falls in the skipped hour; the next expected run is the following day's.
		skipped := "30 2 * * *"
		if tz == "Europe/London" {
			skipped = "30 1 * * *"
		}
		n := mustParse(t, skipped, tz).Next(forward)
		if n.Day() != forward.Day()+2 {
			t.Errorf("%s: after the spring change the next %s run is %v", tz, skipped, n)
		}
	}
}

func TestMonthEnds(t *testing.T) {
	s := mustParse(t, "0 0 31 * *", "UTC")
	runs := s.NextRuns(at(t, "UTC", 2027, 1, 31, 12, 0), 3)
	want := []time.Month{3, 5, 7}
	for i, r := range runs {
		if r.Month() != want[i] || r.Day() != 31 {
			t.Errorf("runs %v", runs)
		}
	}
}

func TestDeadlines(t *testing.T) {
	ny := "America/New_York"
	weekdays := Expect{Grace: 30 * time.Minute, Schedule: mustParse(t, "0 9 * * 1-5", ny), Period: 24 * time.Hour}

	// Friday's 9:00 run pings at 9:00:05: next due Monday 9:30.
	fri := at(t, ny, 2027, 1, 8, 9, 0).Add(5 * time.Second)
	if got, want := weekdays.Deadline(fri), at(t, ny, 2027, 1, 11, 9, 30); !got.Equal(want) {
		t.Errorf("after Friday's run: %v, want %v", got, want)
	}
	// A ping 20 seconds early counts for the run it's early for.
	early := at(t, ny, 2027, 1, 7, 9, 0).Add(-20 * time.Second)
	if got, want := weekdays.Deadline(early), at(t, ny, 2027, 1, 8, 9, 30); !got.Equal(want) {
		t.Errorf("an early ping: %v, want %v", got, want)
	}
	// Friday was missed (due 9:30): next due Monday 9:30, not Saturday.
	if got, want := weekdays.AfterMiss(at(t, ny, 2027, 1, 8, 9, 30)), at(t, ny, 2027, 1, 11, 9, 30); !got.Equal(want) {
		t.Errorf("after a missed Friday: %v, want %v", got, want)
	}

	period := Expect{Period: time.Hour, Grace: 10 * time.Minute}
	from := at(t, "UTC", 2027, 1, 8, 9, 0)
	if got := period.Deadline(from); !got.Equal(from.Add(70 * time.Minute)) {
		t.Errorf("period deadline %v", got)
	}
	if got := period.AfterMiss(from.Add(70 * time.Minute)); !got.Equal(from.Add(130 * time.Minute)) {
		t.Errorf("period after miss %v", got)
	}
}

func TestForFallsBackToThePeriodWhenTheScheduleNoLongerParses(t *testing.T) {
	bad, tz := "0 9 * * *", "Gone/Zone"
	e, err := For(3600, 600, &bad, &tz)
	if err == nil || e.Schedule != nil || e.Period != time.Hour || e.Grace != 10*time.Minute {
		t.Fatalf("%+v %v", e, err)
	}
	good := "@daily"
	e, err = For(86400, 600, &good, nil)
	if err != nil || e.Schedule == nil {
		t.Fatalf("%+v %v", e, err)
	}
}
