import { useState } from 'react'
import { Download, PhoneIncoming, PhoneOutgoing, Phone, Search } from 'lucide-react'
import { api, type Call, type LiveCall } from '../lib/api'
import { fmtDateTime, fmtDuration, fmtPhone } from '../lib/format'
import { Button, Card, Empty, Input, PageHeader, Select, cx, usePoll } from '../components/ui'
import { PlayButton } from '../components/phone'
import { LiveCalls } from './Dashboard'
import { useUser } from '../App'

const statusWord: Record<Call['status'], string> = { answered: 'Answered', voicemail: 'Voicemail', missed: 'Missed', busy: 'Busy', failed: 'Failed' }
const statusTone: Record<Call['status'], string> = { answered: 'text-good-ink', voicemail: 'text-ink-2', missed: 'text-critical', busy: 'text-[var(--warn)]', failed: 'text-critical' }

function Direction({ d }: { d: Call['direction'] }) {
  const Icon = d === 'inbound' ? PhoneIncoming : d === 'outbound' ? PhoneOutgoing : Phone
  return <span className="inline-flex items-center gap-1.5 text-xs text-ink-2"><Icon className="size-3.5" />{d === 'inbound' ? 'In' : d === 'outbound' ? 'Out' : 'Internal'}</span>
}

export function Calls() {
  const isAdmin = useUser().role === 'admin'
  const [q, setQ] = useState('')
  const [query, setQuery] = useState('')
  const [status, setStatus] = useState('')
  const [direction, setDirection] = useState('')
  const [recorded, setRecorded] = useState(false)
  const [page, setPage] = useState(0)
  const limit = 50
  const { data: active } = usePoll(() => api.get<LiveCall[]>('/api/calls/active'), 3000)
  const params = `q=${encodeURIComponent(query)}&status=${status}&direction=${direction}${recorded ? '&recorded=1' : ''}`
  const { data: hist } = usePoll(() => api.get<{ total: number; rows: Call[] }>(`/api/calls?${params}&limit=${limit}&offset=${page * limit}`), 10000, [params, page])
  const reset = () => setPage(0)

  return (
    <>
      <PageHeader title="Calls" subtitle="Calls in progress and the call history, one row per call however many phones rang." />
      <Card title={`In progress (${active?.length ?? 0})`}><LiveCalls calls={active ?? []} /></Card>

      <div className="mt-6 mb-3 flex flex-wrap items-center gap-2">
        <form onSubmit={(e) => { e.preventDefault(); reset(); setQuery(q) }} className="relative w-72">
          <Search className="absolute top-2.5 left-2.5 size-4 text-ink-2" />
          <Input className="pl-8" placeholder="Search number or name" value={q} onChange={(e) => setQ(e.target.value)} />
        </form>
        <div className="w-36"><Select value={status} onChange={(v) => { reset(); setStatus(v) }} options={[{ value: '', label: 'All calls' }, { value: 'answered', label: 'Answered' }, { value: 'missed', label: 'Not answered' }]} /></div>
        <div className="w-36"><Select value={direction} onChange={(v) => { reset(); setDirection(v) }} options={[{ value: '', label: 'Any direction' }, { value: 'inbound', label: 'Inbound' }, { value: 'outbound', label: 'Outbound' }, { value: 'internal', label: 'Internal' }]} /></div>
        <label className="flex items-center gap-2 text-sm text-ink-2"><input type="checkbox" checked={recorded} onChange={(e) => { reset(); setRecorded(e.target.checked) }} />Recorded only</label>
        <div className="flex-1" />
        <a href={`/api/calls?${params}&format=csv`}><Button icon={<Download className="size-4" />}>Export CSV</Button></a>
      </div>
      <Card>
        {hist && !hist.rows.length ? (
          <Empty icon={<PhoneIncoming className="size-5" />} title="No calls found">Calls appear here as soon as they end.</Empty>
        ) : (
          <div className="-mx-5 -my-5 overflow-x-auto">
            <table className="w-full text-sm">
              <thead className="border-b border-line"><tr className="text-left text-xs text-ink-2">
                <th className="px-5 py-2.5 font-medium">Time</th><th className="px-3 py-2.5 font-medium">Direction</th><th className="px-3 py-2.5 font-medium">From</th>
                <th className="px-3 py-2.5 font-medium">To</th><th className="px-3 py-2.5 font-medium">Result</th><th className="px-3 py-2.5 text-right font-medium">Talk</th>
                <th className="px-5 py-2.5 font-medium">Recording</th>
              </tr></thead>
              <tbody className="divide-y divide-line">
                {(hist?.rows ?? []).map((c) => (
                  <tr key={c.id} className="hover:bg-surface-2/50">
                    <td className="px-5 py-2.5 whitespace-nowrap text-ink-2">{fmtDateTime(c.start)}</td>
                    <td className="px-3 py-2.5"><Direction d={c.direction} /></td>
                    <td className="px-3 py-2.5 font-mono text-xs">{fmtPhone(c.from)}{c.from_name && <div className="font-sans text-ink-2">{c.from_name}</div>}</td>
                    <td className="px-3 py-2.5 font-mono text-xs">{fmtPhone(c.to)}</td>
                    <td className={cx('px-3 py-2.5 text-xs font-medium', statusTone[c.status])}>
                      {statusWord[c.status]}{c.status === 'answered' && c.answered_by && <span className="font-normal text-ink-2"> by <span className="font-mono">{c.answered_by}</span></span>}
                    </td>
                    <td className="tabular px-3 py-2.5 text-right">{c.talk ? fmtDuration(c.talk) : '–'}</td>
                    <td className="px-5 py-2.5">
                      {c.recording ? (isAdmin ? <PlayButton src={`/api/recordings/audio?path=${encodeURIComponent(c.recording)}`} label={`recording of call from ${c.from}`} /> : <span className="text-xs text-ink-2">Recorded</span>) : null}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
      {hist && hist.total > limit && (
        <div className="mt-3 flex items-center justify-end gap-2 text-sm text-ink-2">
          {page * limit + 1}–{Math.min(hist.total, (page + 1) * limit)} of {hist.total}
          <Button disabled={page === 0} onClick={() => setPage(page - 1)}>Previous</Button>
          <Button disabled={(page + 1) * limit >= hist.total} onClick={() => setPage(page + 1)}>Next</Button>
        </div>
      )}
    </>
  )
}
