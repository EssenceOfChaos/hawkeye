# Project instructions for Claude (CLAUDE.md)

Status: **shipped** (2026-12-02, PR #122). Small change.

## Why

Every Claude session working in this repo should know the project's rules, terms and pitfalls. That includes the main session, the helper agents
that build tasks and review branches, and cloud sessions. Today `CLAUDE.md` covers only spelling. The other rules sit in one person's local
Claude memory, so helper agents and cloud sessions never see them; the TCP monitor build ran without them. incident.io keeps a per-repo
CLAUDE.md with pitfalls, patterns and domain terms ("Ctrl-alt-elite").

## Goals

- Every rule that is about the project, not about one person's machine, is in committed instruction files, reviewed in pull requests like code.
- Each rule appears where it applies, and the root file stays short.
- Real pitfalls from this project's history are written down once, so they are not rediscovered.

## Non-goals and anti-goals

- Not a copy of `docs/`. The instruction files point to the docs and never restate them, so the two never disagree.
- No long root file. It is loaded into every session, so a rule that matters only in one area goes in that area's file.
- No personal or machine-specific notes in the repo, such as Postgres.app on port 5432 on one Mac.

## Approaches

1. **One root file (about 150 lines).** Simple and impossible to miss, but every session loads every rule, and it grows with each feature.
2. **A short root file plus one per area (chosen).** Claude Code reads an area's file only when working in that folder, so rules appear where
   they apply.
3. **Importing the docs into CLAUDE.md.** Rejected: over 1,000 lines in every session.

## Design

**`CLAUDE.md` (root, about 80 lines): what applies everywhere**

- American spelling (the current table, unchanged).
- The feature checklist: what a feature also updates (docs, pricing cards, landing page, SEO, `llms.txt`, legal, emails, sync tests). It
  includes the exception that pricing cards and the FAQ list only what customers shop for.
- Best practice as a default customers can change, never forced unless a decision or a third party requires it.
- Production changes only through deploys and CI. Never `tofu apply` production locally, and never hand the owner server commands to run: build
  the apply-and-verify step into the deploy.
- Legal name: "HawkEye Observer" on legal pages and copyright lines, "HawkEye" everywhere else.
- HawkEye terms, one line each: monitor kinds, region and worker, the check queue and lease, incident, failure snapshot, rollups, plan pause,
  heartbeat, status page, and `CHECK_REGIONS` and `CHECK_DENY_OWN` as settings a release writes.
- How to run things: Go tests with `TEST_DATABASE_URL`, the web tests, the script tests (the deploy ones need Linux), and gofmt and vet.
- Where to look: one line per file in `docs/`, and design docs as `docs/plan-*.md`.
- Pull requests: never merged by Claude. Commits and pull requests end with the attribution lines.

**`web/CLAUDE.md`: copy and design**

- Card copy is one or two short sentences.
- New public pages get the motion pattern (the scramble line, parallax and reveals).
- The copy sync tests and what they guard.
- A new doc page needs its route in `App.tsx`, its SEO entry, and its path in the Caddy `@app` allowlist, or it returns 404 in production.

**`scripts/CLAUDE.md`, also imported by `deploy/CLAUDE.md`: operations pitfalls**

- `deploy.sh` and `regional-receive.sh` run the copy a server already has. A change takes effect through the re-run or resend that already
  exists, so keep that mechanism working.
- The deploy tests need `flock`, so they run only on Linux. Run them in a Linux container before pushing.
- Firewall rules load at boot. A release reloads and proves them through `egress-refresh.sh`.
- Build speed: copy dependency manifests before `COPY . .`, and know what a cache cleanup deletes. Changes to Go modules or `package-lock.json`
  make the next deploy slow.

**`internal/CLAUDE.md`: Go patterns**

- Queue work uses a lease with `FOR UPDATE SKIP LOCKED`, and nothing slow (HTTP, the model, email) runs inside a transaction.
- Integration tests run against `TEST_DATABASE_URL`; mention the existing test helpers.
- Measure before selling a limit (load-test with the real code). A new alert watches the symptom that actually happened, such as queue wait.
- Prove an optimization gives the same answers with an equivalence test.

**Memory:** after the move, the memory notes now covered by these files are deleted. Memory keeps only notes about one machine or one
person: the local toolchain, and how the owner keeps lessons-learned notes.

**Keeping it current:** the root file says that when a session learns a lesson worth keeping, it adds one line to the right file in the same
pull request.

## Left to the builder

- The exact wording. Each rule is one or two lines with a pointer to a doc for detail.
- Checking each pointer and command against the repo as it is.
- Which existing test helpers to name.
