import { useState } from 'react'
import { ListOrdered, Pencil, Plus, Trash2 } from 'lucide-react'
import { api, type ApplyResult, type Queue, type QueueLive } from '../lib/api'
import { fmtDuration } from '../lib/format'
import { Button, Card, Empty, ErrorNote, Field, Input, Modal, NumberInput, PageHeader, Pill, Select, Toggle, cx, useConfirm, usePoll, useToast } from '../components/ui'
import { DestPicker, MemberPicker, destLabel, type Catalog } from '../components/phone'
import { useCatalog } from '../lib/catalog'
import { useUser } from '../App'

const blank: Queue = { id: 0, name: '', number: '700', strategy: 'rrmemory', members: [], agent_seconds: 15, max_wait: 300, max_callers: 0, announce_position: true, wrapup: 5, fail_dest: 'hangup:', record: false }

const strategies = [
  { value: 'rrmemory', label: 'Take turns (round robin)' },
  { value: 'leastrecent', label: 'Longest idle first' },
  { value: 'fewestcalls', label: 'Fewest calls first' },
  { value: 'ringall', label: 'Ring every free agent' },
  { value: 'linear', label: 'Always in list order' },
  { value: 'random', label: 'Random' },
]

function QueueForm({ initial, catalog, onClose, onSaved }: { initial: Queue; catalog: Catalog | null; onClose: () => void; onSaved: () => void }) {
  const [q, setQ] = useState<Queue>({ ...initial })
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const toast = useToast()
  const set = <K extends keyof Queue>(k: K, v: Queue[K]) => setQ((x) => ({ ...x, [k]: v }))
  const save = async () => {
    setBusy(true); setErr('')
    try {
      const res = q.id ? await api.put<{ apply: ApplyResult }>(`/api/queues/${q.id}`, q) : await api.post<{ apply: ApplyResult }>('/api/queues', q)
      toast.applied(`Queue ${q.name} saved`, res.apply)
      onSaved(); onClose()
    } catch (x) { setErr((x as Error).message) } finally { setBusy(false) }
  }
  return (
    <Modal open onClose={onClose} wide title={q.id ? `Edit queue ${initial.name}` : 'Add a queue'}
      footer={<><Button onClick={onClose}>Cancel</Button><Button variant="primary" busy={busy} onClick={save}>Save</Button></>}>
      <ErrorNote>{err}</ErrorNote>
      <div className="grid gap-4 sm:grid-cols-3">
        <Field label="Number"><Input className="font-mono" inputMode="numeric" value={q.number} onChange={(x) => set('number', x.target.value.trim())} /></Field>
        <Field label="Name" className="sm:col-span-2"><Input value={q.name} onChange={(x) => set('name', x.target.value)} placeholder="Support" autoFocus /></Field>
        <Field label="Agents" className="sm:col-span-3" hint="Extensions that answer this queue. Phones on do not disturb are skipped.">
          <MemberPicker exts={catalog?.exts ?? []} value={q.members} onChange={(v) => set('members', v)} />
        </Field>
        <Field label="Who gets the next call"><Select value={q.strategy} onChange={(v) => set('strategy', v)} options={strategies} /></Field>
        <Field label="Ring an agent for (s)"><NumberInput value={q.agent_seconds} onChange={(v) => set('agent_seconds', v)} min={5} max={120} /></Field>
        <Field label="Rest after a call (s)" hint="Wrap-up time."><NumberInput value={q.wrapup} onChange={(v) => set('wrapup', v)} min={0} max={600} /></Field>
        <Field label="Longest wait (s)" hint="0 = until answered."><NumberInput value={q.max_wait} onChange={(v) => set('max_wait', v)} min={0} max={7200} /></Field>
        <Field label="Most callers waiting" hint="0 = no limit."><NumberInput value={q.max_callers} onChange={(v) => set('max_callers', v)} min={0} max={1000} /></Field>
        <div className="pt-6"><Toggle checked={q.announce_position} onChange={(v) => set('announce_position', v)} label="Tell callers their place" hint="Every minute." /></div>
        <Field label="When the wait is over, or no agent is signed in" className="sm:col-span-2"><DestPicker value={q.fail_dest} onChange={(v) => set('fail_dest', v)} catalog={catalog} exclude={q.id ? `queue:${q.id}` : undefined} /></Field>
        <div className="pt-6"><Toggle checked={q.record} onChange={(v) => set('record', v)} label="Record these calls" /></div>
      </div>
    </Modal>
  )
}

const memberTone: Record<string, string> = { available: 'available', 'in-use': 'on-call', busy: 'on-call', ringing: 'ringing', 'on-hold': 'on-hold', unavailable: 'offline', invalid: 'offline', unknown: 'offline' }
const memberWord: Record<string, string> = { available: 'Free', 'in-use': 'On a call', busy: 'On a call', ringing: 'Ringing', 'on-hold': 'On hold', unavailable: 'Offline', invalid: 'Offline', unknown: 'Unknown' }

function LiveQueue({ q, isAdmin, onChange }: { q: QueueLive; isAdmin: boolean; onChange: () => void }) {
  const toast = useToast()
  const free = q.members.filter((m) => m.status === 'available' && !m.paused).length
  const pause = async (num: string, paused: boolean) => {
    try { await api.post(`/api/queues/${q.id}/pause`, { member: num, paused }); onChange() } catch (x) { toast.err((x as Error).message) }
  }
  return (
    <div className="grid gap-4 md:grid-cols-[14rem_1fr]">
      <div>
        <div className="font-display text-2xl font-semibold tabular">{q.waiting} waiting</div>
        <div className="mt-1 text-xs text-ink-2">{q.waiting ? `Longest ${fmtDuration(q.longest)}. ` : ''}{free} of {q.members.length} agents free.</div>
        <div className="mt-1 text-xs text-ink-2 tabular">{q.completed} answered, {q.abandoned} hung up while waiting{q.holdtime ? `, ${fmtDuration(q.holdtime)} average wait` : ''}.</div>
      </div>
      <div className="flex flex-wrap gap-2">
        {q.members.map((m) => (
          <div key={m.number} className="flex items-center gap-2 rounded-lg bg-surface-2/60 px-3 py-2 text-xs">
            <span className="font-mono font-medium">{m.number}</span>
            <span className="text-ink-2">{m.name}</span>
            <span className="font-medium" style={{ color: `var(--presence-${m.paused ? 'dnd' : memberTone[m.status] ?? 'offline'})` }}>{m.paused ? 'Paused' : memberWord[m.status] ?? m.status}</span>
            <span className="text-ink-2 tabular">{m.calls_taken} calls</span>
            {isAdmin && <button className="rounded px-1.5 py-0.5 text-accent hover:bg-surface" onClick={() => pause(m.number, !m.paused)}>{m.paused ? 'Resume' : 'Pause'}</button>}
          </div>
        ))}
        {q.callers.length > 0 && (
          <div className="w-full text-xs text-ink-2">Waiting: {q.callers.map((c) => <span key={c.position} className="mr-3"><span className="tabular">{c.position}.</span> <span className="font-mono">{c.from}</span> {fmtDuration(c.wait)}</span>)}</div>
        )}
      </div>
    </div>
  )
}

export function Queues() {
  const isAdmin = useUser().role === 'admin'
  const { data: cat, reload } = useCatalog()
  const { data: live, reload: reloadLive, error: liveErr } = usePoll(() => api.get<QueueLive[]>('/api/queues/status'), 3000)
  const [edit, setEdit] = useState<Queue | null>(null)
  const { confirm, dialog } = useConfirm()
  const toast = useToast()
  const remove = async (q: Queue) => {
    if (!(await confirm(`Delete queue ${q.number} ${q.name}? Callers waiting in it now are disconnected.`))) return
    try { const r = await api.del<{ apply: ApplyResult }>(`/api/queues/${q.id}`); toast.applied(`${q.name} deleted`, r.apply); reload() } catch (x) { toast.err((x as Error).message) }
  }
  const rows = cat?.queues ?? []
  return (
    <>
      <PageHeader title="Queues" subtitle="Callers wait their turn, with music, until an agent is free."
        actions={isAdmin && <Button variant="primary" icon={<Plus className="size-4" />} onClick={() => setEdit({ ...blank, number: String(700 + rows.length) })}>Add queue</Button>} />
      {cat && !rows.length ? (
        <Card><Empty icon={<ListOrdered className="size-5" />} title="No queues yet">A queue suits a help desk: callers hear music and their place in line until one of the agents is free.</Empty></Card>
      ) : (
        <div className="space-y-4">
          {rows.map((q) => {
            const l = live?.find((x) => x.id === q.id)
            return (
              <Card key={q.id} title={<span><span className="font-mono">{q.number}</span> · {q.name}</span>}
                action={<div className="flex items-center gap-2">
                  <Pill>{strategies.find((s) => s.value === q.strategy)?.label}</Pill>
                  {q.record && <Pill className="text-[var(--warn)]">Recorded</Pill>}
                  {isAdmin && <>
                    <Button variant="ghost" className="h-8 px-2" onClick={() => setEdit(q)} aria-label={`Edit ${q.name}`}><Pencil className="size-4" /></Button>
                    <Button variant="ghost" className="h-8 px-2" onClick={() => remove(q)} aria-label={`Delete ${q.name}`}><Trash2 className="size-4" /></Button>
                  </>}
                </div>}>
                {l ? <LiveQueue q={l} isAdmin={isAdmin} onChange={reloadLive} /> : <p className={cx('text-sm', liveErr ? 'text-critical' : 'text-ink-2')}>{liveErr ? 'Live status unavailable: the call engine is not answering.' : 'Loading live status…'}</p>}
                <p className="mt-3 text-xs text-ink-2">Ring {q.agent_seconds} s per agent, {q.wrapup} s rest after a call. {q.max_wait ? `After ${fmtDuration(q.max_wait)} of waiting` : 'If nobody is signed in'}, callers go to {destLabel(q.fail_dest, cat).toLowerCase() === 'hang up' ? 'hang up' : destLabel(q.fail_dest, cat)}.</p>
              </Card>
            )
          })}
        </div>
      )}
      {edit && <QueueForm initial={edit} catalog={cat} onClose={() => setEdit(null)} onSaved={reload} />}
      {dialog}
    </>
  )
}
