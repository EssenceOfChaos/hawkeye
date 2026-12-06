# Database timeouts

Status: **shipped** (2026-12-02, PR #121). Small change.

## Why

HawkEye sets no `idle_in_transaction_session_timeout`, `statement_timeout` or `lock_timeout` anywhere. A transaction left open (a bug, a stuck
goroutine) holds back vacuum, and the busiest tables (`check_jobs`, `check_results`, the notification queue) bloat while it is open; a runaway
query holds a connection and its locks for as long as it likes; and a migration waiting on a lock blocks every query queued behind it, which takes
the site down. incident.io bans long-running transactions for the first reason ("How savepoints quietly throttled our Postgres queue").

## Goals

- HawkEye's own connections (API, scheduler, worker, regional workers) close a transaction left idle and cancel a query that runs too long.
- A migration that cannot get its lock quickly fails, instead of queueing the site's queries behind it.
- A timeout is visible like any other failure: logged and reported to Sentry.

## Non-goals and anti-goals

- No limit on backups (`pg_dump`) or on how long a migration's own work takes (an index build can take minutes). A limit that kills a backup or
  a migration half-way would be worse than none.
- No limit set on the database role or the server: the role is shared with backups and migrations.
- Not a cure for slow queries: finding them is the query statistics work (next in order).

## Approaches

1. **On HawkEye's connections (chosen).** `database.Connect` sets the limits as runtime parameters of every pooled connection. Backups and
   migrations use their own connections and are untouched.
2. **On the database role** (`ALTER ROLE ... SET`): one statement, but it also limits `pg_dump` and migrations, which share the role. Rejected.
3. **Server-wide** (`postgresql.conf` / `-c` flags): the same problem, and it would not apply to a managed database. Rejected.

## Design

- **App connections**, in `database.Connect` (pgx runtime params):
  - `idle_in_transaction_session_timeout` = 60 s;
  - `statement_timeout` = 30 s.
  
  Each is changeable with a setting: `DB_IDLE_TX_TIMEOUT` and `DB_STATEMENT_TIMEOUT`, as Go durations, where `0` turns that limit off.
- **Jobs that need longer.** Before choosing the defaults, the builder checks every job that may legitimately run longer than 30 s. The
  candidates are retention, rollups, reports and the monthly report, the scheduler tick and the account deletion lifecycle. Each one found
  gets its own higher limit with `SET LOCAL statement_timeout` inside its transaction, with a comment saying why.
- **Migrations:** `lock_timeout` = 10 s on the migration connection, with no statement timeout. A migration that times out fails the deploy,
  which then rolls back as it does for any failed migration.
- **Backups:** unchanged.
- **Visibility:** a canceled statement or a closed idle transaction returns an error to the caller. That error is logged and reported to Sentry
  through the existing paths, with no new alerting.

## Left to the builder

- Which jobs need their own limit, and what that limit is.
- How to pass `lock_timeout` to golang-migrate's pgx driver. A URL runtime parameter or the driver's own `x-` option both work; verify which
  one is honored.
- Tests: the timeouts are applied to a pooled connection (check with `SHOW`), a long `pg_sleep` is canceled, an idle transaction is closed,
  `0` turns a limit off, and the migration connection gets only `lock_timeout`.
- Docs: `docs/operations.md`, the settings in `deploy/env.manifest` and `deploy/.env.production.example`, and the "Database" part of
  `docs/architecture.md` if it describes connections.
