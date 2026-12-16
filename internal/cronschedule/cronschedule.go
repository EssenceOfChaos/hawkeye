// Package cronschedule reads heartbeat schedules and decides when a heartbeat's next ping is due (docs/plan-heartbeat-schedules.md).
//
// A schedule is a cron expression as Kubernetes CronJobs read it (robfig/cron's standard parser): five fields (minute, hour, day of month,
// month, day of week) with names, ranges, lists and steps, or an @ alias (@hourly, @daily, @weekly, @monthly, @yearly). It is read in an IANA
// time zone. Clock changes follow cron, with one difference noted on Next.
package cronschedule

import (
	"errors"
	"fmt"
	"strings"
	"time"
	_ "time/tzdata" // time zones are named by customers; embed the database so they load on any host

	"github.com/robfig/cron/v3"
)

const (
	// MaxLength is the longest expression accepted (the column's limit).
	MaxLength = 100
	// MinGap is the shortest time allowed between two runs: one cron minute.
	MinGap = time.Minute
	// mustRunWithin is how soon a schedule must have a run: an expression that never fires (February 30th) is refused.
	mustRunWithin = 400 * 24 * time.Hour
	// earlyPing lets a ping that arrives a little before its scheduled time (the job's clock runs fast) count for that run.
	earlyPing = 30 * time.Second
)

var parser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)

// Schedule is a parsed cron expression in its time zone.
type Schedule struct {
	spec      *cron.SpecSchedule
	everyHour bool // the hour field is "*": the job runs in every hour, including both copies of the hour that repeats in autumn
}

// Parse reads a cron expression in the time zone tz ("" is UTC). Errors are written for the person who typed it.
func Parse(expr, tz string) (*Schedule, error) {
	expr = strings.Join(strings.Fields(expr), " ")
	if expr == "" {
		return nil, errors.New("enter a cron expression, such as 0 9 * * 1-5")
	}
	if len(expr) > MaxLength {
		return nil, fmt.Errorf("must be at most %d characters", MaxLength)
	}
	if strings.HasPrefix(expr, "CRON_TZ=") || strings.HasPrefix(expr, "TZ=") {
		return nil, errors.New("set the time zone separately, not inside the expression")
	}
	if strings.HasPrefix(expr, "@every") {
		return nil, errors.New("@every is a fixed period: choose “Every” instead of a schedule")
	}
	loc, err := Location(tz)
	if err != nil {
		return nil, err
	}
	s, err := parser.Parse(expr)
	if err != nil {
		if strings.Count(expr, " ") != 4 && !strings.HasPrefix(expr, "@") {
			return nil, errors.New("needs five fields: minute, hour, day of month, month and day of week")
		}
		return nil, fmt.Errorf("isn't a cron expression HawkEye can read: %s", strings.TrimPrefix(err.Error(), "failed to parse "))
	}
	spec, ok := s.(*cron.SpecSchedule)
	if !ok {
		return nil, errors.New("isn't a cron expression HawkEye can read")
	}
	spec.Location = loc
	const allHours = 1<<24 - 1
	return &Schedule{spec: spec, everyHour: spec.Hour&allHours == allHours}, nil
}

// Location loads an IANA time zone; "" is UTC.
func Location(tz string) (*time.Location, error) {
	if tz == "" || tz == "UTC" {
		return time.UTC, nil
	}
	if strings.ContainsAny(tz, " ,") || len(tz) > 64 {
		return nil, fmt.Errorf("%q isn't a time zone HawkEye knows", tz)
	}
	loc, err := time.LoadLocation(tz)
	if err != nil || strings.EqualFold(tz, "local") {
		return nil, fmt.Errorf("%q isn't a time zone HawkEye knows (use a name such as America/New_York)", tz)
	}
	return loc, nil
}

// Next is the first run strictly after t.
//
// When clocks go back, a job at a fixed hour (30 1 * * *) runs once, at the first of the two 1:30s, as cron does; a job whose hour field is
// "*" runs in both copies of the hour. When clocks go forward, a run in the skipped hour is not expected that day (cron would run it just
// after the change): an extra ping never alerts, so this can only miss that one day's missed run, never raise a false alert.
func (s *Schedule) Next(t time.Time) time.Time {
	n := s.spec.Next(t)
	// robfig returns n in t's zone; whether its wall clock reading repeats is a question about the schedule's zone (callers pass UTC).
	if !s.everyHour && !n.IsZero() && repeated(n.In(s.spec.Location)) {
		return s.spec.Next(n)
	}
	return n
}

// repeated reports whether t is the second time its wall clock reading happens that day: an hour earlier, the clock read the same.
func repeated(t time.Time) bool {
	before := t.Add(-time.Hour)
	_, off1 := before.Zone()
	_, off2 := t.Zone()
	return off1 != off2 && before.Hour() == t.Hour() && before.Minute() == t.Minute()
}

// Check validates a schedule from from: it must run within 400 days, and never twice within MinGap. It returns the shortest gap between runs
// over the next year (or the first 5,000 runs), which callers keep as the heartbeat's period.
func (s *Schedule) Check(from time.Time) (time.Duration, error) {
	first := s.Next(from)
	if first.IsZero() || first.Sub(from) > mustRunWithin {
		return 0, errors.New("never runs in the next year: check the day and month")
	}
	shortest, until := time.Duration(0), from.Add(366*24*time.Hour)
	prev := first
	for i := 0; i < 5000; i++ {
		n := s.Next(prev)
		if n.IsZero() || n.After(until) {
			break
		}
		if gap := n.Sub(prev); shortest == 0 || gap < shortest {
			shortest = gap
		}
		prev = n
	}
	if shortest == 0 { // one run a year: the gap to the same date next year
		shortest = 365 * 24 * time.Hour
	}
	if shortest < MinGap {
		return 0, errors.New("runs more than once a minute")
	}
	return shortest, nil
}

// NextRuns lists the next n runs after from, for the form's preview.
func (s *Schedule) NextRuns(from time.Time, n int) []time.Time {
	var out []time.Time
	for t := from; len(out) < n; {
		t = s.Next(t)
		if t.IsZero() {
			break
		}
		out = append(out, t)
	}
	return out
}

// Expect is when a heartbeat expects its pings: every Period, or on Schedule when it is set, plus Grace.
type Expect struct {
	Period   time.Duration
	Grace    time.Duration
	Schedule *Schedule // nil: every Period
}

// Deadline is when a heartbeat that last checked in at from becomes overdue: the next run, plus the grace time. A ping up to 30 seconds early
// counts for the run it is early for.
func (e Expect) Deadline(from time.Time) time.Time {
	if e.Schedule == nil {
		return from.Add(e.Period + e.Grace)
	}
	return e.Schedule.Next(from.Add(earlyPing)).Add(e.Grace)
}

// AfterMiss is the deadline that follows a missed one: the run after the missed run, plus the grace time. A weekday job that misses Friday is next
// due Monday.
func (e Expect) AfterMiss(deadline time.Time) time.Time {
	if e.Schedule == nil {
		return deadline.Add(e.Period)
	}
	return e.Schedule.Next(deadline.Add(-e.Grace)).Add(e.Grace)
}

// For builds a heartbeat's Expect from its stored settings. A schedule that no longer parses (a time zone dropped from the database) falls back
// to the period, which is kept as the schedule's shortest gap, so the heartbeat is still watched.
func For(periodSeconds, graceSeconds int, schedule, tz *string) (Expect, error) {
	e := Expect{Period: time.Duration(periodSeconds) * time.Second, Grace: time.Duration(graceSeconds) * time.Second}
	if schedule == nil {
		return e, nil
	}
	zone := ""
	if tz != nil {
		zone = *tz
	}
	s, err := Parse(*schedule, zone)
	if err != nil {
		return e, err
	}
	e.Schedule = s
	return e, nil
}
