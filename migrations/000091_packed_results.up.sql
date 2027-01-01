-- Packed check history (docs/plan-packed-history.md). Individual results older than a few days are stored together, one row for each monitor,
-- region and UTC day, instead of one row (and three index entries) each: about a tenth of the space, with nothing left out of the history.
-- internal/packed moves them here and gives readers both tables as one.
--
-- Every array has one element for each result, in order of checked_at then id, or is NULL when no result of the day has a value for it.
CREATE TABLE check_results_packed (
    monitor_id     uuid NOT NULL REFERENCES monitors (id) ON DELETE CASCADE,
    day            date NOT NULL,
    region         text NOT NULL,
    n              integer NOT NULL CHECK (n > 0),
    -- hours[h + 1] is how many results came before UTC hour h (0 to 24), so a reader of a few hours unpacks only those.
    hours          integer[] NOT NULL CHECK (cardinality(hours) = 25),
    ids            bigint[] NOT NULL CHECK (cardinality(ids) = n),
    at_ms          integer[] NOT NULL CHECK (cardinality(at_ms) = n),    -- checked_at: milliseconds into the day, and
    at_us          smallint[] NOT NULL CHECK (cardinality(at_us) = n),   -- the microseconds after them
    flags          smallint[] CHECK (cardinality(flags) = n),            -- 1 failed, 2 during maintenance, 4 immediate re-check
    codes          smallint[] CHECK (cardinality(codes) = n),
    ms             integer[] CHECK (cardinality(ms) = n),
    categories     text[] CHECK (cardinality(categories) = n),
    summaries      text[] CHECK (cardinality(summaries) = n),
    steps          jsonb[] CHECK (cardinality(steps) = n),
    trace_ids      uuid[] CHECK (cardinality(trace_ids) = n),
    dns_ms         smallint[] CHECK (cardinality(dns_ms) = n),
    connect_ms     smallint[] CHECK (cardinality(connect_ms) = n),
    tls_ms         smallint[] CHECK (cardinality(tls_ms) = n),
    wait_ms        smallint[] CHECK (cardinality(wait_ms) = n),
    redirects      smallint[] CHECK (cardinality(redirects) = n),
    PRIMARY KEY (monitor_id, day, region)
);
-- Adding up hours across every monitor (internal/rollups).
CREATE INDEX check_results_packed_day_idx ON check_results_packed (day);
