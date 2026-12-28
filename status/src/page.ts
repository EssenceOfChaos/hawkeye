// The status page's HTML. Self-contained (inline styles, no fonts, images or scripts from anywhere), so it renders when HawkEye's own server is
// down. Everything that comes from the database is escaped.

import { FAVICON_DATA_URL } from './favicon'
import { LOGO_DATA_URL } from './logo'
import { activeWindow, days, downtimeIn, duration, percent, uptime, type IncidentStatus, type Outage } from './logic'

export interface Snapshot {
  now: number
  measuredSince: number | null
  components: { id: string; name: string; description: string; downSince: number | null; outages: Outage[] }[]
  incidents: {
    id: number
    title: string
    created_at: number
    resolved_at: number | null
    updates: { status: IncidentStatus; message: string; created_at: number }[]
  }[]
  /** Maintenance windows: upcoming and in progress, and those that ended in the last 90 days (for the uptime). */
  maintenance: { id: number; title: string; message: string; starts_at: number; ends_at: number; created_at: number }[]
}

const esc = (s: string) => s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!)

const day = (t: number) => new Date(t * 1000).toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric', timeZone: 'UTC' })
const stamp = (t: number) =>
  `${new Date(t * 1000).toLocaleString('en-US', { month: 'short', day: 'numeric', year: 'numeric', hour: 'numeric', minute: '2-digit', timeZone: 'UTC' })} UTC`

const statusWords: Record<IncidentStatus, string> = {
  investigating: 'Investigating', identified: 'Identified', monitoring: 'Monitoring', resolved: 'Resolved',
}

const BAR_DAYS = 90

// One icon per state, so no state is told apart by color alone. The words always follow, so screen readers skip the icon.
const svg = (d: string) => `<svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${d}</svg>`
const WARNING = svg('<path d="M12 3.5 22 20.5H2Z"/><path d="M12 10v4.5M12 17.4v.1"/>')
const ICONS: Record<string, string> = {
  up: svg('<circle cx="12" cy="12" r="9.5"/><path d="m7.8 12.3 2.9 2.9 5.6-6"/>'),
  minor: WARNING,
  major: WARNING,
  maint: svg('<circle cx="12" cy="12" r="9.5"/><path d="M12 11v5.5M12 7.5v.1"/>'),
  none: svg('<circle cx="12" cy="12" r="9.5"/><path d="M12 6.5V12l3.5 2.2"/>'),
}

/** What the bars' colors mean (days() in logic.ts decides them). Gray is explained only while some of the 90 days are from before measuring began. */
function key(s: Snapshot): string {
  const unmeasured = s.measuredSince === null || s.measuredSince > s.now - (BAR_DAYS - 1) * 86_400
  const items = [
    ['up', 'No downtime'], ['minor', 'Under an hour down'], ['major', 'An hour or more down'], ['maintenance', 'Planned maintenance'],
    ...(unmeasured ? [['none', `Not measured yet${s.measuredSince === null ? '' : ` (we started ${day(s.measuredSince)})`}`]] : []),
  ]
  return `<ul class="key" aria-label="What the colors mean">${items.map(([cls, words]) => `<li><span class="${cls}"></span>${esc(words)}</li>`).join('')}</ul>`
}

function banner(s: Snapshot): { cls: string; text: string } {
  const down = s.components.filter((c) => c.downSince !== null)
  if (s.measuredSince === null) return { cls: 'none', text: 'Measuring has just started' }
  if (down.length > 0 && activeWindow(s.maintenance, s.now)) return { cls: 'maint', text: 'Scheduled maintenance in progress' }
  if (down.length === 0) return { cls: 'up', text: 'All systems operational' }
  if (down.length === s.components.length) return { cls: 'major', text: 'Major outage' }
  return { cls: 'minor', text: `${down.map((c) => c.name).join(' and ')}: outage` }
}

function component(s: Snapshot, c: Snapshot['components'][number]): string {
  const up90 = uptime(c.outages, s.now - BAR_DAYS * 86_400, s.now, s.measuredSince ?? s.now, s.maintenance)
  const bars = days(c.outages, BAR_DAYS, s.now, s.measuredSince, s.maintenance)
    .map((d) => {
      const planned = d.maintenanceSeconds > 0 ? `${duration(d.maintenanceSeconds)} of planned maintenance` : ''
      const label = d.status === 'none' ? `${day(d.start)}: not measured yet`
        : d.status === 'up' ? `${day(d.start)}: no downtime`
          : d.status === 'maintenance' ? `${day(d.start)}: ${planned}, no other downtime`
            : `${day(d.start)}: down ${duration(d.downSeconds)}${planned ? `, and ${planned}` : ''}`
      // The label is screen reader text, and the tooltip on hover (no title attribute: the browser's own tooltip waits about a second).
      return `<li class="${d.status}"><span class="tip">${esc(label)}</span></li>`
    })
    .join('')
  const state = c.downSince === null ? `<span class="state up">${ICONS.up}Operational</span>`
    : activeWindow(s.maintenance, s.now) ? `<span class="state maint">${ICONS.maint}Under maintenance</span>`
      : `<span class="state major">${ICONS.major}Down since ${esc(stamp(c.downSince))}</span>`
  return `<section class="component" aria-labelledby="c-${c.id}">
  <div class="row"><h2 id="c-${c.id}">${esc(c.name)}</h2>${state}</div>
  <p class="hint">${esc(c.description)}</p>
  <ol class="bars" aria-label="${esc(c.name)}, each of the last ${BAR_DAYS} days">${bars}</ol>
  <div class="row hint scale"><span>${BAR_DAYS} days ago</span><span>${esc(percent(up90))} uptime</span><span>Today</span></div>
</section>`
}

function incident(i: Snapshot['incidents'][number]): string {
  const updates = i.updates
    .map((u) => `<li><strong>${statusWords[u.status]}</strong> <time datetime="${new Date(u.created_at * 1000).toISOString()}">${esc(stamp(u.created_at))}</time><p>${esc(u.message)}</p></li>`)
    .join('')
  return `<article class="incident${i.resolved_at === null ? ' open' : ''}">
  <h3>${esc(i.title)}</h3>
  <ol class="updates">${updates}</ol>
</article>`
}

/**
 * A maintenance window: when it runs, what it is for, and when it was announced (always before it started). Once it is over, it also says how much
 * downtime was recorded inside it, so the window's length is never read as the length of an outage.
 * The two texts look different on purpose: the announcement (written by us) is a quoted note with an accent bar, and the outcome (measured by the
 * page itself) is a small labeled line, so a reader never takes our words for a measurement or the other way around.
 */
function maintenance(s: Snapshot, w: Snapshot['maintenance'][number]): string {
  const now = s.now
  const phase = w.ends_at <= now ? 'Completed' : w.starts_at <= now ? 'In progress' : 'Scheduled'
  let outcome = ''
  let d0 = false // no downtime was measured inside the window
  if (w.ends_at <= now) {
    const d = downtimeIn(s.components, w, now)
    d0 = d.seconds === 0
    outcome = d.seconds === 0
      ? 'No downtime was recorded during this window.'
      : `${d.names.join(' and ')} ${d.names.length > 1 ? 'were' : 'was'} unavailable for about ${duration(d.seconds)} of it.`
  }
  return `<article class="incident maint${w.ends_at > now ? ' open' : ''}">
  <h3>Planned maintenance: ${esc(w.title)}</h3>
  <p><strong>${phase}</strong> · ${esc(stamp(w.starts_at))} to ${esc(stamp(w.ends_at))} (${esc(duration(w.ends_at - w.starts_at))} window)</p>
  ${w.message ? `<p class="message">${esc(w.message)}</p>` : ''}
  ${outcome ? `<p class="outcome ${d0 ? 'clean' : 'down'}"><span class="label">Measured:</span> ${esc(outcome)}</p>` : ''}
  <p class="hint">Announced ${esc(stamp(w.created_at))}.</p>
</article>`
}

export function renderPage(s: Snapshot): string {
  const b = banner(s)
  const open = s.incidents.filter((i) => i.resolved_at === null)
  const past = s.incidents.filter((i) => i.resolved_at !== null)
  const coming = s.maintenance.filter((w) => w.ends_at > s.now).sort((x, y) => x.starts_at - y.starts_at)
  const done = s.maintenance.filter((w) => w.ends_at <= s.now && w.ends_at >= s.now - 30 * 86_400)
  // Past incidents and completed maintenance, newest first.
  const history = [
    ...past.map((i) => ({ at: i.created_at, html: incident(i) })),
    ...done.map((w) => ({ at: w.starts_at, html: maintenance(s, w) })),
  ].sort((x, y) => y.at - x.at)
  return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>HawkEye status</title>
<meta name="description" content="Whether HawkEye is up, measured every minute from outside HawkEye's own servers, with its uptime over the last 90 days and any incidents.">
<meta http-equiv="refresh" content="60">
<link rel="icon" type="image/png" sizes="32x32" href="${FAVICON_DATA_URL}">
<style>
:root { --navy: #091c33; --panel: #0f2744; --text: #eaf1fa; --muted: #a9b9cd; --gold: #e8b95e; --up: #56d364; --minor: #f0b429; --major: #ff8a80; --maint: #79b8ff; --none: #2a4262; }
* { box-sizing: border-box; }
body { margin: 0; background: var(--navy); color: var(--text); font: 16px/1.5 system-ui, -apple-system, "Segoe UI", sans-serif; }
main { max-width: 52rem; margin: 0 auto; padding: 1.5rem 1rem 3rem; }
header { display: flex; align-items: center; justify-content: space-between; gap: 1rem; flex-wrap: wrap; margin-bottom: 1.5rem; }
.brand { display: inline-flex; align-items: center; gap: .6rem; color: var(--muted); text-decoration: none; font-size: 1.25rem; }
.brand img { display: block; }
.icon { flex: none; width: 1.15em; height: 1.15em; }
a { color: var(--gold); }
h1 { display: flex; align-items: center; gap: .6rem; font-size: 1.1rem; margin: 0; padding: 1rem 1.25rem; border-radius: .6rem; }
h1.up .icon { color: var(--up); } h1.minor .icon { color: var(--minor); } h1.major .icon { color: var(--major); } h1.maint .icon { color: var(--maint); }
h1.up { background: #123d2a; } h1.minor { background: #4a3a12; } h1.major { background: #4d1f22; } h1.maint { background: #143457; } h1.none { background: var(--panel); }
h2 { font-size: 1.05rem; margin: 0; }
.component, .incident, .about { background: var(--panel); border-radius: .6rem; padding: 1rem 1.25rem; margin-top: 1rem; }
.row { display: flex; justify-content: space-between; align-items: baseline; gap: .75rem; flex-wrap: wrap; }
.hint { color: var(--muted); font-size: .875rem; margin: .25rem 0; }
.state { display: inline-flex; align-items: center; gap: .35rem; font-size: .9rem; font-weight: 600; } .state.up { color: var(--up); } .state.major { color: var(--major); } .state.maint { color: var(--maint); }
.bars { display: flex; gap: 2px; list-style: none; padding: 0; margin: .75rem 0 .25rem; height: 2.25rem; }
.bars li { flex: 1; border-radius: 2px; background: var(--none); position: relative; }
.bars .up { background: var(--up); } .bars .minor { background: var(--minor); } .bars .major { background: var(--major); } .bars .maintenance { background: var(--maint); }
/* Each day's label: hidden but read by screen readers, and shown at once as a tooltip above the bar on hover. Near either end it lines up with
   the bar's outer edge, so it never runs off the page. */
.tip { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
.bars li:hover { filter: brightness(1.25); }
.bars li:hover .tip { width: auto; height: auto; overflow: visible; clip: auto; bottom: calc(100% + 6px); left: 50%; transform: translateX(-50%); z-index: 1;
  padding: .3rem .55rem; border-radius: .35rem; background: #050f1d; border: 1px solid var(--none); color: var(--text); font-size: .8rem; pointer-events: none; }
.bars li:nth-child(-n+15):hover .tip { left: 0; transform: none; }
.bars li:nth-last-child(-n+15):hover .tip { left: auto; right: 0; transform: none; }
.key { display: flex; flex-wrap: wrap; gap: .35rem 1.1rem; list-style: none; margin: 1rem 0 0; padding: 0; color: var(--muted); font-size: .85rem; }
.key li { display: flex; align-items: center; gap: .4rem; } .key span { flex: none; width: .7rem; height: .7rem; border-radius: 2px; background: var(--none); }
.key .up { background: var(--up); } .key .minor { background: var(--minor); } .key .major { background: var(--major); } .key .maintenance { background: var(--maint); }
section.incidents h2 { margin-top: 2rem; }
.incident h3 { margin: 0 0 .5rem; font-size: 1rem; } .incident.open { border-left: 4px solid var(--minor); } .incident.maint.open { border-left-color: var(--maint); }
.incident p { margin: .25rem 0; }
.incident .message { white-space: pre-line; margin: .6rem 0; padding: .4rem 0 .4rem .8rem; border-left: 3px solid var(--maint); color: var(--text); font-size: 1rem; }
.incident .outcome { color: var(--muted); font-size: .875rem; }
.incident .outcome .label { font-weight: 600; text-transform: uppercase; letter-spacing: .04em; font-size: .75rem; margin-right: .25rem; }
.incident .outcome.clean .label { color: var(--up); } .incident .outcome.down .label { color: var(--minor); }
.updates { list-style: none; padding: 0; margin: 0; } .updates li + li { margin-top: .75rem; }
.updates time { color: var(--muted); font-size: .85rem; margin-left: .35rem; } .updates p { margin: .2rem 0 0; white-space: pre-line; }
footer { margin-top: 2rem; color: var(--muted); font-size: .85rem; }
@media (max-width: 480px) { .bars { gap: 1px; } .scale { flex-wrap: nowrap; gap: .4rem; font-size: .8rem; white-space: nowrap; } }
</style>
</head>
<body>
<main>
<header>
  <a class="brand" href="https://hawkeye.observer/"><img src="${LOGO_DATA_URL}" alt="HawkEye" width="152" height="30"> <span>status</span></a>
  <a href="https://hawkeye.observer/contact">Contact support</a>
</header>
<h1 class="${b.cls}">${ICONS[b.cls]}<span>${esc(b.text)}</span></h1>
${coming.map((w) => maintenance(s, w)).join('\n')}
${open.map(incident).join('\n')}
${s.components.map((c) => component(s, c)).join('\n')}
${key(s)}
<section class="incidents" aria-labelledby="past-h">
  <h2 id="past-h">Past incidents and maintenance</h2>
  ${history.length ? history.map((h) => h.html).join('\n') : '<p class="hint">No incidents or maintenance in the last 30 days.</p>'}
</section>
<section class="about">
  <h2>How this is measured</h2>
  <p class="hint">
    This page runs separately from HawkEye, so it stays up when HawkEye doesn’t. Every minute it loads HawkEye’s website and API, and HawkEye’s
    monitoring engine reports that checks are running on time. A component counts as down after two failures in a row, from the first of them.
    Planned maintenance is announced here before it starts; downtime inside its window is shown as maintenance and left out of the uptime, and
    anything outside it counts as usual.
    ${s.measuredSince ? `Measured since ${esc(day(s.measuredSince))}.` : ''}
  </p>
</section>
<footer>Updated ${esc(stamp(s.now))}. The page refreshes every minute.</footer>
</main>
</body>
</html>`
}
