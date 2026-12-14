import { useEffect, useMemo, useRef, useState } from 'react'
import type { HourBucket } from '../lib/api'

function useWidth<T extends HTMLElement>() {
  const ref = useRef<T>(null)
  const [w, setW] = useState(600)
  useEffect(() => {
    if (!ref.current) return
    const ro = new ResizeObserver(([e]) => setW(Math.max(200, e.contentRect.width)))
    ro.observe(ref.current)
    return () => ro.disconnect()
  }, [])
  return { ref, w }
}

function niceMax(v: number) {
  if (v <= 4) return 4
  const p = Math.pow(10, Math.floor(Math.log10(v)))
  const n = v / p
  const step = n <= 1 ? 1 : n <= 2 ? 2 : n <= 2.5 ? 2.5 : n <= 5 ? 5 : 10
  return step * p
}

const series = [
  { key: 'inbound', label: 'Inbound', color: 'var(--series-1)' },
  { key: 'internal', label: 'Internal', color: 'var(--series-2)' },
  { key: 'outbound', label: 'Outbound', color: 'var(--series-3)' },
] as const

/** Calls per hour, stacked by direction. Hover a bar to read the values. */
export function HourlyChart({ data, height = 180 }: { data: HourBucket[]; height?: number }) {
  const { ref, w } = useWidth<HTMLDivElement>()
  const [hover, setHover] = useState<number | null>(null)
  const padL = 32, padR = 4, padT = 8, padB = 22
  const iw = w - padL - padR, ih = height - padT - padB
  const max = useMemo(() => niceMax(Math.max(0, ...data.map((d) => d.inbound + d.internal + d.outbound))), [data])
  const bw = data.length ? iw / data.length : iw
  const y = (v: number) => padT + ih - (v / max) * ih
  const hd = hover != null ? data[hover] : null
  const total = data.reduce((a, d) => a + d.inbound + d.internal + d.outbound, 0)

  return (
    <div>
      <div className="mb-2 flex flex-wrap gap-4 text-xs text-ink-2">
        {series.map((s) => <span key={s.key} className="inline-flex items-center gap-1.5"><span className="size-2.5 rounded-sm" style={{ background: s.color }} />{s.label}</span>)}
      </div>
      <div ref={ref} className="relative select-none" role="img" aria-label={`Calls per hour, last 24 hours: ${total} calls`}>
        <svg width={w} height={height} className="block overflow-visible" onMouseLeave={() => setHover(null)}>
          {[0, max / 2, max].map((t) => (
            <g key={t}>
              <line x1={padL} x2={w - padR} y1={y(t)} y2={y(t)} stroke="var(--grid)" />
              <text x={padL - 6} y={y(t)} dy="0.32em" textAnchor="end" className="fill-[var(--ink-2)] text-[10px] tabular">{t}</text>
            </g>
          ))}
          {data.map((d, i) => {
            let acc = 0
            const x = padL + i * bw + bw * 0.15
            return (
              <g key={d.t} onMouseEnter={() => setHover(i)}>
                <rect x={padL + i * bw} y={padT} width={bw} height={ih} fill="transparent" />
                {series.map((s) => {
                  const v = d[s.key]
                  if (!v) return null
                  const y0 = y(acc), y1 = y(acc + v)
                  acc += v
                  return <rect key={s.key} x={x} width={Math.max(1, bw * 0.7)} y={y1} height={Math.max(0, y0 - y1 - 1)} fill={s.color} rx={1.5} opacity={hover == null || hover === i ? 1 : 0.55} />
                })}
                {i % 3 === 0 && <text x={padL + i * bw + bw / 2} y={height - 6} textAnchor="middle" className="fill-[var(--ink-2)] text-[10px] tabular">{new Date(d.t * 1000).toLocaleTimeString([], { hour: '2-digit' })}</text>}
              </g>
            )
          })}
        </svg>
        {hd && (
          <div className="pointer-events-none absolute top-0 rounded-lg bg-surface px-3 py-2 text-xs shadow-lg ring-1 ring-[var(--ring)]"
            style={{ left: Math.min(w - 150, Math.max(0, padL + (hover! + 0.5) * bw - 70)) }}>
            <div className="mb-1 font-medium">{new Date(hd.t * 1000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}</div>
            {series.map((s) => <div key={s.key} className="flex justify-between gap-4 tabular"><span className="text-ink-2">{s.label}</span><span>{hd[s.key]}</span></div>)}
          </div>
        )}
      </div>
    </div>
  )
}
