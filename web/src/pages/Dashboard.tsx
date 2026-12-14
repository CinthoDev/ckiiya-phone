import { Link } from 'react-router-dom'
import { PhoneIncoming, PhoneOutgoing, Phone } from 'lucide-react'
import { api, type Dashboard as D, type LiveCall, type PresenceState } from '../lib/api'
import { fmtDuration, fmtNum, fmtPhone } from '../lib/format'
import { Card, PageHeader, StatusBadge, cx, usePoll } from '../components/ui'
import { PresenceBadge } from '../components/phone'
import { HourlyChart } from '../components/Chart'

function Stat({ label, value, sub, tone }: { label: string; value: string; sub?: string; tone?: 'bad' }) {
  return (
    <div className="rounded-xl bg-surface p-4 ring-1 ring-[var(--ring)]">
      <div className="text-xs font-medium text-ink-2">{label}</div>
      <div className={cx('tabular mt-1 font-display text-2xl font-semibold tracking-tight', tone === 'bad' && 'text-critical')}>{value}</div>
      {sub && <div className="mt-0.5 text-xs text-ink-2">{sub}</div>}
    </div>
  )
}

const states: PresenceState[] = ['available', 'ringing', 'on-call', 'on-hold', 'dnd', 'offline']

export function CallRow({ c }: { c: LiveCall }) {
  const Icon = c.inbound ? PhoneIncoming : c.outbound ? PhoneOutgoing : Phone
  const word = c.state === 'talking' ? 'Talking' : c.state === 'waiting' ? 'Waiting' : 'Ringing'
  const tone = c.state === 'talking' ? 'on-call' : c.state === 'waiting' ? 'on-hold' : 'ringing'
  return (
    <tr>
      <td className="px-5 py-2.5"><Icon className="size-4 text-ink-2" aria-label={c.inbound ? 'Inbound' : c.outbound ? 'Outbound' : 'Internal'} /></td>
      <td className="px-3 py-2.5 font-mono text-xs">{fmtPhone(c.from)}{c.from_name && <div className="font-sans text-ink-2">{c.from_name}</div>}</td>
      <td className="px-3 py-2.5 font-mono text-xs">{fmtPhone(c.to)}</td>
      <td className="px-3 py-2.5 text-xs text-ink-2">{c.where}</td>
      <td className="px-3 py-2.5 text-xs font-medium" style={{ color: `var(--presence-${tone})` }}>{word}</td>
      <td className="tabular px-5 py-2.5 text-right">{fmtDuration(c.seconds)}</td>
    </tr>
  )
}

export function LiveCalls({ calls }: { calls: LiveCall[] }) {
  if (!calls.length) return <p className="text-sm text-ink-2">No calls right now.</p>
  return (
    <div className="-mx-5 -my-2 overflow-x-auto">
      <table className="w-full text-sm">
        <thead><tr className="text-left text-xs text-ink-2">
          <th className="w-10 px-5 py-2" /><th className="px-3 py-2 font-medium">From</th><th className="px-3 py-2 font-medium">To</th>
          <th className="px-3 py-2 font-medium">Where</th><th className="px-3 py-2 font-medium">State</th><th className="px-5 py-2 text-right font-medium">Time</th>
        </tr></thead>
        <tbody className="divide-y divide-line">{calls.map((c) => <CallRow key={c.id} c={c} />)}</tbody>
      </table>
    </div>
  )
}

export function Dashboard() {
  const { data: d, error } = usePoll(() => api.get<D>('/api/dashboard'), 3000)
  const t = d?.today
  const missed = t?.missed ?? 0
  return (
    <>
      <PageHeader title="Dashboard" subtitle={error ? 'Cannot reach Ckiiya Phone.' : d ? (d.asterisk_up ? 'Live · refreshed every 3 seconds' : 'The call engine is not answering. Calls may be down.') : 'Loading…'} />
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <Stat label="Calls now" value={fmtNum(d?.calls.length ?? 0)} sub={`${fmtNum(d?.queues.reduce((n, q) => n + q.waiting, 0) ?? 0)} waiting in queues`} />
        <Stat label="Calls today" value={fmtNum(t?.total ?? 0)} sub={t ? `${fmtNum(t.inbound)} in · ${fmtNum(t.outbound)} out · ${fmtNum(t.internal)} internal` : undefined} />
        <Stat label="Missed today" value={fmtNum(missed)} tone={missed > 0 && t && missed / Math.max(1, t.inbound + t.internal) > 0.2 ? 'bad' : undefined} sub={t?.total ? `${fmtNum(t.answered)} answered` : undefined} />
        <Stat label="Average talk time" value={t?.answered ? fmtDuration(t.avg_talk) : '–'} sub={t ? `${fmtNum(t.minutes)} minutes today` : undefined} />
      </div>

      <div className="mt-3 grid gap-3 lg:grid-cols-3">
        <Card title="Calls by hour, today" className="lg:col-span-2"><HourlyChart data={d?.hourly ?? []} /></Card>
        <Card title={`Extensions (${d?.extensions ?? 0})`} action={<Link to="/extensions" className="text-xs text-accent hover:underline">All</Link>}>
          <ul className="space-y-2">
            {states.map((s) => (
              <li key={s} className="flex items-center justify-between text-sm">
                <PresenceBadge state={s} />
                <span className="tabular font-medium">{fmtNum(d?.presence[s] ?? 0)}</span>
              </li>
            ))}
          </ul>
        </Card>
      </div>

      <Card className="mt-3" title={`Calls in progress (${d?.calls.length ?? 0})`} action={<Link to="/calls" className="text-xs text-accent hover:underline">History</Link>}>
        <LiveCalls calls={d?.calls ?? []} />
      </Card>

      <div className="mt-3 grid gap-3 lg:grid-cols-2">
        <Card title="Queues" action={<Link to="/queues" className="text-xs text-accent hover:underline">Open</Link>}>
          {!d?.queues.length ? <p className="text-sm text-ink-2">No queues.</p> : (
            <ul className="divide-y divide-line">
              {d.queues.map((q) => {
                const free = q.members.filter((m) => m.status === 'available' && !m.paused).length
                return (
                  <li key={q.id} className="flex items-center gap-3 py-2 text-sm first:pt-0 last:pb-0">
                    <span className="font-mono">{q.number}</span><span className="flex-1 truncate">{q.name}</span>
                    <span className={cx('tabular text-xs', q.waiting ? 'font-medium text-[var(--presence-ringing)]' : 'text-ink-2')}>{q.waiting} waiting{q.waiting ? `, longest ${fmtDuration(q.longest)}` : ''}</span>
                    <span className="tabular text-xs text-ink-2">{free}/{q.members.length} free</span>
                  </li>
                )
              })}
            </ul>
          )}
        </Card>
        <Card title="Trunks" action={<Link to="/trunks" className="text-xs text-accent hover:underline">Open</Link>}>
          {!d?.trunks.length ? <p className="text-sm text-ink-2">No trunks. Add one to call outside numbers.</p> : (
            <ul className="divide-y divide-line">
              {d.trunks.map((t) => (
                <li key={t.id} className="flex items-center gap-3 py-2 text-sm first:pt-0 last:pb-0">
                  <span className="flex-1 truncate">{t.name}</span>
                  <span className="text-xs text-ink-2">{t.kind === 'sbc' ? 'Ckiiya SBC' : 'Carrier'}</span>
                  {t.rtt_ms > 0 && <span className="tabular text-xs text-ink-2">{fmtNum(t.rtt_ms, 0)} ms</span>}
                  <StatusBadge state={t.state} />
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>
    </>
  )
}
