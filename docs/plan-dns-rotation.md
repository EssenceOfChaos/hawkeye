# Plan: fewer false DNS change alerts on rotating CDNs

Status: **built** (2026-12-15). A follow-up to `docs/plan-dns-change-alerts.md`.

## The problem

DNS change alerts compare an A or AAAA answer with the location's known addresses: the baseline plus a "pool" of addresses seen in the last
7 days. The pool only ever gains addresses from the first answer and from accepting a change. It never learns from rotation it observes, so
a CDN that hands out addresses from a large pool through DNS raises false alerts. CloudFront, Akamai and AWS load balancers do this. A new
set of addresses seen twice in a row looks like a hijack, then "changed back", then a new change, and accepting it only lasts until the
next set.

Monitorion wrote up the same issue (monitorion.com/blog/dns-monitoring-false-positives-cdn, November 2026). Anycast CDNs (Cloudflare, Fastly)
keep a stable pair of addresses per site. DNS-steered CDNs hand out hundreds of addresses with TTLs of 20 to 60 seconds. Their fix
combines a baseline per location (we have it), confirmation (we have it), a warm-up and a measure of how much a record moves.

## The fix (A and AAAA only, not in strict mode)

1. **Learning period.** For a location's first **24 hours** after its first answer, every A or AAAA address it sees joins its pool
   silently. A CDN's usual rotation is learned before anything is compared. Existing locations already have history and don't re-learn.
2. **Rotation detection.** A location counts the **new sets** it sees: answers that contain an address it doesn't know, each distinct set
   counted once. After **3 new sets within 7 days**, the location is **rotating**. Its new addresses then join the pool instead of
   counting as a change, so they don't alert. It stops rotating once **7 days** pass without a new set, and by then its pool holds the
   CDN's addresses. A hijack to one fixed address is one new set: it still alerts. New sets seen while learning count too, so a CDN that
   rotates during the first day is already known to rotate when the day ends.
3. **Nothing else is relaxed.** MX, NS and TXT are compared exactly, as before. **"Alert on any address change"** (strict) turns both of
   these off for a monitor whose address should never change. This is the customer's control, as the defaults rule asks.
4. **An open change stays open.** If a change was alerted before rotation was detected, it stays for the customer to accept. The monitor page
   explains that the addresses rotate. We don't send a "changed back" alert that would be untrue.

The trade-off: while a location is learning or rotating, an attacker's address is absorbed too. This is why rotation needs 3 different new
sets, and why the page and docs say that an **NS** change monitor is what catches a hijack at the registrar. Strict mode remains for anyone
who wants every change alerted.

## Data (migration `000075`, worker-safe)

`dns_baselines` gains three columns, which the regional workers' older code leaves alone (its upsert names only its own columns):

- `learn_until timestamptz`: NULL for existing rows (no learning). New rows get it from the new code, which sets it to the first answer + 24 h.
- `new_sets timestamptz[] NOT NULL DEFAULT '{}'`: when each new set was seen. The array is trimmed to the last 7 days on every save.
- `rotating boolean NOT NULL DEFAULT false`.

## Where

- `internal/checks/dnschange.go`: the rules in `FoldDNS`, unit-tested on their own.
- `internal/checks/dnsstore.go`: load and save the new columns.
- `internal/incidents/dnschange.go` and the changes endpoint: `rotating` and `learning_until` beside `current`.
- Web: the DNS changes section says when a record is learning or rotating. The strict toggle's hint and the docs describe the rules.
- Copy: the DNS monitoring docs article, `llms.txt` and `docs/api.md`.

## Feature sync

- **Changed:** the docs article, `llms.txt`, `docs/api.md` (two fields), the form hint and the monitor page.
- **Didn't apply:** pricing cards and the FAQ (change alerts are listed already, with no detail on rotation), emails and alerts (unchanged
  wording), and legal (no new data: the answers were already stored).
