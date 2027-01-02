package rollups

import (
	"math"
	"strings"
	"testing"
)

func TestBucketEdgesGrowByAQuarter(t *testing.T) {
	if len(BucketEdges) != HistBuckets-1 {
		t.Fatalf("%d edges make %d buckets, want %d", len(BucketEdges), len(BucketEdges)+1, HistBuckets)
	}
	if BucketEdges[0] != 10 {
		t.Fatalf("the first edge is %d ms, want 10", BucketEdges[0])
	}
	for i := 1; i < len(BucketEdges); i++ {
		if BucketEdges[i] <= BucketEdges[i-1] {
			t.Fatalf("edge %d (%d) is not above edge %d (%d)", i, BucketEdges[i], i-1, BucketEdges[i-1])
		}
		// Each edge is 10 ms × 1.25^i, rounded: never more than half a millisecond off.
		if want := 10 * math.Pow(1.25, float64(i)); math.Abs(float64(BucketEdges[i])-want) > 0.5 {
			t.Fatalf("edge %d is %d, want about %.1f", i, BucketEdges[i], want)
		}
	}
}

func TestBucket(t *testing.T) {
	cases := []struct{ ms, want int }{
		{0, 0}, {9, 0}, {10, 1}, {11, 1}, {12, 2}, {15, 2}, {16, 3},
		{48147, 38}, {48148, 39}, {60000, 39}, {math.MaxInt32, 39},
	}
	for _, c := range cases {
		if got := Bucket(c.ms); got != c.want {
			t.Errorf("Bucket(%d) = %d, want %d", c.ms, got, c.want)
		}
	}
	// Every edge starts its bucket; one millisecond less is in the bucket before.
	for i, e := range BucketEdges {
		if got := Bucket(e); got != i+1 {
			t.Errorf("Bucket(%d) = %d, want %d", e, got, i+1)
		}
		if got := Bucket(e - 1); got != i {
			t.Errorf("Bucket(%d) = %d, want %d", e-1, got, i)
		}
	}
}

func TestTheSQLHistogramHasOneCountPerBucket(t *testing.T) {
	if n := strings.Count(histSQL, "count(*) FILTER"); n != HistBuckets {
		t.Fatalf("histSQL counts %d buckets, want %d", n, HistBuckets)
	}
	src := histSource("true", "true")
	if !strings.Contains(src, "'{10,12,16,") || !strings.Contains(src, ",38519,48148}'") {
		t.Fatalf("histSource does not use BucketEdges: %s", src)
	}
}
