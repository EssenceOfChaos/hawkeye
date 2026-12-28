# Plan: a cron expression builder

Status: **approved and built** (2026-12-27). Build plan: `docs/superpowers/plans/2026-12-27-cron-builder.md`.

## Why

The free tool at `/tools/cron-expression-explainer` turns a cron expression into words. Many people have the opposite problem: they know when a job
should run and want the expression. They search for a "cron expression generator" or "builder", and the page can't claim either word until it does that.
A visitor who has just built a schedule is also a good fit for a heartbeat monitor.

## Goals

- Pick a schedule and get its cron expression, explained and with its next runs, on the same page.
- Pasting an expression and shared `?cron=` links keep working exactly as now.
- The explainer describes uneven steps correctly. Today it calls `*/45 * * * *` "Every 45 minutes", but it runs at :00 and :45.

## Non-goals

- Seconds, years and Quartz syntax.
- Building every possible expression. Ranges of hours, several times a day and chosen months are still typed.
- The builder on the signed-in monitor form. It could reuse `web/src/tools/cronBuilder.ts` later.
- Any server, API or database change. Expressions never leave the browser.

## Approaches

1. **On the existing page (chosen).** One tool, one address, and existing links keep their value.
2. **A separate generator page.** It could match those searches more closely, but it splits links between two nearly identical tools, with two sets of
   copy to keep in step.
3. **Builder only, in place of the explainer.** Drops what the page already does well.

## Design

```
Cron Expression Generator and Explainer

Cron expression builder
Runs: (Minutes) (Hourly) (Daily) [Weekly] (Monthly)
On:   [Mon][Tue][Wed][Thu][Fri] Sat  Sun
At:   8:30 AM

Cron expression   30 8 * * 1-5   [Copy]
"At 8:30 AM, on weekdays"
Next runs: ...
```

**One source of truth.** The expression is the only state. The builder's choices are read from it, and changing a choice writes a new expression, so the
two can't disagree.

| Runs | Choices | Writes |
|---|---|---|
| Minutes | every 1, 2, 3, 4, 5, 6, 10, 12, 15, 20 or 30 minutes | `* * * * *` or `*/n * * * *` |
| Hourly | minutes past the hour, 0 to 59 | `m * * * *` |
| Daily | a time | `m h * * *` |
| Weekly | one or more days, a time | `m h * * days` |
| Monthly | one day, 1 to 31, and a time | `m h d * *` |

- Minutes offers only the steps that divide 60, so the gap is always the same.
- Three or more days in a row are written as a range (`1-5`). All seven are written `0-6`, not `*`, so ticking the last day doesn't jump to Daily.
- The last ticked day can't be unticked: a weekly schedule needs a day.
- Changing how often it runs keeps the time where both kinds have one. Otherwise the defaults are every 5 minutes, minute 0, 9:00 AM, Monday to Friday
  and the 1st.
- **Custom:** when a valid expression doesn't fit the table, a Custom label is shown selected and the expression is left alone. It can't be picked,
  because it has no choices of its own. Picking anything else replaces the expression. While an expression is invalid, nothing is selected.
- **Copy** copies the expression and says so. It is disabled while the expression is invalid.

**Uneven steps.** A minute step that doesn't divide 60 is described by its minutes ("At 0 and 45 minutes past the hour"). An hour step that doesn't divide
24 is described with where it starts and ends. Both get a note that steps count from the start of the hour or day, so the gap isn't
steady. The note says nothing about the last gap: it depends on which hours and days run.

**Copy that changes.** Page title, description, heading, structured data and share image; the tools list; the cron docs article's link; `llms.txt`;
`docs/architecture.md`; the README's list of free tools, which leaves this one out today. The address, the analytics tool name and the Caddy route stay.
Pricing cards, the home page, legal pages and emails don't apply: there is no plan limit and no new data collected.

## Left to the builder of this

Spacing and exact styles, using the existing `.chip`, `.filters` and `.field` classes.
