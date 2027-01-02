// Package rollups keeps hourly totals of check results (check_rollups) and lets readers combine them with raw results.
//
// Uptime, status pages, charts and reports used to add up every result in their range, which grows with the check interval and the history kept.
// A background Job adds up each closed UTC hour once. Readers use those totals for the whole hours before rollup_state.through, and raw results
// for the partial hours at either end of their range and for anything newer, so their answers are exactly what adding up raw results gives
// (results are never changed after they are recorded). If the job stops, readers simply read more raw results.
//
// The same job adds up each complete UTC day of those hours (check_rollup_days). Readers that don't need the hours use the days for the middle of a
// long range and hours for the rest, so a year is a row for each day and not 24 (docs/plan-daily-totals.md).
package rollups

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"hawkeye/internal/packed"
)

// RawRetention is how long the individual results of a monitor checked more often than once a minute are kept (by internal/retention). Its
// hourly totals keep the plan's whole history, so uptime, status pages, charts and reports still cover it; only the list of individual checks is
// shorter. At 30-second checks a full Agency account's year of results would be 44 GB; this keeps it near 4 GB (docs/plan-sub-minute-checks.md).
const RawRetention = 30 * 24 * time.Hour

// SubMinute is the check interval, in seconds, below which RawRetention applies.
const SubMinute = 60

// DB is satisfied by *pgxpool.Pool and pgx.Tx.
type DB interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Through is the time before which every hour's totals are complete, or the zero time when none are.
func Through(ctx context.Context, db DB) (time.Time, error) {
	var t *time.Time
	if err := db.QueryRow(ctx, `SELECT through FROM rollup_state`).Scan(&t); err != nil {
		return time.Time{}, err
	}
	if t == nil {
		return time.Time{}, nil
	}
	return t.UTC(), nil
}

// Span returns the part [a, b) of [from, to) that rollups cover: whole UTC hours, ending no later than through. a and b are always within
// [from, to] with a <= b, so the raw parts [from, a) and [b, to) never reach outside the range; a == b means none (read raw results only).
func Span(from, to, through time.Time) (a, b time.Time) {
	from, to = from.UTC(), to.UTC()
	a = from.Truncate(time.Hour)
	if a.Before(from) {
		a = a.Add(time.Hour)
	}
	if a.After(to) {
		a = to
	}
	b = to.Truncate(time.Hour)
	if through.Before(b) { // including the zero time: no totals yet
		b = through.UTC()
	}
	if b.Before(a) {
		b = a
	}
	return a, b
}

// Parts says which totals cover a range [from, to): hours in [A, DaysFrom) and [DaysTo, B), whole UTC days in [DaysFrom, DaysTo), and raw results
// for what is left at either end. from <= A <= DaysFrom <= DaysTo <= B <= to.
type Parts struct{ A, DaysFrom, DaysTo, B time.Time }

// Args are the query arguments Source reads, in its order.
func (p Parts) Args() []any { return []any{p.A, p.DaysFrom, p.DaysTo, p.B} }

// NoDays, as SpanFor's daily, reads hours only.
var NoDays time.Time

// withDays splits the hours [a, b) from Span into hours and the whole UTC days that end no later than daysThrough.
func withDays(a, b, daysThrough time.Time) Parts {
	if daysThrough.Before(b) {
		daysThrough = daysThrough.UTC()
	} else {
		daysThrough = b
	}
	from, to := a.Truncate(24*time.Hour), daysThrough.Truncate(24*time.Hour)
	if from.Before(a) {
		from = from.Add(24 * time.Hour)
	}
	if !from.Before(to) { // no whole day: hours cover all of it
		from, to = b, b
	}
	return Parts{A: a, DaysFrom: from, DaysTo: to, B: b}
}

// SpanFor reads rollup_state and returns the parts of [from, to). Days that end by daily may be read as one row, whose time t is the day's start:
// pass `to` when the reader adds up the whole range or groups by UTC day or more, an earlier time when it looks inside days from then on, and NoDays
// when it always does.
func SpanFor(ctx context.Context, db DB, from, to, daily time.Time) (Parts, error) {
	var through, days *time.Time
	if err := db.QueryRow(ctx, `SELECT through, days_through::timestamp AT TIME ZONE 'UTC' FROM rollup_state`).Scan(&through, &days); err != nil {
		return Parts{}, err
	}
	var t time.Time
	if through != nil {
		t = through.UTC()
	}
	a, b := Span(from, to, t)
	if days == nil {
		return withDays(a, b, NoDays), nil
	}
	if days.Before(daily) {
		daily = *days
	}
	return withDays(a, b, daily), nil
}

// Source is SQL for a relation over the results of the monitors whose ids the subquery `monitors` returns, checked in [from, to):
//
//	monitor_id, t, in_maintenance, checks, successes, ms_sum, ms_count, ms_max,
//	dns_ms_sum, connect_ms_sum, tls_ms_sum, wait_ms_sum, phase_count
//
// Each row is one result (checks = 1), one hour's totals or one day's (t is when the hour or day starts), as Parts says. Sum the counts, divide
// ms_sum by ms_count for an average response time over successful checks, and take max(ms_max). Divide each phase's sum by phase_count for the average
// timing breakdown over the successful checks that have one. from and to are SQL parameter references such as "$2", and parts is the number of the
// first of the four parameters that hold Parts.Args. Use it as `FROM (<Source>) u`. Immediate re-checks are left out, as they are from the rollups:
// uptime and response times count one result per interval.
func Source(monitors, from, to string, parts int) string {
	param := func(i int) string { return fmt.Sprintf("$%d::timestamptz", parts+i) }
	a, daysFrom, daysTo, b := param(0), param(1), param(2), param(3)
	// A monitor whose stats were reset (monitors.stats_since) counts from the reset: raw results before it are left out, and so are rollups of
	// hours before the first whole hour at or after it. That hour's part after the reset, when it falls inside [a, b), is read from raw results
	// (the boundary part), so a reset in the middle of an hour gives the same answer with rollups as without.
	// Results older than a few days are packed (internal/packed); the same columns are read from there.
	value := func(results string) string {
		return fmt.Sprintf(`SELECT r.monitor_id, r.checked_at AS t, r.in_maintenance, 1 AS checks, success::int AS successes,
			CASE WHEN success AND response_time_ms IS NOT NULL THEN response_time_ms ELSE 0 END::bigint AS ms_sum,
			(success AND response_time_ms IS NOT NULL)::int AS ms_count, CASE WHEN success THEN response_time_ms END AS ms_max,
			CASE WHEN success THEN COALESCE(dns_ms, 0) ELSE 0 END::bigint AS dns_ms_sum, CASE WHEN success THEN COALESCE(connect_ms, 0) ELSE 0 END::bigint AS connect_ms_sum,
			CASE WHEN success THEN COALESCE(tls_ms, 0) ELSE 0 END::bigint AS tls_ms_sum, CASE WHEN success THEN COALESCE(wait_ms, 0) ELSE 0 END::bigint AS wait_ms_sum,
			(success AND wait_ms IS NOT NULL)::int AS phase_count
			FROM %s WHERE NOT r.recheck AND (r.stats_since IS NULL OR r.checked_at >= r.stats_since)`, results)
	}
	raw := func(lo, hi, extra string) string {
		where := fmt.Sprintf(`%%s.monitor_id IN (%s)%s`, monitors, extra)
		return value(fmt.Sprintf(`(SELECT r.*, m.stats_since FROM check_results r JOIN monitors m ON m.id = r.monitor_id
				WHERE `+where+` AND r.checked_at >= %s AND r.checked_at < %s) r`, "r", lo, hi)) + "\n\t\tUNION ALL " +
			value(`(SELECT r.*, m.stats_since FROM (`+packed.Rows("check_results_packed p JOIN monitors m ON m.id = p.monitor_id", fmt.Sprintf(where, "p"), lo, hi,
				packed.InMaintenance, packed.Success, packed.Recheck, packed.ResponseTimeMs, packed.DNSMs, packed.ConnectMs, packed.TLSMs, packed.WaitMs)+`) r
				JOIN monitors m ON m.id = r.monitor_id) r`)
	}
	const statsHour = `date_trunc('hour', m.stats_since - interval '1 microsecond') + interval '1 hour'` // the first whole hour at or after the reset
	boundary := raw(fmt.Sprintf("greatest(m.stats_since, %s)", a), fmt.Sprintf("least(%s, %s)", statsHour, b), " AND m.stats_since IS NOT NULL")
	// The first whole day at or after the reset. The hours before it, when they fall inside the days read, are read as hours.
	const statsDay = `((date_trunc('day', (m.stats_since - interval '1 microsecond') AT TIME ZONE 'UTC') + interval '1 day') AT TIME ZONE 'UTC')`
	const columns = `c.in_maintenance, c.checks, c.successes, c.ms_sum, c.ms_count, c.ms_max,
			c.dns_ms_sum, c.connect_ms_sum, c.tls_ms_sum, c.wait_ms_sum, c.phase_count`
	hours := func(lo, hi, reset string) string {
		return fmt.Sprintf(`
		UNION ALL SELECT c.monitor_id, c.hour, `+columns+`
			FROM check_rollups c JOIN monitors m ON m.id = c.monitor_id
			WHERE c.monitor_id IN (%s) AND c.hour >= %s AND c.hour < %s AND %s`, monitors, lo, hi, reset)
	}
	since := `(m.stats_since IS NULL OR c.hour >= ` + statsHour + `)`
	days := fmt.Sprintf(`
		UNION ALL SELECT c.monitor_id, c.day::timestamp AT TIME ZONE 'UTC', `+columns+`
			FROM check_rollup_days c JOIN monitors m ON m.id = c.monitor_id
			WHERE c.monitor_id IN (%s) AND c.day >= (%s AT TIME ZONE 'UTC')::date AND c.day < (%s AT TIME ZONE 'UTC')::date
				AND (m.stats_since IS NULL OR c.day >= (%s AT TIME ZONE 'UTC')::date)`, monitors, daysFrom, daysTo, statsDay)
	return raw(from, a, "") + "\n\t\tUNION ALL " + raw(b, to, "") + "\n\t\tUNION ALL " + boundary +
		hours(a, daysFrom, since) + days + hours(daysTo, b, since) +
		hours(fmt.Sprintf("greatest(%s, %s)", daysFrom, statsHour), fmt.Sprintf("least(%s, %s)", daysTo, statsDay), "m.stats_since IS NOT NULL")
}
