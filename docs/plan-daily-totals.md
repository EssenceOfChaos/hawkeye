# Plan: daily totals for long ranges

Status: built, 2027-01-01 (migration `000093`).

## Why

Uptime, charts and reports add up hourly totals (`check_rollups`). That is 24 rows a day for each monitor, so a year for 1,000 monitors is 8.8 million
rows and the dashboard took seconds.

## How

- **`check_rollup_days`** has one row for each monitor and UTC day (results during maintenance apart, as in the hourly table): the exact sum of that
  day's hourly rows. The hourly rows stay, because charts of up to 75 days and ranges that start in the middle of a day need them.
- **The rollup job builds it** in the same transaction as the hours. A day is added up once `rollup_state.through` is an hour past its end, because
  the last hour before `through` is added up once more on the next step. `rollup_state.days_through` says up to when days are complete.
- **Days follow their hours.** A late result that changes an hour also rebuilds its day. Rebuilding all totals starts the days over.
  `days_seen_id` notices when a release without daily totals has run since, and the days are built again. Until they are, readers use hours.
- **Readers** get a range in parts from `rollups.SpanFor`: raw results, hours, whole days, hours, raw results. `daily` says up to when whole days will
  do. Charts with points of a day or more, uptime, status pages and reports use days throughout. Client pages use them only before their 30-day period,
  which starts in the middle of a day.
- **A stats reset** in the middle of a day reads the rest of that day as hours.
- **Retention** deletes a day's total once the whole day is past the plan's history.

Answers don't change. The equivalence tests in `internal/rollups` compare every reader with raw results, over ranges up to 400 days and with resets at
several times of day; `TestReadersUseDailyTotals` puts wrong numbers in the daily table to prove that the readers use it.

## Measured

1,000 monitors with two years of hourly totals (17.5 million rows, 3.9 GB), PostgreSQL 18 on a laptop, medians of 3 (the 90-day figure for hours varied from 0.3 to 0.9 seconds between runs):

| | Hours only | With days |
|---|---|---|
| Uptime, all monitors, 90 days | 882 ms | 21 ms |
| Uptime, all monitors, 1 year | 3.6 s | 48 ms |
| Uptime, all monitors, 2 years | 6.8 s | 69 ms |
| Chart, all monitors, 2 years | 7.9 s | 411 ms |
| Uptime, one monitor, 2 years | 2.1 s | 7 ms |

Charts of up to 75 days still read hours (30 days for all monitors: about 140 ms). The daily table took 134 MB, and building two years of it 17 seconds, at
most 0.3 seconds for each transaction.

The measurement also found that the uptime query failed past 2.1 billion checks (a 4-byte integer). It now counts in 8 bytes.
