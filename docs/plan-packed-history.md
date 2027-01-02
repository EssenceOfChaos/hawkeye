# Plan: packed check history

Status: **built** (migration `000091`, `internal/packed`), not released yet.

Most of the database is old check results, and nearly all of them say the same thing: 200, about as fast as the one before. Stored as a row
each, a result takes about 225 bytes, half of it index entries. This stores results older than 3 days together, one row per monitor, location
and UTC day, in about 12 to 35 bytes each. **Nothing is shortened or averaged:** every check stays in the history list with its time, status,
timings, steps, trace ID and error.

## What was considered

| Option | Why not, or why |
|---|---|
| Keep only hourly totals for old days | Smallest, but customers would lose individual checks their plan includes |
| Move old results to object storage | Cheapest per GB, but every history page, mid-hour range and export would depend on a second service, with its own backups and deletion rules |
| Compress with an extension (TimescaleDB, Citus columnar) | Managed PostgreSQL services often don't offer them |
| **Arrays in an ordinary table** | No new service or extension, deleted and backed up with everything else; PostgreSQL compresses the arrays itself |

## How it works

- **`check_results_packed`** has one row per `(monitor_id, day, region)`. Each column of `check_results` is an array with one element per
  result, in order of time, or NULL when no result that day has a value (a monitor without trace context stores no trace array at all).
  `hours` says where each UTC hour starts in the arrays, so reading part of a day doesn't go through all of it.
- **Exact:** times keep their microseconds and ids stay the same. `finished_at` is the one column dropped: only slow-response shadow mode reads
  it, moments after a check.
- **The job** (`packed.Job`, on workers that run retention) packs a day once it ended 3 days ago, its hourly totals are built, and the rollup job
  has seen its results. One statement deletes a monitor's rows for a day and writes the packed row, so a result is always in exactly one of the
  two tables; if the counts don't match, it undoes itself and reports. It runs hourly, one process at a time.
- **Late results** (a heartbeat's missed deadlines recorded after the worker was down) are ordinary rows, and join their packed day on the next pass.
- **Reading:** `packed.Rows` gives packed results as rows with the columns of `check_results`, unpacking only the columns and hours asked for. Anything
  that may look further back than 3 days reads both: `rollups.Source` (the partial hours at the ends of a range, and short-bucket charts), the
  rollup job (rebuilding totals, late results), the history list, an old outage's failures, and where a streak of failures began (a monitor
  checked once a day reaches back further than 3 days; `packed.LastTimes` reads packed days only when there aren't enough rows).
- **The history list** counts results by day first (a packed row knows its number), then unpacks only the days the page falls on.
- **Retention** deletes packed days by the same windows as results, once the whole UTC day is past the window, so a day's results can stay stored
  up to a day longer. Readers never look before the window, so they aren't shown.

## Proof

- `TestPackingKeepsEveryResultExactly`: every column of every kind of result, before and after, over whole and partial ranges.
- `TestEveryReaderGivesTheSameAnswerOncePacked`: uptime, charts, status pages, reports and history pages give the same answers before and after, with
  a stats reset in the middle of a packed hour, without totals, and after rebuilding every total from packed days.

## Measured

`cmd/loadtest read -interval 60 -monitors 50 -days 35` (2.5 million results, PostgreSQL 15 on a laptop), medians of 5:

| | Rows | Packed |
|---|---|---|
| Bytes per result (no steps or trace IDs) | 225 | 12 |
| Dashboard uptime, all monitors, 30 days | 13 ms | 17 ms |
| Response-time chart, one monitor, 30 days | 9 ms | 10 ms |
| History page, 30 days | 8 ms | 2 ms |
| Monthly report, one monitor | 18 ms | 16 ms |
| Public status page, 50 monitors, 90 days (uncached) | 30 ms | 26 ms |

The history page is faster because a packed day knows how many results it has. The others take about the same: they read hourly totals, and a few
milliseconds either way is noise between runs. Packing 2.2 million results took 16 seconds. With every timing filled in, a result takes about 20 bytes; with a trace ID about 16 more, and with three steps about 13 more.

## Releasing it

The release before this one can't read packed days. The job therefore waits 30 minutes after the worker starts, so a deploy has finished, or gone
back, before anything moves. Going back to an older release after that hides individual results older than 3 days, and the partial hours at the ends of
longer ranges, until the newer release runs again. Nothing is lost.

PostgreSQL reuses the space packed results leave in `check_results` but doesn't give it back to the disk, so the first pass stops the table growing
rather than shrinking it.
