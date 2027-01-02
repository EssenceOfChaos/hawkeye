// Package packed keeps older check results in a tenth of the space: one row for each monitor, region and UTC day (check_results_packed), its
// results side by side in arrays, instead of one row each in check_results (docs/plan-packed-history.md).
//
// Nothing a customer can see is left out. A Job moves results over once their day is a few days past; Rows gives readers the same columns from
// both tables. A result is always in exactly one of them (a day's results move in one statement), so any single query that reads both
// sees each result once, whatever the job is doing.
//
// finished_at is the one column not kept: only slow-response shadow mode reads it, right after a check.
package packed

import (
	"fmt"
	"strings"
)

// Column is a column of check_results that Rows can read.
type Column string

// The columns Rows can read besides monitor_id, region and checked_at, which it always gives.
const (
	ID             Column = "id"
	Success        Column = "success"
	HTTPStatusCode Column = "http_status_code"
	ResponseTimeMs Column = "response_time_ms"
	ErrorCategory  Column = "error_category"
	ErrorSummary   Column = "error_summary"
	InMaintenance  Column = "in_maintenance"
	Recheck        Column = "recheck"
	Steps          Column = "steps"
	TraceID        Column = "trace_id"
	DNSMs          Column = "dns_ms"
	ConnectMs      Column = "connect_ms"
	TLSMs          Column = "tls_ms"
	WaitMs         Column = "wait_ms"
	Redirects      Column = "redirects"
)

// The bits of an element of flags. A flags array is NULL when every result of the day has none.
const (
	flagFailed = 1 << iota
	flagMaintenance
	flagRecheck
)

// stored is where each column is kept: its array, and the SQL that gives the value back from that array's element (%s).
var stored = map[Column]struct{ array, value string }{
	ID:             {"ids", "%s"},
	Success:        {"flags", fmt.Sprintf("COALESCE(%%s, 0) & %d = 0", flagFailed)},
	HTTPStatusCode: {"codes", "%s"},
	ResponseTimeMs: {"ms", "%s"},
	ErrorCategory:  {"categories", "%s"},
	ErrorSummary:   {"summaries", "%s"},
	InMaintenance:  {"flags", fmt.Sprintf("COALESCE(%%s, 0) & %d <> 0", flagMaintenance)},
	Recheck:        {"flags", fmt.Sprintf("COALESCE(%%s, 0) & %d <> 0", flagRecheck)},
	Steps:          {"steps", "%s"},
	TraceID:        {"trace_ids", "replace(%s::text, '-', '')"},
	DNSMs:          {"dns_ms", "%s"},
	ConnectMs:      {"connect_ms", "%s"},
	TLSMs:          {"tls_ms", "%s"},
	WaitMs:         {"wait_ms", "%s"},
	Redirects:      {"redirects", "%s"},
}

// Rows is SQL for the packed results checked in [lo, hi) as rows: monitor_id, region, checked_at and then cols, in the order given, named and
// typed as in check_results, so it can follow a query of the same columns on check_results with UNION ALL.
//
// from is the FROM item that gives the packed rows as p: "check_results_packed p", with joins if where or the bounds need them. where picks among
// them (by p.monitor_id; the days are picked here). lo and hi are SQL of type timestamptz. Ask only for the columns needed: each is an array to read.
func Rows(from, where, lo, hi string, cols ...Column) string {
	lo, hi = "("+lo+")::timestamptz", "("+hi+")::timestamptz"
	arrays, names := []string{"at_ms", "at_us"}, []string{"at_ms", "at_us"}
	index := map[string]string{}
	var out strings.Builder
	for _, c := range cols {
		s, ok := stored[c]
		if !ok {
			panic("packed: unknown column " + string(c)) // a mistake in the calling code, found by its first test
		}
		if index[s.array] == "" {
			index[s.array] = fmt.Sprintf("v%d", len(arrays))
			arrays, names = append(arrays, s.array), append(names, index[s.array])
		}
		fmt.Fprintf(&out, ", "+s.value+" AS %s", "x."+index[s.array], c)
	}
	for i, a := range arrays {
		arrays[i] = fmt.Sprintf("p.%s[b.first:b.last]", a) // a NULL array gives NULL for every result
	}
	// b is the results of the hours the range touches; the exact ends are checked on each result.
	return fmt.Sprintf(`SELECT p.monitor_id, p.region, t.checked_at%[1]s
		FROM %[2]s
			CROSS JOIN LATERAL (SELECT p.day::timestamp AT TIME ZONE 'UTC' AS starts) d
			CROSS JOIN LATERAL (SELECT
				p.hours[greatest(0, least(24, floor(extract(epoch FROM %[4]s - d.starts) / 3600)))::int + 1] + 1 AS first,
				p.hours[greatest(0, least(24, ceil(extract(epoch FROM %[5]s - d.starts) / 3600)))::int + 1] AS last) b
			CROSS JOIN LATERAL unnest(%[6]s) AS x (%[7]s)
			CROSS JOIN LATERAL (SELECT d.starts + x.at_ms * interval '1 millisecond' + x.at_us * interval '1 microsecond' AS checked_at) t
		WHERE %[3]s AND p.day >= (%[4]s AT TIME ZONE 'UTC')::date AND p.day <= (%[5]s AT TIME ZONE 'UTC')::date
			AND t.checked_at >= %[4]s AND t.checked_at < %[5]s`,
		out.String(), from, where, lo, hi, strings.Join(arrays, ", "), strings.Join(names, ", "))
}

// HasHour is an SQL condition: the monitor has packed results in the UTC hour that starts at hour (a timestamptz).
func HasHour(monitor, hour string) string {
	h := fmt.Sprintf("extract(hour FROM %s AT TIME ZONE 'UTC')::int", hour)
	return fmt.Sprintf(`EXISTS (SELECT 1 FROM check_results_packed p WHERE p.monitor_id = %s AND p.day = (%s AT TIME ZONE 'UTC')::date
		AND p.hours[%[3]s + 2] > p.hours[%[3]s + 1])`, monitor, hour, h)
}

// LastTimes is SQL for the checked_at of a monitor's n newest results, newest first. and is a further condition on them, starting with AND, or "";
// it may use the columns in cols. Almost always they are all in check_results, and the packed results are then not read: only a monitor checked
// once a day, or paused for a while, has a streak that reaches back to them.
func LastTimes(monitor, n, and string, cols ...Column) string {
	list := ""
	for _, c := range cols {
		list += ", " + string(c)
	}
	recent := fmt.Sprintf(`SELECT checked_at%s FROM check_results WHERE monitor_id = %s %s ORDER BY checked_at DESC LIMIT %s`, list, monitor, and, n)
	// Each packed row holds at least one result, so the newest n rows, and the others of the last one's day, hold the newest n.
	days := fmt.Sprintf(`(SELECT * FROM check_results_packed WHERE monitor_id = %s ORDER BY day DESC FETCH FIRST (%s) ROWS WITH TIES) p`, monitor, n)
	return fmt.Sprintf(`SELECT checked_at FROM (
			(%[1]s)
			UNION ALL
			(SELECT checked_at%[2]s FROM (%[3]s) older WHERE true %[4]s ORDER BY checked_at DESC LIMIT %[5]s)) s
		ORDER BY checked_at DESC LIMIT %[5]s`, recent, list,
		Rows(days, fmt.Sprintf(`(SELECT count(*) FROM (%s) have) < %s`, recent, n), "p.day::timestamp AT TIME ZONE 'UTC'", "(p.day + 1)::timestamp AT TIME ZONE 'UTC'", cols...),
		and, n)
}
