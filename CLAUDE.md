# HawkEye: notes for Claude Code

Rules for every session and helper agent in this repo. Area rules live next to the code: `web/CLAUDE.md`, `scripts/CLAUDE.md` (also read
from `deploy/`) and `internal/CLAUDE.md`. Point to `docs/` rather than repeating it.

## Spelling: American English only

Write American English everywhere: user-facing copy, emails, docs, code comments, identifiers, test names and commit messages. Do not
introduce British spellings.

| Use | Not |
|---|---|
| color, behavior, honor, favor, neighbor | colour, behaviour, honour, favour, neighbour |
| organize, organization, normalize, sanitize, summarize, authorize, serialize, customize, recognize, minimize | the -ise / -isation forms |
| analyze, analyzer | analyse, analyser |
| center, centered | centre, centred |
| canceled, canceling, labeled, labeling | cancelled, cancelling, labelled, labelling |
| defense, license (noun), catalog, gray, acknowledgment, toward | defence, licence, catalogue, grey, acknowledgement, towards |

Exceptions: `cancellation` is correct American spelling, and the HTML attribute `aria-labelledby` is spelled that way by the standard (never change it).
Third-party names and quoted external text stay as they are.

## Every feature also updates

A feature isn't done until these match it. Sweep them in the same pull request and say which changed and which didn't apply:
pricing cards (`web/src/components/PlanDetails.tsx`, `web/src/planCopy.ts`, limits in `internal/plans/plans.go` plus a migration), the
landing page (hero, feature cards, FAQ), public docs (`web/src/pages/docs/`, `web/src/seo.ts`, a route in `web/src/App.tsx` and the
`@app` regex in `deploy/Caddyfile`), `web/public/llms.txt`, `README.md`, the internal `docs/`, legal pages (`web/src/pages/LegalPages.tsx`)
when new data is collected, emails and alert wording (`internal/email/content.go`, `internal/notifications/render.go`), and the copy sync tests.
Pricing cards and the FAQ list only what customers shop for; useful extras (the security log) go in the docs, not there. Never advertise
something not yet built.

## Defaults customers control

Follow security and product best practice as the default or an opt-in customers can change, not a requirement for everyone (API keys expire
after 90 days by default, but "no expiry" exists; two-factor is optional unless an owner requires it). Make something mandatory only when the
owner decides so or a third party requires it. Staff-only access is the exception: it can require two-factor.

## Production changes

- Nothing is done by hand on production or the regional workers, and the owner is never handed server commands to run. Anything a change
  needs on a server (reloading firewall rules, proving them, per-region steps) is built into the deploy (`scripts/deploy.sh`) or CI, with
  failures alerting. Settings in the secret manager (Infisical) are the only thing the owner sets; derive values automatically where possible.
- Infrastructure is OpenTofu in `infra/`, applied only by CI (`.github/workflows/infra.yml`). Never run `tofu apply` against production
  locally; changes are pull requests to `infra/`.
- Migrations are forward-only and must work with the release before them: regional workers run the old code against the new schema for a
  moment. Add now, remove in a later release. `scripts/check_migrations.py` fails CI on a drop, rename or type change unless the file has a
  `-- worker-safe: <reason>` line.
- This repository is public. Private company information (pricing decisions, costs, margins, sales plans, unpublished posts) goes in the ignored folders
  `private-plans/`, `blog-drafts/` and `lessons-learned/`, never in `docs/`, commit messages or pull requests.
- Commit or push only when asked. Never merge a pull request. Commits and pull requests end with the attribution lines the session is given.

## Names

The company is HawkEye Observer LLC. Legal pages and copyright lines say "HawkEye Observer" (with "a limited liability company" written out
where needed); everything else says "HawkEye".

## HawkEye terms

- **Monitor kinds** (`monitors.kind`): `http` (website and API checks), `workflow` (multi-step API checks), `heartbeat` (cron jobs ping us),
  `dns`, `tcp` (a port accepts connections; paid plans).
- **Regions and workers**: checks run from the primary server and regional workers (`infra/regions.json`); a worker serves one region.
- **Check queue**: `check_jobs`, one row per monitor and region, claimed with a lease (`internal/queue`).
- **Incident**: a confirmed outage, opened after consecutive failures; its **failure snapshot** records what the check saw.
- **Rollups**: hourly totals of check results (`check_rollups`); readers use them up to `rollup_state.through`, raw results after.
- **Packed days**: results older than 3 days, one `check_results_packed` row per monitor, region and UTC day (`internal/packed`).
- **Plan pause**: `monitors.plan_paused`, set by the scheduler when a plan no longer includes a monitor's kind.
- **Status pages**: public pages per organization, optionally on the customer's own domain.
- **Settings a release writes** (not set in the secret manager): `CHECK_REGIONS` and `CHECK_DENY_OWN`.

## Running things

- Go: `go test ./...` with `TEST_DATABASE_URL` pointing at a disposable Postgres; `gofmt -l internal cmd` and `go vet ./...` must be clean.
  CI also runs `-race`. Without `TEST_DATABASE_URL` the integration tests skip and the run still passes: never report Go tests green
  unless it was set (`README.md` says how to start one).
- Web (`web/`): `npm run lint`, `npm test`, `npx tsc -b`, `npm run build`.
- Host scripts: `python3 -m unittest discover -s scripts -p 'test_*.py'`. The deploy tests need Linux (see `scripts/CLAUDE.md`).

## Where to look

Design docs for features are `docs/plan-*.md`; read the one for the feature you're changing.

- `docs/architecture.md`: processes, packages and data flow.
- `docs/api.md`: the public API.
- `docs/operations.md`: metrics, alerts, runbooks and settings.
- `docs/deployment.md`: first setup, deploys, regions and migrations.
- `docs/security.md` and `docs/security-review.md`: protections and open risks.
- `docs/secrets.md`: the secret manager and settings.
- `docs/billing.md`: Stripe.
- `docs/backup-restore.md` and `docs/rebuild.md`: recovery.
- `docs/legal-placeholders.md`: what counsel must decide.
- `docs/branding.md`: brand assets. `docs/directory-submission.md`: the Claude connectors directory.

## Keeping this current

When a session learns a lesson worth keeping, add one line to the right CLAUDE.md in the same pull request.
