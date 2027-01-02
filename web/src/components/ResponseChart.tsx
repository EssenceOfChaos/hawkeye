import { useMemo } from 'react'
import { Area, CartesianGrid, ComposedChart, Line, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import type { RangeInfo, SeriesPoint } from '../api'
import { usualBand, withGaps, type Band, type Datum } from '../chartData'
import { formatDateTime, formatMs } from '../format'

interface Props {
  title: string
  points: SeriesPoint[]
  bucketSeconds: number
  range: RangeInfo
  /** True while a refetch is in flight: the previous chart stays visible, dimmed. */
  loading?: boolean
  /** What is usual for the monitor at each UTC hour (24 values each): drawn as a band behind the line on buckets of an hour or less. */
  usual?: { p50: number[]; p90: number[] }
}

type BandDatum = Datum & { band: Band | null }

function tickFormat(spanMs: number) {
  return (t: number) => {
    const d = new Date(t)
    return spanMs <= 2 * 86400000
      ? d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
      : d.toLocaleDateString([], spanMs > 366 * 86400000 ? { month: 'short', year: 'numeric' } : { month: 'short', day: 'numeric' })
  }
}

interface TipProps {
  active?: boolean
  payload?: { payload: BandDatum }[]
}

/** Values lead (strong), names follow. All text uses text tokens; the line key is a short stroke in the series color. */
function Tip({ active, payload }: TipProps) {
  const d = payload?.[0]?.payload
  if (!active || !d) return null
  return (
    <div className="chart-tip" role="status">
      <div className="tip-time">{formatDateTime(new Date(d.t).toISOString())}</div>
      <div className="tip-row">
        <span className="tip-key" aria-hidden="true" />
        <strong>{formatMs(d.avg)}</strong> <span>average</span>
      </div>
      <div className="tip-row sub"><strong>{formatMs(d.max)}</strong> <span>slowest</span></div>
      {d.band && (
        <div className="tip-row sub">
          Usually {d.band[0].toLocaleString()} to {d.band[1].toLocaleString()} ms at {String(new Date(d.t).getUTCHours()).padStart(2, '0')}:00 UTC
        </div>
      )}
      <div className="tip-row sub">
        <strong>{d.checks}</strong> <span>checks</span>
        {d.failed > 0 && <span className="tip-fail"> · <strong>{d.failed}</strong> failed</span>}
      </div>
    </div>
  )
}

export function ResponseChart({ title, points, bucketSeconds, range, loading, usual }: Props) {
  const data = useMemo((): BandDatum[] => {
    const d = withGaps(points, bucketSeconds)
    const band = usualBand(d, bucketSeconds, usual)
    return d.map((p, i) => ({ ...p, band: band[i] }))
  }, [points, bucketSeconds, usual])
  const banded = data.some((d) => d.band)
  const from = new Date(range.from).getTime()
  const to = new Date(range.to).getTime()
  const bucketLabel = bucketSeconds >= 172800 ? `${bucketSeconds / 86400} days` : bucketSeconds >= 3600 ? `${bucketSeconds / 3600} h` : `${bucketSeconds / 60} min`
  const failedTotal = points.reduce((n, p) => n + p.failed, 0)

  return (
    <figure className="chart" style={{ opacity: loading ? 0.55 : 1 }} aria-busy={loading || undefined}>
      <figcaption>
        <strong>{title}</strong>
        <span className="hint">
          {' '}
          · averages per {bucketLabel}
          {failedTotal > 0 && ` · ${failedTotal} failed check${failedTotal === 1 ? '' : 's'} in this period`}
        </span>
      </figcaption>

      {points.length === 0 ? (
        <p className="chart-empty">No checks have run in this period yet.</p>
      ) : (
        <div className="chart-plot" role="img" aria-label={`${title}. ${points.length} data points; a table view follows.${banded ? ' The shaded band is the usual range for each hour.' : ''}`}>
          {/* Height includes the x-axis band, so the card never needs an inner scrollbar. */}
          <ResponsiveContainer width="100%" height={260}>
            <ComposedChart data={data} margin={{ top: 8, right: 12, bottom: 0, left: 0 }} accessibilityLayer>
              <CartesianGrid vertical={false} stroke="var(--chart-grid)" strokeWidth={1} />
              <XAxis
                dataKey="t"
                type="number"
                scale="time"
                domain={[from, to]}
                tickFormatter={tickFormat(to - from)}
                stroke="var(--chart-grid)"
                tick={{ fill: 'var(--chart-text)', fontSize: 12 }}
                tickLine={false}
                minTickGap={48}
              />
              <YAxis
                width={52}
                stroke="var(--chart-grid)"
                tick={{ fill: 'var(--chart-text)', fontSize: 12 }}
                tickLine={false}
                axisLine={false}
                tickFormatter={(v: number) => (v >= 1000 ? `${v / 1000}s` : `${v}`)}
                label={{ value: 'ms', position: 'insideTopLeft', offset: 0, fill: 'var(--chart-text)', fontSize: 12 }}
              />
              <Tooltip content={<Tip />} cursor={{ stroke: 'var(--chart-text)', strokeWidth: 1 }} isAnimationActive={false} />
              {banded && (
                <Area type="monotone" dataKey="band" stroke="none" fill="var(--chart-line)" fillOpacity={0.12} connectNulls={false}
                  isAnimationActive={false} activeDot={false} />
              )}
              <Area type="monotone" dataKey="avg" stroke="none" fill="var(--chart-line)" fillOpacity={0.1} connectNulls={false} isAnimationActive={false} />
              <Line
                type="monotone"
                dataKey="avg"
                stroke="var(--chart-line)"
                strokeWidth={2}
                strokeLinecap="round"
                strokeLinejoin="round"
                dot={false}
                activeDot={{ r: 4, fill: 'var(--chart-line)', stroke: 'var(--surface)', strokeWidth: 2 }}
                connectNulls={false}
                isAnimationActive={false}
              />
            </ComposedChart>
          </ResponsiveContainer>
        </div>
      )}

      {range.clamped_to_retention && (
        <p className="hint" role="note">
          Showing {range.retention_days} days: that is how much history your plan keeps.
        </p>
      )}

      {points.length > 0 && (
        <details className="table-view">
          <summary>View as table</summary>
          <div className="table-wrap">
            <table>
              <caption className="sr-only">{title}</caption>
              <thead>
                <tr><th>Period starting</th><th className="num">Average</th><th className="num">Slowest</th><th className="num">Checks</th><th className="num">Failed</th></tr>
              </thead>
              <tbody>
                {points.map((p) => (
                  <tr key={p.t}>
                    <td className="nowrap"><time dateTime={p.t}>{formatDateTime(p.t)}</time></td>
                    <td className="num">{formatMs(p.avg_ms)}</td>
                    <td className="num">{formatMs(p.max_ms)}</td>
                    <td className="num">{p.checks}</td>
                    <td className="num">{p.failed}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </details>
      )}
    </figure>
  )
}
