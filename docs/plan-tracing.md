# Plan: checks that land in your tracing (Jaeger and OpenTelemetry)

Status: done (December 2026). Steps 1, 2 and 3 built, step 4's guide written (`/docs/jaeger-monitoring`, with a section on OTLP export) and the
post published. Left: posting in CNCF Slack, and a follow-up about OTLP export once it is live.

## Why

Teams that run distributed tracing (Jaeger, Grafana Tempo, Honeycomb, Datadog and others, nearly all fed by OpenTelemetry) already have the
answer to "why did that check fail?" in their traces. HawkEye can hand them the trace instead of making them search for it. That is a reason
for this audience to pick HawkEye over an uptime tool that stops at "HTTP 502", and it is something to write about in their communities (Jaeger
and OpenTelemetry channels on CNCF Slack).

A library, as `hawk_eye` is for Oban, does not fit here: people don't add libraries to Jaeger, and since Jaeger v2 it is an OpenTelemetry
Collector distribution fed by standard SDKs. A Collector component (turning spans into heartbeat pings) would need a custom Collector build or
acceptance into the contrib distribution; few would install it. Not planned.

## What already exists

Website and API monitors have `trace_context` (off by default; `docs/api.md`, "Trace context"). Each check sends a W3C header,
`traceparent: 00-<trace id>-<span id>-01`, with a new random trace ID, marked sampled so parent-based samplers keep it. The ID is stored with
the result (`check_results.trace_id`) and shown in the check history, to copy into the tracing tool's search.

## Step 1: a link to the trace (built)

A monitor's **trace link** (`monitors.trace_url`, API `trace_url`) is an address with `{trace_id}` in it, such as
`https://jaeger.example.com/trace/{trace_id}` (Jaeger's UI, port 16686 by default, opens a trace at `/trace/<id>`). Where a check's trace ID is
shown, HawkEye shows the link with the ID filled in:

- the check history (`trace_url` on each result in `GET /monitors/:id/results`, and a link in the app);
- the incident's failure snapshot: the confirming check's trace ID is kept with it (`incident_snapshots.trace_id`), with the link;
- outage alerts: a "Trace" line in email, chat apps and PagerDuty's details, and `trace_id` / `trace_url` in the webhook payload's snapshot.

Decisions:

- **Per monitor, not per organization.** Teams often trace production and staging into different backends, and a per-monitor setting follows
  the monitor's own edit permissions (an organization setting would be owner-only, like AI analysis, and a member could otherwise point
  everyone's alerts at a link of their choosing). Copying a monitor (`POST /monitors/:id/copy`) keeps it. An organization-wide default, or
  the form suggesting the link another monitor uses, can follow if people ask.
- **A link, never a request.** HawkEye never fetches the trace link, so it may point anywhere the reader can reach, including an internal
  Jaeger. Validation: `http` or `https`, a host, no user name or password, at most 500 characters, `{trace_id}` at least once. The trace ID is
  32 lower-case hex digits, so filling it in can't change the link's meaning.
- Only where trace context is on: the link needs a trace ID. Saving a link with trace context off is allowed (it is kept for when it is turned
  on), on website, API and multi-step monitors only.
- Works for any tool whose trace page has the ID in its address: Jaeger (`/trace/{trace_id}`), Grafana with Tempo (an Explore link with the ID),
  Honeycomb (`.../trace?trace_id={trace_id}`), and others. The docs give Jaeger's form; the others vary by account and version.

## Step 2: one trace per multi-step run (built)

Multi-step API checks accept `trace_context`. A run picks one trace ID; each step sends `traceparent` with that trace ID and its own span ID,
so the run's requests appear as one trace, and the result keeps the ID like any check. A step header named `traceparent` conflicts with it, as
for single checks. Test runs from the form (`POST /monitors/test-workflow`) don't send it.

## Step 3: HawkEye's own spans in the customer's tracing (built)

Today the customer's server span names a parent (HawkEye's request) that never arrives; Jaeger flags the missing parent, and the trace shows
nothing of where the time went before the server saw the request. With **OTLP export**, HawkEye sends each traced check's own spans to the
customer's OTLP/HTTP endpoint, so that parent is a real span.

Decisions (owner, 2026-12-16):

- **Pro and Agency** (`plans.otlp_export_enabled`, like `tcp_enabled`). Free keeps trace links.
- **One endpoint per organization**, set by the owner (like AI analysis): the endpoint's credentials stay owner-only. Every monitor with
  `trace_context` on exports there; there is no per-monitor switch.

Design:

- **Spans per check.** A root span `HawkEye check` (kind internal; the monitor, location and result as attributes; status error on failure),
  and a client span per request whose span ID is the one sent in `traceparent`, so the customer's server span hangs under it. Under each
  request, spans for DNS, connect, TLS and server wait from `checks.Timings`, laid end to end from the request's start (each phase is summed over
  redirects, so with redirects their placement is approximate). A multi-step run: one root, a request span per step. Names and attributes carry
  the method, host and path, never the query string, headers, bodies or values (workflow steps are already redacted).
- **Never in the way of a check.** The worker adds the spans to `otlp_span_queue` after recording the result, in one `INSERT … SELECT` that
  writes nothing unless the organization's export is on and its plan includes it. The queue holds at most 10,000 checks per organization;
  past that new spans are dropped and counted.
- **Sending.** A job on the primary (it holds the secrets box) claims up to 100 queued checks of one organization with `FOR UPDATE SKIP
  LOCKED`, sends them in one OTLP/HTTP JSON request (`POST <endpoint>/v1/traces`) through `safehttp` (public addresses, port 443, no
  redirects), and deletes them on any 2xx. 429, 502, 503, 504 and no answer retry with backoff (honoring `Retry-After`, up to 5 attempts); other 4xx drop the batch.
  Rows older than an hour are dropped. A batch interrupted by a shutdown goes back without counting an attempt. Each outcome updates the setting's `last_success_at` / `last_error` for the app, and a counter
  (`hawkeye_otlp_spans_total{outcome}`).
- **The setting.** `otlp_exports` (one row per organization): `endpoint` (https, a host, port 443, no user name or password, no query; `/v1/traces`
  is added unless it ends with it) and up to 5 `headers`, sealed with the organization as context; values are write-only. `GET`, `PUT` and
  `DELETE /otlp-export` (changes owner-only, in the security log) and `POST /otlp-export/test`, which sends one test span at once and returns
  the endpoint's answer. A downgrade stops exports at the next enqueue (and the job drops what was queued); the setting is kept for an upgrade.
  A saved header value is never sent to another host: changing the endpoint's host means entering it again. In the app it is on the API keys
  page, beside the connected apps.
- **Reach.** Hosted backends (Grafana Cloud, Honeycomb, Datadog's OTLP intake, an OpenTelemetry Collector behind HTTPS) work; a Jaeger on a
  private network doesn't until private locations exist (`docs/plan-private-locations.md`).
- **Checked against a real Jaeger** (2026-12-16, Jaeger 2.23.0 on a laptop, through the real worker and export job): Jaeger accepted the batch;
  the site's server span sat under HawkEye's request span with no missing-parent warning; a failed check (503) showed as errors on the check
  and the request, with "Received HTTP 503" and the status code; the monitor's query string (`?api_key=…`) was in no span. DNS, connect and TLS
  spans need a real https site to appear (on a laptop they take 0 ms, and empty phases are skipped).

## Step 4: content

- **The guide** (`/docs/jaeger-monitoring`, written): trace links to the Jaeger UI, then monitoring Jaeger itself. HawkEye's public locations
  reach only ports 80 and 443 (and the fixed TCP list, which has none of Jaeger's ports), so the guide monitors what customers publish over
  HTTPS: the UI, the documented query API (`/api/v3/services`, a JSON check that a service is listed; the older `/api/services` is unofficial),
  and an OTLP/HTTP receiver (`POST /v1/traces` with `{}`, which the OTLP spec asks receivers to answer with 200). It says not to publish the
  health check (13133, `/status`): the healthcheckv2 README warns that it exposes the collector's internal state. Heartbeats for the
  Elasticsearch index cleaner and rollover cron jobs (not needed with ILM). Private locations would reach the ports directly; the guide doesn't
  mention them until they are built.
- **A post** for the Jaeger and OpenTelemetry communities: "Open the trace of a failed uptime check in one click." Posted by the owner on
  2026-12-16 in Jaeger's GitHub Discussions ("Show and tell"), about trace links and the guide only. Still to do: `#jaeger` on CNCF Slack (join
  through https://slack.cncf.io: the workspace's own sign-in page accepts only Linux Foundation addresses), and a follow-up in the same thread
  about OTLP export once it is deployed. `#opentelemetry` is for project-wide news, so it gets only the OTLP export follow-up, if anything.
  CNCF Slack forbids off-topic or repeated posts and direct messages offering services; OpenTelemetry's marketing guidelines ask vendors not to
  imply they are part of OpenTelemetry. Say HawkEye wrote it, and keep it a how-to.

## Not changed

The MCP tools don't expose `trace_context` or `trace_url` (assistants set up monitors from code; tracing is set in the app or the API). Pricing
cards and the FAQ don't list it (an extra, not something people shop for); the docs and the landing page's API answer cover it.
