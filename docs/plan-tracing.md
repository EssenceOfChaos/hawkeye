# Plan: checks that land in your tracing (Jaeger and OpenTelemetry)

Status: steps 1 and 2 built (December 2026), and step 4's guide written (`/docs/jaeger-monitoring`). Step 3 is a proposal.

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

## Step 3: HawkEye's own span in the customer's tracing (proposal)

Today the customer's backend span names a parent span (HawkEye's) that never arrives; Jaeger marks such traces with a warning, and the trace
has no record of where the request came from or where its time went before the server saw it. HawkEye could export each check as OTLP spans to
the customer's endpoint (Jaeger accepts OTLP on 4317 gRPC and 4318 HTTP):

- a root span "HawkEye check" (location, monitor, result, status code), with child spans for DNS, connect, TLS and server wait from the timings
  each check already records (`checks.Timings`); for a multi-step run, a root span for the run and one per step.

Work and risks before building:

- **Outbound connections to a customer address.** Through `safehttp` like every other request, so only public addresses; most Jaeger installs
  are internal, so this mostly helps hosted backends (Grafana Cloud, Honeycomb) and, later, private locations (`docs/plan-private-locations.md`).
- **Credentials.** OTLP endpoints need an API key header; stored sealed like monitor credentials, never shown again.
- **Volume and failure.** One export per check, batched per organization; an unreachable endpoint must never delay or fail checks (drop after a
  bounded queue, count drops, show "last export failed" in the app).
- **Plans.** Probably paid plans only; decide with pricing.
- OTLP over HTTP with protobuf or JSON (`/v1/traces`) avoids gRPC in the worker.

## Step 4: content

- **The guide** (`/docs/jaeger-monitoring`, written): trace links to the Jaeger UI, then monitoring Jaeger itself. HawkEye's public locations
  reach only ports 80 and 443 (and the fixed TCP list, which has none of Jaeger's ports), so the guide monitors what customers publish over
  HTTPS: the UI, the documented query API (`/api/v3/services`, a JSON check that a service is listed; the older `/api/services` is unofficial),
  and an OTLP/HTTP receiver (`POST /v1/traces` with `{}`, which the OTLP spec asks receivers to answer with 200). It says not to publish the
  health check (13133, `/status`): the healthcheckv2 README warns that it exposes the collector's internal state. Heartbeats for the
  Elasticsearch index cleaner and rollover cron jobs (not needed with ILM). Private locations would reach the ports directly; the guide doesn't
  mention them until they are built.
- **A post** for the Jaeger and OpenTelemetry communities: "Open the trace of a failed uptime check in one click." Not written yet; it should
  wait until trace links are live in production.

## Not changed

The MCP tools don't expose `trace_context` or `trace_url` (assistants set up monitors from code; tracing is set in the app or the API). Pricing
cards and the FAQ don't list it (an extra, not something people shop for); the docs and the landing page's API answer cover it.
