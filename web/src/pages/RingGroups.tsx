import { useState } from 'react'
import { Pencil, Plus, Trash2, Users } from 'lucide-react'
import { api, type ApplyResult, type RingGroup } from '../lib/api'
import { Button, Card, Empty, ErrorNote, Field, Input, Modal, NumberInput, PageHeader, Pill, Select, Toggle, useConfirm, useToast } from '../components/ui'
import { DestPicker, MemberPicker, destLabel, type Catalog } from '../components/phone'
import { useCatalog } from '../lib/catalog'
import { useUser } from '../App'

const blank: RingGroup = { id: 0, name: '', number: '600', strategy: 'ringall', members: [], ring_seconds: 20, fail_dest: 'hangup:', record: false, cid_prefix: '' }

function GroupForm({ initial, catalog, onClose, onSaved }: { initial: RingGroup; catalog: Catalog | null; onClose: () => void; onSaved: () => void }) {
  const [g, setG] = useState<RingGroup>({ ...initial })
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const toast = useToast()
  const set = <K extends keyof RingGroup>(k: K, v: RingGroup[K]) => setG((x) => ({ ...x, [k]: v }))
  const save = async () => {
    setBusy(true); setErr('')
    try {
      const res = g.id ? await api.put<{ apply: ApplyResult }>(`/api/ringgroups/${g.id}`, g) : await api.post<{ apply: ApplyResult }>('/api/ringgroups', g)
      toast.applied(`Ring group ${g.name} saved`, res.apply)
      onSaved(); onClose()
    } catch (x) { setErr((x as Error).message) } finally { setBusy(false) }
  }
  return (
    <Modal open onClose={onClose} wide title={g.id ? `Edit ring group ${initial.name}` : 'Add a ring group'}
      footer={<><Button onClick={onClose}>Cancel</Button><Button variant="primary" busy={busy} onClick={save}>Save</Button></>}>
      <ErrorNote>{err}</ErrorNote>
      <div className="grid gap-4 sm:grid-cols-3">
        <Field label="Number"><Input className="font-mono" inputMode="numeric" value={g.number} onChange={(x) => set('number', x.target.value.trim())} /></Field>
        <Field label="Name" className="sm:col-span-2"><Input value={g.name} onChange={(x) => set('name', x.target.value)} placeholder="Sales" autoFocus /></Field>
        <Field label="Ring" hint={g.strategy === 'ringall' ? 'Every phone rings together; the first to answer gets the call.' : 'One phone at a time, in the order below.'}>
          <Select value={g.strategy} onChange={(v) => set('strategy', v as RingGroup['strategy'])} options={[{ value: 'ringall', label: 'All together' }, { value: 'hunt', label: 'One after another' }]} />
        </Field>
        <Field label={g.strategy === 'ringall' ? 'Ring for (seconds)' : 'Ring each for (seconds)'}><NumberInput value={g.ring_seconds} onChange={(v) => set('ring_seconds', v)} min={5} max={120} /></Field>
        <Field label="Caller name prefix" hint="So people know it's a group call, e.g. Sales:"><Input value={g.cid_prefix} onChange={(x) => set('cid_prefix', x.target.value)} placeholder="Sales: " /></Field>
        <Field label="Extensions" className="sm:col-span-3" hint={g.strategy === 'hunt' ? 'Ring order follows the order you pick them in.' : undefined}>
          <MemberPicker exts={catalog?.exts ?? []} value={g.members} onChange={(v) => set('members', v)} />
        </Field>
        <Field label="If nobody answers" className="sm:col-span-2"><DestPicker value={g.fail_dest} onChange={(v) => set('fail_dest', v)} catalog={catalog} exclude={g.id ? `group:${g.id}` : undefined} /></Field>
        <div className="pt-6"><Toggle checked={g.record} onChange={(v) => set('record', v)} label="Record these calls" /></div>
      </div>
    </Modal>
  )
}

export function RingGroups() {
  const isAdmin = useUser().role === 'admin'
  const { data: cat, reload } = useCatalog()
  const [edit, setEdit] = useState<RingGroup | null>(null)
  const { confirm, dialog } = useConfirm()
  const toast = useToast()
  const remove = async (g: RingGroup) => {
    if (!(await confirm(`Delete ring group ${g.number} ${g.name}?`))) return
    try { const r = await api.del<{ apply: ApplyResult }>(`/api/ringgroups/${g.id}`); toast.applied(`${g.name} deleted`, r.apply); reload() } catch (x) { toast.err((x as Error).message) }
  }
  const rows = cat?.groups ?? []
  const name = (n: string) => cat?.exts.find((e) => e.number === n)?.name ?? '?'
  return (
    <>
      <PageHeader title="Ring groups" subtitle="One number that rings several extensions."
        actions={isAdmin && <Button variant="primary" icon={<Plus className="size-4" />} onClick={() => setEdit({ ...blank, number: String(600 + rows.length) })}>Add ring group</Button>} />
      <Card>
        {cat && !rows.length ? (
          <Empty icon={<Users className="size-5" />} title="No ring groups yet">For example, Sales on 600 rings 2104, 2105 and 2106 together for 20 seconds, then goes to voicemail.</Empty>
        ) : (
          <div className="divide-y divide-line">
            {rows.map((g) => (
              <div key={g.id} className="flex flex-wrap items-center gap-4 py-3 first:pt-0 last:pb-0">
                <div className="w-16 font-mono font-medium">{g.number}</div>
                <div className="min-w-48 flex-1">
                  <div className="font-medium">{g.name}</div>
                  <div className="text-xs text-ink-2">
                    {g.strategy === 'ringall' ? 'Rings ' : 'Rings in turn '}{g.members.map((m) => `${m} ${name(m)}`).join(', ')} for {g.ring_seconds} s{g.strategy === 'hunt' ? ' each' : ''}, then {destLabel(g.fail_dest, cat).toLowerCase().startsWith('hang') ? 'hangs up' : destLabel(g.fail_dest, cat)}.
                  </div>
                </div>
                {g.record && <Pill className="text-[var(--warn)]">Recorded</Pill>}
                {isAdmin && <div className="whitespace-nowrap">
                  <Button variant="ghost" className="h-8 px-2" onClick={() => setEdit(g)} aria-label={`Edit ${g.name}`}><Pencil className="size-4" /></Button>
                  <Button variant="ghost" className="h-8 px-2" onClick={() => remove(g)} aria-label={`Delete ${g.name}`}><Trash2 className="size-4" /></Button>
                </div>}
              </div>
            ))}
          </div>
        )}
      </Card>
      {edit && <GroupForm initial={edit} catalog={cat} onClose={() => setEdit(null)} onSaved={reload} />}
      {dialog}
    </>
  )
}
