package rollups

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"hawkeye/internal/packed"
)

// HistBuckets is the number of buckets in an hourly rollup's response-time histogram (check_rollups.ms_hist), which response-time baselines read
// their percentiles from (docs/plan-anomaly-baselines.md).
const HistBuckets = 40

// BucketEdges are where each histogram bucket after the first starts, in milliseconds: 10 ms × 1.25^i, rounded. Bucket 0 holds responses under
// 10 ms, bucket i responses from BucketEdges[i-1] up to (not including) BucketEdges[i], and the last bucket everything from 48,148 ms up.
// Reading a percentile from them is within about ±12%.
//
// Stored histograms depend on these values: never change them. A different scale needs a new column.
var BucketEdges = [HistBuckets - 1]int{
	10, 12, 16, 20, 24, 31, 38, 48, 60, 75, 93, 116, 146, 182, 227, 284, 355, 444, 555, 694,
	867, 1084, 1355, 1694, 2118, 2647, 3309, 4136, 5170, 6462, 8078, 10097, 12622, 15777, 19722, 24652, 30815, 38519, 48148,
}

// Bucket is the histogram bucket a response time falls in. It gives the same answer as PostgreSQL's width_bucket over BucketEdges, which is how
// the rollups fill ms_hist.
func Bucket(ms int) int {
	return sort.Search(len(BucketEdges), func(i int) bool { return BucketEdges[i] > ms })
}

// edgesSQL is BucketEdges as an SQL array literal.
var edgesSQL = func() string {
	s := make([]string, len(BucketEdges))
	for i, e := range BucketEdges {
		s[i] = strconv.Itoa(e)
	}
	return "'{" + strings.Join(s, ",") + "}'::integer[]"
}()

// histSource is the results checked in [$1, $2), from both tables (see insertTotals for recent and older), with each successful result's histogram
// bucket (ms_bucket, NULL for failed results and those without a response time).
func histSource(recent, older string) string {
	return `(SELECT *, CASE WHEN success AND response_time_ms IS NOT NULL THEN width_bucket(response_time_ms, ` + edgesSQL + `) END AS ms_bucket FROM (
		SELECT r.monitor_id, r.region, r.checked_at, r.success, r.in_maintenance, r.recheck, r.response_time_ms, r.dns_ms, r.connect_ms, r.tls_ms, r.wait_ms
		FROM check_results r WHERE r.checked_at >= $1 AND r.checked_at < $2 AND ` + recent + `
		UNION ALL ` + packed.Rows("check_results_packed p", older, "$1", "$2", packed.Success, packed.InMaintenance, packed.Recheck, packed.ResponseTimeMs,
		packed.DNSMs, packed.ConnectMs, packed.TLSMs, packed.WaitMs) + `) results)`
}

// histSQL adds up the ms_bucket values of a group (alias r) into an ms_hist array: one count for each bucket, in order. The counts add up to the
// group's ms_count.
var histSQL = func() string {
	s := make([]string, HistBuckets)
	for i := range s {
		s[i] = fmt.Sprintf("count(*) FILTER (WHERE r.ms_bucket = %d)", i)
	}
	return "ARRAY[" + strings.Join(s, ", ") + "]::integer[]"
}()
