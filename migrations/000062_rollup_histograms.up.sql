-- Response-time histograms on the hourly totals, which "slower than usual" alerts learn each monitor's usual range from
-- (docs/plan-anomaly-baselines.md). Bucket i counts the hour's successful, non-re-check response times from rollups.BucketEdges[i-1] up to
-- BucketEdges[i] (10 ms × 1.25^i), so the counts add up to ms_count.
--
-- NULL for hours added up before this migration: the rollup job rebuilds those of the last 14 days from their results, and leaves older ones.
-- No default, so adding the column doesn't rewrite the table.
ALTER TABLE check_rollups ADD COLUMN ms_hist integer[] CHECK (ms_hist IS NULL OR (array_ndims(ms_hist) = 1 AND cardinality(ms_hist) = 40));
