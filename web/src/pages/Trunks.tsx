import { useState } from 'react'
import { ArrowDownToLine, ArrowUpFromLine, Network, Pencil, Plus, Trash2 } from 'lucide-react'
import { api, type ApplyResult, type Dashboard, type InboundRoute, type OutboundRoute, type Trunk } from '../lib/api'
import { fmtNum } from '../lib/format'
import { Button, Card, Empty, ErrorNote, Field, Input, Modal, NumberInput, PageHeader, Pill, Select, StatusBadge, Toggle, useConfirm, usePoll, useToast } from '../components/ui'
import { DestPicker, destLabel, type Catalog } from '../components/phone'
import { useCatalog } from '../lib/catalog'
import { useUser } from '../App'

const blankTrunk: Trunk = { id: 0, name: 'Ckiiya SBC', number: '', kind: 'sbc', host: '', port: 5080, transport: 'udp', match_ips: [], auth_user: '', auth_pass: '', register: false, from_user: '', from_domain: '', outbound_cid: '', max_channels: 0, enabled: true }
const blankIn: InboundRoute = { id: 0, name: '', number: '', did: '', trunk: 0, dest: '' }
const blankOut: OutboundRoute = { id: 0, name: '', number: '', priority: 10, patterns: [], strip: 0, prepend: '', trunks: [], enabled: true }

type Saved = { apply: ApplyResult }

function useSave<T extends { id: number; name: string }>(path: string, what: string, onSaved: () => void, onClose: () => void) {
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const toast = useToast()
  const save = async (v: T) => {
    setBusy(true); setErr('')
    try {
      const r = v.id ? await api.put<Saved>(`/api/${path}/${v.id}`, v) : await api.post<Saved>(`/api/${path}`, v)
      toast.applied(`${what} ${v.name} saved`, r.apply)
      onSaved(); onClose()
    } catch (x) { setErr((x as Error).message) } finally { setBusy(false) }
  }
  return { err, busy, save }
}

function TrunkForm({ initial, onClose, onSaved }: { initial: Trunk; onClose: () => void; onSaved: () => void }) {
  const [t, setT] = useState<Trunk>({ ...initial, auth_pass: '' })
  const { err, busy, save } = useSave<Trunk>('trunks', 'Trunk', onSaved, onClose)
  const set = <K extends keyof Trunk>(k: K, v: Trunk[K]) => setT((x) => ({ ...x, [k]: v }))
  const sbc = t.kind === 'sbc'
  return (
    <Modal open onClose={onClose} wide title={t.id ? `Edit trunk ${initial.name}` : 'Add a trunk'}
      footer={<><Button onClick={onClose}>Cancel</Button><Button variant="primary" busy={busy} onClick={() => save(t)}>Save</Button></>}>
      <ErrorNote>{err}</ErrorNote>
      <div className="grid gap-4 sm:grid-cols-3">
        <Field label="Type">
          <Select value={t.kind} onChange={(v) => setT((x) => ({ ...x, kind: v as Trunk['kind'], port: v === 'sbc' ? 5080 : 5060, name: x.id ? x.name : v === 'sbc' ? 'Ckiiya SBC' : '' }))}
            options={[{ value: 'sbc', label: 'Ckiiya SBC (recommended)' }, { value: 'carrier', label: 'Carrier, direct' }]} />
        </Field>
        <Field label="Name" className="sm:col-span-2"><Input value={t.name} onChange={(e) => set('name', e.target.value)} placeholder={sbc ? 'Ckiiya SBC' : 'MTN SIP'} /></Field>
        <Field label={sbc ? 'SBC address' : 'Carrier host'} className="sm:col-span-2" hint={sbc ? 'The SBC’s private address, the one your PBX side can reach.' : 'IP address or hostname from the carrier.'}>
          <Input className="font-mono" value={t.host} onChange={(e) => set('host', e.target.value.trim())} placeholder={sbc ? '10.0.0.2' : 'sip.carrier.example'} />
        </Field>
        <Field label="Port" hint={sbc ? 'The SBC’s private SIP port.' : undefined}><NumberInput value={t.port} onChange={(v) => set('port', v)} min={1} max={65535} /></Field>
        <Field label="Transport"><Select value={t.transport} onChange={(v) => set('transport', v as Trunk['transport'])} options={[{ value: 'udp', label: 'UDP' }, { value: 'tcp', label: 'TCP' }]} /></Field>
        <Field label="Also accept calls from" className="sm:col-span-2" hint="Extra IPs or ranges, comma separated. Calls from the host are always accepted.">
          <Input className="font-mono" value={t.match_ips.join(', ')} onChange={(e) => set('match_ips', e.target.value.split(','))} placeholder="196.43.0.0/24" />
        </Field>
        {!sbc && <>
          <Field label="Username" hint="Leave empty if the carrier trusts your IP."><Input value={t.auth_user} onChange={(e) => set('auth_user', e.target.value.trim())} autoComplete="off" /></Field>
          <Field label="Password" hint={initial.has_password ? 'Leave empty to keep the saved one.' : undefined}><Input type="password" value={t.auth_pass} onChange={(e) => set('auth_pass', e.target.value)} autoComplete="new-password" /></Field>
          <div className="pt-6"><Toggle checked={t.register} onChange={(v) => set('register', v)} label="Register" hint="Only if the carrier asks for it." /></div>
          <Field label="From user" hint="Often your main number."><Input className="font-mono" value={t.from_user} onChange={(e) => set('from_user', e.target.value.trim())} /></Field>
          <Field label="From domain"><Input className="font-mono" value={t.from_domain} onChange={(e) => set('from_domain', e.target.value.trim())} /></Field>
        </>}
        <Field label="Caller ID sent" hint="For calls out this trunk, unless the extension sets its own."><Input className="font-mono" value={t.outbound_cid} onChange={(e) => set('outbound_cid', e.target.value.trim())} placeholder="256414000100" /></Field>
        <Field label="Most calls at once" hint="0 = no limit. Over it, calls try the next trunk."><NumberInput value={t.max_channels} onChange={(v) => set('max_channels', v)} min={0} max={10000} /></Field>
        <div className="pt-6"><Toggle checked={t.enabled} onChange={(v) => set('enabled', v)} label="Enabled" /></div>
      </div>
      {sbc && (
        <div className="mt-4 rounded-lg bg-surface-2/60 p-3 text-xs text-ink-2">
          <p className="font-medium text-ink">On the Ckiiya SBC, add one endpoint:</p>
          <p className="mt-1">Type <b>PBX</b>, side <b>private</b>, host = this Ckiiya Phone’s address, port = the SIP port under System (5060 by default). No password is needed: the two trust each other by IP. Then route your carrier’s numbers to it.</p>
        </div>
      )}
    </Modal>
  )
}

function InboundForm({ initial, catalog, trunks, onClose, onSaved }: { initial: InboundRoute; catalog: Catalog | null; trunks: Trunk[]; onClose: () => void; onSaved: () => void }) {
  const [r, setR] = useState<InboundRoute>({ ...initial })
  const { err, busy, save } = useSave<InboundRoute>('inbound', 'Route', onSaved, onClose)
  return (
    <Modal open onClose={onClose} title={r.id ? `Edit inbound route ${initial.name}` : 'Add an inbound route'}
      footer={<><Button onClick={onClose}>Cancel</Button><Button variant="primary" busy={busy} onClick={() => save(r)}>Save</Button></>}>
      <ErrorNote>{err}</ErrorNote>
      <div className="grid gap-4">
        <Field label="Name"><Input value={r.name} onChange={(e) => setR({ ...r, name: e.target.value })} placeholder="Main line" autoFocus /></Field>
        <Field label="Number called" hint="As the trunk sends it, without +. A pattern like 25641400XXXX works too. Empty = any other number.">
          <Input className="font-mono" value={r.did} onChange={(e) => setR({ ...r, did: e.target.value })} placeholder="256414000100" />
        </Field>
        <Field label="From trunk"><Select value={String(r.trunk)} onChange={(v) => setR({ ...r, trunk: Number(v) })} options={[{ value: '0', label: 'Any trunk' }, ...trunks.map((t) => ({ value: String(t.id), label: t.name }))]} /></Field>
        <Field label="Send the call to"><DestPicker value={r.dest} onChange={(v) => setR({ ...r, dest: v })} catalog={catalog} /></Field>
      </div>
    </Modal>
  )
}

function OutboundForm({ initial, trunks, onClose, onSaved }: { initial: OutboundRoute; trunks: Trunk[]; onClose: () => void; onSaved: () => void }) {
  const [r, setR] = useState<OutboundRoute>({ ...initial })
  const [pats, setPats] = useState(initial.patterns.join(', '))
  const { err, busy, save } = useSave<OutboundRoute>('outbound', 'Route', onSaved, onClose)
  const toggleTrunk = (id: number) => setR({ ...r, trunks: r.trunks.includes(id) ? r.trunks.filter((x) => x !== id) : [...r.trunks, id] })
  return (
    <Modal open onClose={onClose} wide title={r.id ? `Edit outbound route ${initial.name}` : 'Add an outbound route'}
      footer={<><Button onClick={onClose}>Cancel</Button><Button variant="primary" busy={busy} onClick={() => save({ ...r, patterns: pats.split(',') })}>Save</Button></>}>
      <ErrorNote>{err}</ErrorNote>
      <div className="grid gap-4 sm:grid-cols-3">
        <Field label="Name" className="sm:col-span-2"><Input value={r.name} onChange={(e) => setR({ ...r, name: e.target.value })} placeholder="Uganda national" autoFocus /></Field>
        <Field label="Order" hint="Lower is tried first."><NumberInput value={r.priority} onChange={(v) => setR({ ...r, priority: v })} min={0} max={999} /></Field>
        <Field label="Numbers dialled" className="sm:col-span-3" hint="Comma separated. X = any digit, Z = 1-9, N = 2-9, [1-4] = a range, a final . = anything more.">
          <Input className="font-mono" value={pats} onChange={(e) => setPats(e.target.value)} placeholder="0XXXXXXXXX, 00." />
        </Field>
        <Field label="Remove digits in front"><NumberInput value={r.strip} onChange={(v) => setR({ ...r, strip: v })} min={0} max={20} /></Field>
        <Field label="Then add in front"><Input className="font-mono" value={r.prepend} onChange={(e) => setR({ ...r, prepend: e.target.value.trim() })} placeholder="256" /></Field>
        <div className="pt-6"><Toggle checked={r.enabled} onChange={(v) => setR({ ...r, enabled: v })} label="Enabled" /></div>
        <Field label="Trunks, tried in this order" className="sm:col-span-3" hint="If one fails or is full, the next is tried.">
          <div className="flex flex-wrap gap-2">
            {r.trunks.map((id, i) => <Pill key={id} className="text-ink">{i + 1}. {trunks.find((t) => t.id === id)?.name ?? `#${id}`} <button className="ml-1 text-ink-2" onClick={() => toggleTrunk(id)} aria-label="Remove">×</button></Pill>)}
            {trunks.filter((t) => !r.trunks.includes(t.id)).map((t) => <Button key={t.id} className="h-7 px-2 text-xs" icon={<Plus className="size-3.5" />} onClick={() => toggleTrunk(t.id)}>{t.name}</Button>)}
          </div>
        </Field>
      </div>
    </Modal>
  )
}

function Actions({ isAdmin, onEdit, onDelete, label }: { isAdmin: boolean; onEdit: () => void; onDelete: () => void; label: string }) {
  if (!isAdmin) return null
  return (
    <span className="flex justify-end gap-1">
      <Button variant="ghost" className="h-8 px-2" onClick={onEdit} aria-label={`Edit ${label}`}><Pencil className="size-4" /></Button>
      <Button variant="ghost" className="h-8 px-2" onClick={onDelete} aria-label={`Delete ${label}`}><Trash2 className="size-4" /></Button>
    </span>
  )
}

export function Trunks() {
  const isAdmin = useUser().role === 'admin'
  const { data: cat } = useCatalog()
  const { data: trunks, reload: reloadTrunks } = usePoll(() => api.get<Trunk[]>('/api/trunks'), 0)
  const { data: inbound, reload: reloadIn } = usePoll(() => api.get<InboundRoute[]>('/api/inbound'), 0)
  const { data: outbound, reload: reloadOut } = usePoll(() => api.get<OutboundRoute[]>('/api/outbound'), 0)
  const { data: dash } = usePoll(() => api.get<Dashboard>('/api/dashboard'), 10000)
  const [editT, setEditT] = useState<Trunk | null>(null)
  const [editI, setEditI] = useState<InboundRoute | null>(null)
  const [editO, setEditO] = useState<OutboundRoute | null>(null)
  const { confirm, dialog } = useConfirm()
  const toast = useToast()
  const del = async (path: string, name: string, msg: string, after: () => void) => {
    if (!(await confirm(msg))) return
    try { const r = await api.del<Saved>(path); toast.applied(`${name} deleted`, r.apply); after() } catch (x) { toast.err((x as Error).message) }
  }
  const ts = trunks ?? []
  const tname = (id: number) => (id ? ts.find((t) => t.id === id)?.name ?? `#${id}` : 'Any trunk')

  return (
    <>
      <PageHeader title="Trunks & routes" subtitle="How calls reach the outside world. Put a Ckiiya SBC in front and it needs no password or extra setup." />
      <div className="space-y-4">
        <Card title="Trunks" action={isAdmin && <Button className="h-8" icon={<Plus className="size-4" />} onClick={() => setEditT({ ...blankTrunk, name: ts.length ? '' : 'Ckiiya SBC' })}>Add trunk</Button>}>
          {trunks && !ts.length ? (
            <Empty icon={<Network className="size-5" />} title="No trunks yet">Add your Ckiiya SBC as a trunk to call and be called from outside numbers.</Empty>
          ) : (
            <div className="-mx-5 -my-2 overflow-x-auto">
              <table className="w-full text-sm">
                <thead><tr className="text-left text-xs text-ink-2"><th className="px-5 py-2 font-medium">Name</th><th className="px-3 py-2 font-medium">Type</th><th className="px-3 py-2 font-medium">Address</th><th className="px-3 py-2 font-medium">State</th><th className="px-5 py-2" /></tr></thead>
                <tbody className="divide-y divide-line">
                  {ts.map((t) => {
                    const st = dash?.trunks.find((x) => x.id === t.id)
                    return (
                      <tr key={t.id}>
                        <td className="px-5 py-2.5 font-medium">{t.name}</td>
                        <td className="px-3 py-2.5 text-xs">{t.kind === 'sbc' ? 'Ckiiya SBC' : 'Carrier'}{t.register && ' · registers'}{t.max_channels > 0 && ` · max ${t.max_channels} calls`}</td>
                        <td className="px-3 py-2.5 font-mono text-xs">{t.host}:{t.port} {t.transport.toUpperCase()}</td>
                        <td className="px-3 py-2.5"><span className="inline-flex items-center gap-2"><StatusBadge state={t.enabled ? st?.state : 'disabled'} />{st && st.rtt_ms > 0 && <span className="tabular text-xs text-ink-2">{fmtNum(st.rtt_ms, 0)} ms</span>}{st?.reg_state && <span className="text-xs text-ink-2">{st.reg_state}</span>}</span></td>
                        <td className="px-5 py-2.5"><Actions isAdmin={isAdmin} label={t.name} onEdit={() => setEditT(t)} onDelete={() => del(`/api/trunks/${t.id}`, t.name, `Delete trunk ${t.name}? Calls in progress on it are dropped.`, reloadTrunks)} /></td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          )}
        </Card>

        <Card title={<span className="inline-flex items-center gap-2"><ArrowDownToLine className="size-4" />Inbound routes</span>} action={isAdmin && ts.length > 0 && <Button className="h-8" icon={<Plus className="size-4" />} onClick={() => setEditI({ ...blankIn })}>Add route</Button>}>
          <p className="mb-3 text-xs text-ink-2">Where calls from outside go, by the number they called. Exact numbers win over patterns; a route with no number catches the rest.</p>
          {!inbound?.length ? <p className="text-sm text-ink-2">No inbound routes. Calls from outside are turned away until you add one.</p> : (
            <div className="-mx-5 -mb-2 overflow-x-auto">
              <table className="w-full text-sm">
                <thead><tr className="text-left text-xs text-ink-2"><th className="px-5 py-2 font-medium">Name</th><th className="px-3 py-2 font-medium">Number called</th><th className="px-3 py-2 font-medium">Trunk</th><th className="px-3 py-2 font-medium">Goes to</th><th className="px-5 py-2" /></tr></thead>
                <tbody className="divide-y divide-line">
                  {inbound.map((r) => (
                    <tr key={r.id}>
                      <td className="px-5 py-2.5 font-medium">{r.name}</td>
                      <td className="px-3 py-2.5 font-mono text-xs">{r.did || <span className="font-sans text-ink-2">Any other</span>}</td>
                      <td className="px-3 py-2.5 text-xs">{tname(r.trunk)}</td>
                      <td className="px-3 py-2.5 text-xs">{destLabel(r.dest, cat)}</td>
                      <td className="px-5 py-2.5"><Actions isAdmin={isAdmin} label={r.name} onEdit={() => setEditI(r)} onDelete={() => del(`/api/inbound/${r.id}`, r.name, `Delete inbound route ${r.name}?`, reloadIn)} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>

        <Card title={<span className="inline-flex items-center gap-2"><ArrowUpFromLine className="size-4" />Outbound routes</span>} action={isAdmin && ts.length > 0 && <Button className="h-8" icon={<Plus className="size-4" />} onClick={() => setEditO({ ...blankOut, trunks: ts.slice(0, 1).map((t) => t.id) })}>Add route</Button>}>
          <p className="mb-3 text-xs text-ink-2">Which trunk carries a number an extension dials. Extension numbers always win over these patterns.</p>
          {!outbound?.length ? <p className="text-sm text-ink-2">No outbound routes. Extensions can only call each other.</p> : (
            <div className="-mx-5 -mb-2 overflow-x-auto">
              <table className="w-full text-sm">
                <thead><tr className="text-left text-xs text-ink-2"><th className="px-5 py-2 font-medium">Order</th><th className="px-3 py-2 font-medium">Name</th><th className="px-3 py-2 font-medium">Numbers</th><th className="px-3 py-2 font-medium">Rewrite</th><th className="px-3 py-2 font-medium">Trunks</th><th className="px-5 py-2" /></tr></thead>
                <tbody className="divide-y divide-line">
                  {[...outbound].sort((a, b) => a.priority - b.priority).map((r) => (
                    <tr key={r.id} className={r.enabled ? '' : 'opacity-60'}>
                      <td className="tabular px-5 py-2.5">{r.priority}</td>
                      <td className="px-3 py-2.5 font-medium">{r.name}{!r.enabled && <span className="ml-2 text-xs font-normal text-ink-2">off</span>}</td>
                      <td className="px-3 py-2.5 font-mono text-xs">{r.patterns.join(', ')}</td>
                      <td className="px-3 py-2.5 text-xs">{r.strip || r.prepend ? <>{r.strip > 0 && `drop ${r.strip}`}{r.strip > 0 && r.prepend && ', '}{r.prepend && <>add <span className="font-mono">{r.prepend}</span></>}</> : <span className="text-ink-2">as dialled</span>}</td>
                      <td className="px-3 py-2.5 text-xs">{r.trunks.map(tname).join(' → ')}</td>
                      <td className="px-5 py-2.5"><Actions isAdmin={isAdmin} label={r.name} onEdit={() => setEditO(r)} onDelete={() => del(`/api/outbound/${r.id}`, r.name, `Delete outbound route ${r.name}?`, reloadOut)} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Card>
      </div>
      {editT && <TrunkForm initial={editT} onClose={() => setEditT(null)} onSaved={reloadTrunks} />}
      {editI && <InboundForm initial={editI} catalog={cat} trunks={ts} onClose={() => setEditI(null)} onSaved={reloadIn} />}
      {editO && <OutboundForm initial={editO} trunks={ts} onClose={() => setEditO(null)} onSaved={reloadOut} />}
      {dialog}
    </>
  )
}
