import type { ReactNode } from 'react'
import { Link } from 'react-router'
import { brand } from '../brand'

/**
 * The landing page's two night-Earth panels (the /monitoring page's art): AI root cause analysis and working with AI agents. Copy on the left,
 * a mockup on the right, stacked on phones. Both mockups are sample data, labeled as such, and show only what HawkEye really does: the analysis
 * mirrors what internal/incidentanalysis returns (a category, evidence, the likely cause and a next step; a recent deploy is sent as "minutes
 * before the outage"), and the chat uses the MCP server's real tool names (internal/mcpserver/tools.go).
 */
function EarthPanel({ id, eyebrow, title, children, art }: { id: string; eyebrow: string; title: ReactNode; children: ReactNode; art: ReactNode }) {
  return (
    <section className="showcase" aria-labelledby={id}>
      <img className="showcase-bg" src={brand.art.earth} alt="" width={1774} height={887} loading="lazy" decoding="async" />
      <div className="showcase-copy">
        <p className="showcase-eyebrow">{eyebrow}</p>
        <h2 id={id}>{title}</h2>
        {children}
      </div>
      <div className="showcase-art">{art}</div>
    </section>
  )
}

// Response times of the sample monitor before the outage (ms), drawn as a line; the check then fails, drawn in red at the top.
const TIMES = [410, 430, 405, 440, 420, 415, 435, 425, 1900, 2600]

function Sparkline() {
  const w = 300, h = 70, max = 2800
  const step = w / (TIMES.length + 3)
  const pts = TIMES.map((t, i) => `${(i * step).toFixed(1)},${(h - (t / max) * h).toFixed(1)}`)
  const lastX = (TIMES.length - 1) * step
  return (
    <svg className="showcase-spark" viewBox={`0 0 ${w} ${h}`} preserveAspectRatio="none" aria-hidden="true">
      <polyline points={pts.join(' ')} fill="none" stroke="#7fb4ff" strokeWidth="2" vectorEffect="non-scaling-stroke" />
      <line x1={lastX} y1={2} x2={w} y2={2} stroke="#ff6b7d" strokeWidth="3" strokeDasharray="6 4" vectorEffect="non-scaling-stroke" />
    </svg>
  )
}

export function RootCauseShowcase() {
  return (
    <EarthPanel
      id="rca-h"
      eyebrow="AI incident response"
      title={<>Root cause, <span className="gold">not just alerts.</span></>}
      art={
        <div className="rca-stack">
          <div className="glass rca-incident">
            <p className="glass-label"><span className="dot down" aria-hidden="true" /> Incident open · Checkout API</p>
            <p className="glass-title">Checkout API is offline</p>
            <p className="glass-mono">502 Bad Gateway · 3 of 3 locations</p>
            <Sparkline />
          </div>
          <div className="glass rca-card">
            <p className="rca-head">
              <img src={brand.icons.rootCause} alt="" width={40} height={40} />
              <span className="glass-title">Root cause analysis</span>
              <span className="rca-ai">AI</span>
            </p>
            <ul className="rca-evidence">
              <li><span className="tag ok">Network</span> DNS, connect and TLS: 95 ms, as usual</li>
              <li><span className="tag bad">Server</span> The CDN answered, but your server behind it did not</li>
              <li><span className="tag info">Change</span> Started 6 minutes after a deploy finished</li>
            </ul>
            <p className="rca-cause"><strong>Likely cause:</strong> the deploy left the application failing behind the CDN.</p>
            <p className="rca-next"><strong>First thing to check:</strong> that deploy’s logs, or roll it back.</p>
          </div>
        </div>
      }
    >
      <p>
        Every outage alert says what HawkEye’s check saw. Turn on AI analysis and Claude adds the <strong>likely cause</strong> and the{' '}
        <strong>first thing to check</strong>.
      </p>
      <p className="showcase-note">On every plan. Labeled as AI analysis that may be wrong. Shown with sample data.</p>
    </EarthPanel>
  )
}

type Turn = { ask: string; tool: string; answer: ReactNode }

const CHAT: Turn[] = [
  { ask: 'Why is checkout down?', tool: 'get_incident', answer: <><strong>Checkout API</strong> has been offline since 2:20 PM: your CDN gets a 502 from the server. It started 6 minutes after a deploy.</> },
  { ask: 'How was uptime this month?', tool: 'get_uptime', answer: <><strong>99.98%</strong> over the last 30 days, across 12 monitors.</> },
  { ask: 'Add a monitor for api.example.com/v2/orders', tool: 'create_monitor', answer: <><span className="chat-ok">✓ Monitor created</span> for api.example.com/v2/orders, checked every 5 minutes.</> },
]

export function AgentShowcase() {
  return (
    <EarthPanel
      id="agents-h"
      eyebrow="Works with your AI agents"
      title={<>Just <span className="gold">ask.</span></>}
      art={
        <figure className="glass chat" aria-label="A sample conversation with an AI assistant connected to HawkEye">
          <div className="chat-bar">
            <span className="chat-dots" aria-hidden="true"><i /><i /><i /></span>
            <span>AI assistant</span>
            <span className="chat-live"><span className="dot up" aria-hidden="true" /> HawkEye connected</span>
          </div>
          <div className="chat-body">
            {CHAT.map((t) => (
              <div key={t.tool} className="chat-turn">
                <p className="chat-ask">{t.ask}</p>
                <div className="chat-answer">
                  <p className="chat-tool">▸ {t.tool}</p>
                  <p>{t.answer}</p>
                </div>
              </div>
            ))}
          </div>
        </figure>
      }
    >
      <p>
        Connect <strong>Claude</strong>, <strong>Claude Code</strong>, <strong>Codex</strong> or any <strong>MCP</strong> client, and check uptime, read
        incidents and add monitors in plain words.
      </p>
      <ul className="showcase-chips">
        <li>Claude</li>
        <li>Claude Code</li>
        <li>Codex</li>
        <li>MCP server</li>
      </ul>
      <p className="showcase-links">
        <Link to="/docs/claude">Set up with Claude</Link>
        <Link to="/docs/codex">Set up with Codex</Link>
      </p>
      <p className="showcase-note">Shown with sample data.</p>
    </EarthPanel>
  )
}
