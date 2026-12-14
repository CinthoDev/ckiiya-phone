import { useEffect, useMemo, useRef, useState } from 'react'
import { Pause, Play } from 'lucide-react'
import type { Extension, IVR, PresenceState, Queue, RingGroup } from '../lib/api'
import { cx, Select } from './ui'

// ---- presence: glyph + word + colour, never colour alone (brand guide) ----

const presenceWord: Record<PresenceState, string> = {
  available: 'Available', ringing: 'Ringing', 'on-call': 'On a call', 'on-hold': 'On hold', dnd: 'Do not disturb', offline: 'Offline',
}

function Glyph({ state }: { state: PresenceState }) {
  const c = 'size-3.5 shrink-0'
  switch (state) {
    case 'available':
      return <svg viewBox="0 0 16 16" className={c} aria-hidden><circle cx="8" cy="8" r="7" fill="currentColor" /><path d="M4.8 8.2l2.1 2.1 4.3-4.6" fill="none" stroke="#fff" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" /></svg>
    case 'ringing':
      return <svg viewBox="0 0 16 16" className={cx(c, 'ring-pulse')} aria-hidden><circle cx="5" cy="8" r="3.2" fill="currentColor" /><path d="M9.5 4.5a5 5 0 0 1 0 7M12.5 2.5a8 8 0 0 1 0 11" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" /></svg>
    case 'on-call':
      return <svg viewBox="0 0 16 16" className={c} aria-hidden><rect x="1" y="1" width="14" height="14" rx="7" fill="currentColor" /><path d="M5 8h6" stroke="#fff" strokeWidth="2" strokeLinecap="round" /><circle cx="5" cy="8" r="1.6" fill="#fff" /><circle cx="11" cy="8" r="1.6" fill="#fff" /></svg>
    case 'on-hold':
      return <svg viewBox="0 0 16 16" className={c} aria-hidden><circle cx="8" cy="8" r="7" fill="currentColor" /><path d="M6.2 5v6M9.8 5v6" stroke="#fff" strokeWidth="1.9" strokeLinecap="round" /></svg>
    case 'dnd':
      return <svg viewBox="0 0 16 16" className={c} aria-hidden><circle cx="8" cy="8" r="7" fill="currentColor" /><path d="M4.6 8h6.8" stroke="#fff" strokeWidth="2" strokeLinecap="round" /></svg>
    default:
      return <svg viewBox="0 0 16 16" className={c} aria-hidden><circle cx="8" cy="8" r="6" fill="none" stroke="currentColor" strokeWidth="2" /></svg>
  }
}

export function PresenceBadge({ state, compact }: { state: PresenceState; compact?: boolean }) {
  return (
    <span className="inline-flex items-center gap-1.5 text-xs font-medium" style={{ color: `var(--presence-${state})` }} title={presenceWord[state]}>
      <Glyph state={state} />
      {!compact && presenceWord[state]}
    </span>
  )
}

// ---- destinations ----

export type Catalog = { exts: Extension[]; groups: RingGroup[]; queues: Queue[]; ivrs: IVR[] }

export function destLabel(d: string, c: Catalog | null): string {
  if (!d) return '–'
  const [t, v] = [d.slice(0, d.indexOf(':')), d.slice(d.indexOf(':') + 1)]
  if (!c) return d
  switch (t) {
    case 'ext': { const e = c.exts.find((x) => x.number === v); return e ? `${v} ${e.name}` : `Extension ${v} (missing)` }
    case 'vm': { const e = c.exts.find((x) => x.number === v); return `Voicemail ${v}${e ? ' ' + e.name : ''}` }
    case 'group': { const g = c.groups.find((x) => String(x.id) === v); return g ? `Ring group ${g.number} ${g.name}` : 'Ring group (missing)' }
    case 'queue': { const q = c.queues.find((x) => String(x.id) === v); return q ? `Queue ${q.number} ${q.name}` : 'Queue (missing)' }
    case 'ivr': { const i = c.ivrs.find((x) => String(x.id) === v); return i ? `IVR ${i.name}` : 'IVR (missing)' }
    case 'hangup': return 'Hang up'
  }
  return d
}

export function DestPicker({ value, onChange, catalog, allowEmpty, emptyLabel = 'Hang up', exclude }: {
  value: string; onChange: (v: string) => void; catalog: Catalog | null; allowEmpty?: boolean; emptyLabel?: string; exclude?: string
}) {
  const options = useMemo(() => {
    const o: { value: string; label: string }[] = []
    if (allowEmpty) o.push({ value: '', label: emptyLabel })
    o.push({ value: 'hangup:', label: 'Hang up' })
    for (const e of catalog?.exts ?? []) o.push({ value: `ext:${e.number}`, label: `Extension ${e.number} · ${e.name}` })
    for (const g of catalog?.groups ?? []) o.push({ value: `group:${g.id}`, label: `Ring group ${g.number} · ${g.name}` })
    for (const q of catalog?.queues ?? []) o.push({ value: `queue:${q.id}`, label: `Queue ${q.number} · ${q.name}` })
    for (const i of catalog?.ivrs ?? []) o.push({ value: `ivr:${i.id}`, label: `IVR · ${i.name}` })
    for (const e of catalog?.exts ?? []) if (e.vm_enabled) o.push({ value: `vm:${e.number}`, label: `Voicemail ${e.number} · ${e.name}` })
    return o.filter((x) => x.value !== exclude)
  }, [catalog, allowEmpty, emptyLabel, exclude])
  return <Select value={value} onChange={onChange} options={options} />
}

/** Toggle chips for picking extensions (ring group and queue members). */
export function MemberPicker({ exts, value, onChange }: { exts: Extension[]; value: string[]; onChange: (v: string[]) => void }) {
  if (!exts.length) return <p className="text-sm text-ink-2">Add extensions first.</p>
  return (
    <div className="flex flex-wrap gap-1.5">
      {exts.map((e) => {
        const on = value.includes(e.number)
        return (
          <button type="button" key={e.id} aria-pressed={on}
            onClick={() => onChange(on ? value.filter((x) => x !== e.number) : [...value, e.number])}
            className={cx('rounded-lg px-2.5 py-1 text-xs ring-1 transition', on ? 'bg-[var(--series-1)] font-medium text-white ring-transparent' : 'bg-surface text-ink-2 ring-[var(--ring)] hover:text-ink')}>
            <span className="font-mono">{e.number}</span> {e.name}
          </button>
        )
      })}
    </div>
  )
}

/** A small play/pause button for one audio file. Only one plays at a time. */
let current: HTMLAudioElement | null = null
export function PlayButton({ src, label }: { src: string; label: string }) {
  const ref = useRef<HTMLAudioElement | null>(null)
  const [playing, setPlaying] = useState(false)
  useEffect(() => () => { ref.current?.pause() }, [])
  const toggle = () => {
    if (!ref.current) {
      ref.current = new Audio(src)
      ref.current.onended = ref.current.onpause = () => setPlaying(false)
      ref.current.onplay = () => setPlaying(true)
    }
    if (playing) ref.current.pause()
    else { if (current && current !== ref.current) current.pause(); current = ref.current; ref.current.play().catch(() => setPlaying(false)) }
  }
  return (
    <button type="button" onClick={toggle} aria-label={`${playing ? 'Pause' : 'Play'} ${label}`}
      className="inline-flex size-7 items-center justify-center rounded-full bg-surface-2 text-ink hover:brightness-95">
      {playing ? <Pause className="size-3.5" /> : <Play className="size-3.5 translate-x-px" />}
    </button>
  )
}
