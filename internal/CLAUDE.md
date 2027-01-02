# Go packages (`internal/`)

Read with the root `CLAUDE.md`.

## Work queues and transactions

- Work several processes share is claimed with `FOR UPDATE SKIP LOCKED` and a lease (`locked_until`), so a dead process's work becomes
  claimable again. `internal/queue/queue.go` is the model: one statement claims, no savepoints.
- Nothing slow runs inside a transaction: no HTTP calls, model calls or email. Claim in a transaction, commit, do the work, then record the
  result (`internal/notifications/dispatcher.go`).
- Deletes and updates that can touch many rows run in bounded batches (`LIMIT`), like `internal/retention`.
- To read a row's old value in the statement that updates it, use a subquery in `UPDATE … FROM (SELECT … FOR UPDATE) old` and return
  `old.col`. A CTE read only in `RETURNING` runs after the update and sees nothing (`privatelocations.Seen` logged every address as new).

## Code the agent ships

- `internal/checks`, `internal/checkspec` and `internal/safehttp` run on customers' machines inside the private location agent: no database,
  metrics or error-tracking imports there. Recording results belongs in `internal/results`, loading monitors in `internal/runcheck`
  (`cmd/agent`'s `TestTheAgentLinksNoServerCode` fails otherwise).
- A new module in the agent also needs its license text in `cmd/agent/THIRD_PARTY_NOTICES.txt`, which ships with every release
  (`TestTheNoticesCoverEveryModule`).
- A caller the server refuses (an agent too old for HawkEye) must not count as contact: `privatelocations.Seen` once updated
  `last_seen_at` before the claim was refused, so a refused agent looked online and its location would have flapped on every retry.

## Tests

- Integration tests use a real Postgres through `TEST_DATABASE_URL`: `testutil.NewDatabase` for a fresh migrated database, `testutil.NewPool`
  for a pool on one.
- Test with the real code path (the real scheduler, worker and queries), not a model of it.
- A new `plans` column changes `web/src/plans.json`, which the public pricing pages read: regenerate it with `UPDATE_PLANS_JSON=1 go test
  ./internal/plans -run TestWebsitePlansMatchTheDatabase` (with `TEST_DATABASE_URL`) and check the diff is only the new field.
- Don't set a time to an exact offset from `now()` when the code rounds to schedule boundaries: it flakes when the run lands near one
  (a heartbeat test failed at 22:59:36 because a ping 30 s before the hour counts for that hour). Pin it to a fixed minute instead. The
  rate limiter's windows start on the minute too: a test that fills one must start early in a minute (`TestAPIKeyRateLimits`).
- A test on a fixed time of day (9:00) also runs at that time: during a heartbeat's grace time the run just past is still the expected one, and
  `TestScheduledHeartbeats` failed on weekdays from 9:01 to 9:30 a.m. Eastern. Cover that window with a schedule set relative to now.
- A test that a secret isn't stored in plain text uses a long secret (20+ characters): random ciphertext contains a short one by chance
  (`otlpexport` checked for "k1" and failed about one run in a hundred).
- A test that a struct doesn't contain some text searches its JSON, not `%+v`: `%+v` prints pointer fields as memory addresses, which match
  short digits by chance (the RDAP contact test looked for "555" and failed now and then).
- Test time-zone code with times in UTC as well as in the zone: callers pass UTC (the server's clock, the database), and robfig/cron's `Next`
  returns its answer in the caller's zone, so a wall-clock check on it needs `.In(zone)` first (the repeated-hour check in `cronschedule` didn't).
- A migration that fills in data for existing rows gets a test that migrates down to the version before it (by number, not one step: later
  migrations move the top), inserts the old rows, and migrates up again (`internal/milestones/backfill_integration_test.go`).

## Performance

- Measure before raising a limit or selling a faster plan: load-test with `cmd/loadtest`, which drives the real scheduler, worker and queries.
  Find the actual bottleneck before scaling the obvious one.
- Run a long load test on a laptop under `caffeinate -i` (macOS), and nothing else beside it, not even a build: a run during which the Mac
  slept reported 2,000 s of scheduler lag, and one beside a `go build` showed late checks that a heavier run on an idle machine didn't.
- A new alert watches the symptom that actually happened (queue wait, `HawkEyeChecksDelayed`), and ask whether existing alerts would have
  fired.
- `check_results` only has the last 3 days; older results are packed by day. A query that may look back further, a streak of a once-a-day
  monitor included, reads both with `packed.Rows` (`docs/plan-packed-history.md`).
- Cast a sum of check counts to `bigint`, never `int`: a full Enterprise account passes 2.1 billion checks in under two years, and the uptime query
  failed with "integer out of range" when measured at that size.
- Prove an optimization gives the same answers with an equivalence test before switching readers to it (as the rollups did).
- Time a query before and after a change on new connections: PostgreSQL may switch to a slower reusable plan after five runs on one, which once made a
  status page look twice as slow for no reason (`cmd/loadtest read` resets its pool).
- Production is one small server shared by the API, the worker, Postgres and the builds (its size is in `infra/production.auto.tfvars`); check
  load-test assumptions against it.

## Monitor health

- A rule that speeds up confirming an outage needs its mirror for the recovery. The immediate re-check once covered only failures, so an hourly
  monitor's incident stayed open an hour after the site was back (`results.wantRecheck` now handles both).
