# Plan: GraphQL checks

Status: **built** (2026-12-24), for website and API monitors and the steps of multi-step checks. The open questions at the end were built as
proposed (the choice beside the body, steps in the same release, the landing line). Where the build differs from this plan:

- **`suggest_monitors` doesn't suggest GraphQL.** Discovery (`internal/discovery`) promises to send only GET requests to fixed paths, and a GraphQL
  probe would be a POST to the customer's site. The MCP tools take `graphql_query`, and their descriptions say a query is read-only.
- **A pasted body with `extensions` stays text.** The stored request has no place for them, so converting would drop them (an Apollo persisted
  query would stop working). A persisted query sent as text counts as a write; `recheck: always` re-checks it.
- **The end-to-end proof** is `internal/worker/graphql_integration_test.go`: a monitor saved through the service is run by the real scheduler
  and worker against a local server that checks the GraphQL-over-HTTP request and answers as `application/graphql-response+json`, with
  `errors: null`, and with errors under status 200. It isn't a run against `graphql-js` or `gqlgen`.

Customers can already check a GraphQL API: it is a POST with a JSON body, and JSON checks can read the answer. Two things make that worse than
it should be:

1. **HawkEye treats every POST as a request that changes data.** A GraphQL query, which only reads, therefore needs a verified email
   address, runs at most every 5 minutes (`MinWriteIntervalSeconds`), and is never re-checked before alerting unless the customer sets
   `recheck: always`. A Pro customer who wants their API checked every minute can't have it.
2. **GraphQL reports most failures with HTTP 200.** A resolver that fails returns `{"data": null, "errors": [...]}` with status 200, so a
   status check passes while the API is broken. The customer has to know to add a JSON check for `errors`.

This plan adds a **GraphQL** body format: the customer writes the query and variables, HawkEye works out whether it is a query or a mutation,
and treats a query like any other read-only request. The form also adds the check that catches GraphQL errors.

## What changes for customers

- In the monitor form's **Request** section, a POST body has two formats: **Text or JSON** (today's) and **GraphQL**. GraphQL shows a
  **Query** box, a **Variables** box (JSON, optional) and, when the query holds more than one operation, an **Operation** choice.
- **A query is a read.** It gets the plan's shortest interval (Free 5 minutes, Pro 1 minute, Agency 30 seconds), needs no verified email,
  and is re-checked before alerting like a GET.
- **A mutation is a write**, exactly as a POST is today: verified email, at most every 5 minutes (1 with `repeat_safe`, since 2026-12-26), re-checked only with `recheck: always`.
- **Subscriptions are refused** with a field error: HawkEye sends one request and reads one response.
- Switching to GraphQL adds the JSON check **`errors[0]` does not exist**, unless the monitor already checks `errors`. It fails when the
  answer has at least one error and passes when `errors` is missing, `null` or empty (`lookup` in `internal/checks/request.go` finds nothing
  in all three cases), so servers that send `"errors": null` don't fail. The customer can remove it.
- The alert says which check failed ("`errors[0]` exists"), never the error text, as for every JSON check. With **Keep the start of failed
  responses** on, the incident shows the start of the answer, error messages included.

## The design

### Storing it

One migration adds two columns to `monitors` and to `monitor_steps`:

```sql
ALTER TABLE monitors ADD COLUMN body_format text NOT NULL DEFAULT 'text' CHECK (body_format IN ('text', 'graphql'));
ALTER TABLE monitors ADD COLUMN graphql_operation text CHECK (graphql_operation IN ('query', 'mutation'));
-- and the same two on monitor_steps
```

- `body` keeps the request body exactly as it is sent: for GraphQL, the JSON document `{"query": …, "operationName": …, "variables": …}`.
  The checker therefore needs no change: it already sends a JSON body as `application/json` (`internal/checks/checker.go`), and neither does
  the private location agent.
- `graphql_operation` is **worked out by the server when the monitor is saved**, never taken from the client. It is `NULL` for a text body.
  Storing it lets SQL that decides "is this request read-only" stay one expression (see *Re-checks*).
- Both columns are additive with defaults, so the release before this one runs against the new schema without noticing.

### The API

Website, API and multi-step monitors (and each step) accept a `graphql` object in place of `body`:

```json
{
  "method": "POST",
  "url": "https://api.example.com/graphql",
  "graphql": {
    "query": "query Health { status { ok } }",
    "variables": { "region": "us" },
    "operation_name": "Health"
  }
}
```

- `graphql` and `body` can't both be set; `graphql` requires `method: POST`.
- The server builds `body` from it (keys in the order above, `variables` and `operationName` only when given) and sets `body_format` and
  `graphql_operation`.
- Responses return `graphql` (with `operation`: `query` or `mutation`, read-only) for these monitors and `body: null`, and `body` as today for the
  rest. `body_format` is in responses too, so a client can tell them apart without guessing.
- `query` is required and counts toward the existing 64 KB body limit (`monitors.MaxBodyBytes`), as do the variables. `variables` must be a JSON object.

### Telling a query from a mutation

A small scanner, `internal/monitors/graphqlop.go`, reads the query text. It is not a full parser: it finds the document's top-level
definitions and the type of the operation that will run.

- It skips whitespace, commas, `#` comments, strings and block strings (`"""…"""`), and tracks `()`, `[]` and `{}` so that nothing inside a
  selection set, an argument list or a default value counts as a definition.
- At the top level, `query`, `mutation` or `subscription` starts an operation (its name, if any, is the next name). A `{` on its own is an
  anonymous query. `fragment` definitions are skipped. Anything else (`type`, `schema`, `extend` …) is refused: "This is a schema, not a
  query."
- The operation that runs is the one named by `operation_name`, or the only one in the document. Several operations and no name, or a name
  that isn't there, are field errors, as the GraphQL spec requires the server to refuse them anyway.

The scanner doesn't check that the query is valid GraphQL. A query the server refuses fails the check, and **Test request** in the form shows
the server's own message before the customer saves. A hand-written scanner keeps a new Go module out of `go.mod` (no slower deploy) and out of
the private location agent, and the web form needs the same answer as the server: the form's copy is `web/src/graphqlOperation.ts`, and both read
one table of cases, `internal/monitors/testdata/graphql_operations.json` (comments, strings holding `mutation`, block strings, fragments before
the operation, directives, default values with braces, several operations).

Persisted queries (an `extensions.persistedQuery` hash and no query text) and batched requests (a JSON array) can't be classified. They stay
in **Text or JSON** mode, where they count as writes, as today.

### Where "write" is decided

`monitors.IsWriteMethod(method)` is called in about ten places (the interval minimum, the verified-email rule in `httpapi`, bulk tag actions,
workflow drafts, the MCP workflow tool). They all change to one function that takes the request, not only its method:

```go
// SendsWrite reports whether a request may change state on the target: a POST, PUT, PATCH or DELETE, except a GraphQL query.
func SendsWrite(method, graphqlOperation string) bool
```

`checks.WriteMethod` stays as it is; the agent never needs this decision.

### Re-checks

`internal/results/store.go` decides `readOnly` in SQL from the method of the monitor and of each step (`writeMethodsSQL`). Both conditions
become "a write method and not a GraphQL query":

```sql
NOT (upper(method) IN ('POST','PUT','PATCH','DELETE') AND graphql_operation IS DISTINCT FROM 'query')
```

During the deploy, a regional worker still running the old code treats a GraphQL query as a write and skips its re-check. That costs at most
one slower confirmation and needs no handling.

### The form

- The **Text or JSON / GraphQL** choice sits above the body when the method is POST. Choosing GraphQL fixes the method at POST.
- The query box is monospace, with no autocomplete: autocomplete would mean HawkEye's servers sending introspection queries to the customer's
  API as they type.
- The interval hint uses `web/src/graphqlOperation.ts` to say, as soon as a mutation is typed, that it runs at most every 5 minutes. The
  server's answer is what counts.
- **Test request** (`web/src/components/TestRequest.tsx`) works unchanged: it sends the built body.
- Switching back to **Text or JSON** keeps the built JSON body, so nothing typed is lost.

### Imports

- **Postman**: a `graphql` body already becomes `{query, variables}` (`web/src/postman.ts`). The draft now uses the GraphQL format, so its
  queries become reads with the plan's interval, and it gets the `errors[0]` check.
- **cURL**: a POST whose body is a JSON object with a string `query` field and at most `variables`, `operationName` and `extensions` opens in
  GraphQL format, with a note saying so. The customer can switch back.
- **OpenAPI**: nothing; OpenAPI doesn't describe GraphQL.

### Claude (MCP)

`create_monitor` and `create_workflow` accept the same `graphql` object, and `suggest_monitors` suggests a GraphQL query (`{ __typename }`,
which every GraphQL server answers) for an address ending in `/graphql`. The tool descriptions say that a query counts as read-only.

## Not in this plan

- **GraphQL over GET.** The GraphQL-over-HTTP spec allows queries in the URL, but many servers refuse them (Apollo Server's CSRF protection does
  unless the request carries a special header). POST works everywhere, and with this plan it is no longer treated as a write.
- **Subscriptions**, file uploads (the multipart spec), batched requests and classifying persisted queries.
- **Autocomplete or schema browsing** (see *The form*).
- **Alerting when the schema changes.** It would need introspection on every check and a stored schema to compare against. If customers ask,
  it is a separate plan.
- **gRPC.** Discussed on 2026-12-24: only the standard health check would be worth building, and only once customers ask.

## Order of work

1. **Server**: the migration, `graphqlop.go` with the shared cases, `SendsWrite` at every call site, the `graphql` API field, the re-check
   SQL. Tests: the case table; saving a query monitor at the plan's interval without a verified email; a mutation still needing both; the
   re-check of a GraphQL query (an integration test with `TEST_DATABASE_URL`).
2. **Form**: the format choice, the query and variables boxes, the operation choice, the default `errors[0]` check, the interval hint; the
   same case table in `graphqlOperation.test.ts`.
3. **Imports and MCP**: Postman, cURL, the two MCP tools and `suggest_monitors`.
4. **Multi-step checks**: the same `graphql` object on steps, using the `monitor_steps` columns from step 1.
5. **Prove it end to end**: run a real GraphQL server locally (a few lines of `graphql-js` or `gqlgen` in Docker), and check a query, a
   query whose resolver fails with status 200, a mutation, and a server that answers with `application/graphql-response+json`. Never a
   public GraphQL API from tests.

## Every feature also updates

- **Pricing cards**: nothing. API checks are on every plan, and so are these.
- **Landing page**: the "Websites and APIs" card already has four lines, the most a group may have (`web/CLAUDE.md`). Fold GraphQL into the
  first one, for example "Checks of REST and GraphQL APIs: status, text and JSON values". The FAQ answer "Can I monitor an API?" gains one
  sentence: GraphQL queries are checked like any read-only request, and the `errors` list is checked for you.
- **Public docs**: a new article, "Monitor a GraphQL API" (`/docs/graphql-monitoring`): its route in `web/src/App.tsx`, its `seo.ts` entry and
  its path in the `@app` regex in `deploy/Caddyfile`. `docs/api.md` gains the `graphql` field. `web/public/llms.txt` and `README.md` gain a
  line each.
- **Internal docs**: `docs/plan-synthetic-api.md`'s "Not in this plan" points here for GraphQL.
- **Legal pages**: nothing. The query is request content like today's bodies; no new data is collected. Credentials still belong in the
  auth settings or headers, which are stored encrypted, not in the variables; the form's hint says so.
- **Emails and alerts**: nothing new. A failed `errors[0]` check is worded like every JSON check.
- **Compare pages**: check whether any competitor page lists GraphQL, and update HawkEye's side if it does.

## Open questions for the owner

1. **The name of the choice in the form.** "Text or JSON / GraphQL" above the body, as proposed, or a separate "API type" choice at the top of
   the form.
2. **Multi-step checks in the same release, or after.** Steps are where signing in and then querying an API happens, so they are worth having,
   but website and API monitors can ship first.
3. **The landing line.** The wording above, or GraphQL only in the FAQ and docs.
