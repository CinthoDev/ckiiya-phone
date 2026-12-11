import { useState } from 'react'
import { Copy, Eye, EyeOff, Pencil, Phone, Plus, Trash2 } from 'lucide-react'
import { api, type ApplyResult, type Extension, type Presence, type Status } from '../lib/api'
import { Button, Card, Empty, ErrorNote, Field, Input, Modal, NumberInput, PageHeader, Pill, Select, Toggle, useConfirm, usePoll, useToast } from '../components/ui'
import { PresenceBadge } from '../components/phone'
import { useUser } from '../App'

const blank = (n: string): Extension => ({
  id: 0, name: '', number: n, secret: '', email: '', vm_enabled: true, vm_pin: '', ring_seconds: 25, record: 'none',
  outbound_cid: '', max_contacts: 2, enabled: true,
})

function nextNumber(exts: Extension[]) {
  const nums = exts.map((e) => Number(e.number)).filter((n) => Number.isFinite(n))
  return nums.length ? String(Math.max(...nums) + 1) : '2100'
}

function ExtensionForm({ initial, onClose, onSaved }: { initial: Extension; onClose: () => void; onSaved: () => void }) {
  const [e, setE] = useState<Extension>({ ...initial })
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const toast = useToast()
  const set = <K extends keyof Extension>(k: K, v: Extension[K]) => setE((x) => ({ ...x, [k]: v }))

  const save = async () => {
    setBusy(true)
    setErr('')
    try {
      const res = e.id
        ? await api.put<{ apply: ApplyResult }>(`/api/extensions/${e.id}`, e)
        : await api.post<{ apply: ApplyResult }>('/api/extensions', e)
      toast.applied(`Extension ${e.number} saved`, res.apply)
      onSaved()
      onClose()
    } catch (x) {
      setErr((x as Error).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal open onClose={onClose} wide title={e.id ? `Edit extension ${initial.number}` : 'Add an extension'}
      footer={<><Button onClick={onClose}>Cancel</Button><Button variant="primary" busy={busy} onClick={save}>Save</Button></>}>
      <ErrorNote>{err}</ErrorNote>
      <div className="grid gap-4 sm:grid-cols-3">
        <Field label="Number" hint="2-6 digits."><Input className="font-mono" inputMode="numeric" value={e.number} onChange={(x) => set('number', x.target.value.trim())} autoFocus={!e.id} /></Field>
        <Field label="Name" className="sm:col-span-2" hint="Shown on other phones when this one calls."><Input value={e.name} onChange={(x) => set('name', x.target.value)} placeholder="Reception" autoFocus={!!e.id} /></Field>
        <Field label="SIP password" className="sm:col-span-2" hint={e.id ? 'Leave as is, or type a new one (12+ letters and digits).' : 'Leave empty to generate a strong one.'}>
          <Input className="font-mono" value={e.secret ?? ''} onChange={(x) => set('secret', x.target.value)} autoComplete="off" spellCheck={false} />
        </Field>
        <Field label="Phones at once" hint="Desk phone plus softphone = 2."><NumberInput value={e.max_contacts} onChange={(v) => set('max_contacts', v)} min={1} max={10} /></Field>
        <Field label="Ring for (seconds)" hint="Then voicemail, if on."><NumberInput value={e.ring_seconds} onChange={(v) => set('ring_seconds', v)} min={5} max={120} /></Field>
        <Field label="Record calls" hint="Recorded callers hear the notice set in System.">
          <Select value={e.record} onChange={(v) => set('record', v as Extension['record'])} options={[
            { value: 'none', label: 'No' }, { value: 'in', label: 'Calls to this extension' }, { value: 'out', label: 'Calls it makes outside' }, { value: 'all', label: 'Both' }]} />
        </Field>
        <Field label="Outbound caller ID" hint="Number shown outside. Empty = the trunk's."><Input className="font-mono" value={e.outbound_cid} onChange={(x) => set('outbound_cid', x.target.value.trim())} placeholder="+256414000100" /></Field>
      </div>
      <h4 className="mt-6 mb-3 text-xs font-semibold tracking-wide text-ink-2 uppercase">Voicemail</h4>
      <div className="grid gap-4 sm:grid-cols-3">
        <Toggle checked={e.vm_enabled} onChange={(v) => set('vm_enabled', v)} label="Voicemail box" hint="Takes calls nobody answers. Dial *97 to listen." />
        {e.vm_enabled && <Field label="PIN" hint="4-8 digits. Empty = generate."><Input className="font-mono" inputMode="numeric" value={e.vm_pin ?? ''} onChange={(x) => set('vm_pin', x.target.value.trim())} /></Field>}
        {e.vm_enabled && <Field label="Email (for your records)"><Input type="email" value={e.email} onChange={(x) => set('email', x.target.value.trim())} /></Field>}
      </div>
      <div className="mt-6"><Toggle checked={e.enabled} onChange={(v) => set('enabled', v)} label="Enabled" hint="A disabled extension cannot register or take calls." /></div>
    </Modal>
  )
}

function Credentials({ e, onClose }: { e: Extension; onClose: () => void }) {
  const { data: st } = usePoll(() => api.get<Status>('/api/status'), 0)
  const [show, setShow] = useState(false)
  const toast = useToast()
  const host = st ? (st.sip_ip || st.detected_ip) + (st.sip_port !== 5060 ? `:${st.sip_port}` : '') : '…'
  const rows: [string, string, boolean?][] = [['SIP server', host], ['Username', e.number], ['Password', e.secret ?? '', true], ['Voicemail PIN', e.vm_enabled ? (e.vm_pin ?? '') : '–', true]]
  return (
    <Modal open onClose={onClose} title={`Set up a phone for ${e.number} ${e.name}`} footer={<Button onClick={onClose}>Done</Button>}>
      <p className="mb-4 text-sm text-ink-2">Enter these in the phone's SIP account settings. Transport UDP. The phone registers within a minute.</p>
      <dl className="divide-y divide-line rounded-lg ring-1 ring-[var(--ring)]">
        {rows.map(([k, v, secret]) => (
          <div key={k} className="flex items-center justify-between gap-3 px-4 py-2.5">
            <dt className="text-sm text-ink-2">{k}</dt>
            <dd className="flex items-center gap-1.5 font-mono text-sm">
              {secret && !show ? '••••••••••' : v}
              <button className="rounded p-1 text-ink-2 hover:bg-surface-2" aria-label={`Copy ${k}`} onClick={() => navigator.clipboard.writeText(v).then(() => toast.ok(`${k} copied`))}><Copy className="size-3.5" /></button>
            </dd>
          </div>
        ))}
      </dl>
      <Button variant="ghost" className="mt-3" icon={show ? <EyeOff className="size-4" /> : <Eye className="size-4" />} onClick={() => setShow(!show)}>{show ? 'Hide' : 'Show'} secrets</Button>
      <p className="mt-4 text-xs text-ink-2">From a phone: *97 your voicemail, *98 any voicemail, *78 / *79 do not disturb on / off, *72&lt;number&gt; / *73 forward on / off, *8 pick up a ringing phone, *43 echo test.</p>
    </Modal>
  )
}

function ForwardForm({ e, current, onClose, onSaved }: { e: Extension; current: string; onClose: () => void; onSaved: () => void }) {
  const [to, setTo] = useState(current)
  const [err, setErr] = useState('')
  const toast = useToast()
  const save = async (value: string) => {
    try {
      await api.put(`/api/extensions/${e.id}/forward`, { to: value })
      toast.ok(value ? `Calls to ${e.number} now go to ${value}` : `Forwarding off for ${e.number}`)
      onSaved()
      onClose()
    } catch (x) { setErr((x as Error).message) }
  }
  return (
    <Modal open onClose={onClose} title={`Forward ${e.number} ${e.name}`}
      footer={<>{current && <Button onClick={() => save('')}>Turn off</Button>}<Button variant="primary" onClick={() => save(to.trim())}>Forward</Button></>}>
      <ErrorNote>{err}</ErrorNote>
      <Field label="Send every call to" hint="Another extension or an outside number. The phone can change this too, with *72 and *73.">
        <Input className="font-mono" value={to} onChange={(x) => setTo(x.target.value)} autoFocus placeholder="0772123456" />
      </Field>
    </Modal>
  )
}

export function Extensions() {
  const user = useUser()
  const isAdmin = user.role === 'admin'
  const { data, reload } = usePoll(() => api.get<Extension[]>('/api/extensions'), 0)
  const { data: pres, reload: reloadPres } = usePoll(() => api.get<Record<string, Presence>>('/api/presence'), 4000)
  const [edit, setEdit] = useState<Extension | null>(null)
  const [creds, setCreds] = useState<Extension | null>(null)
  const [fwd, setFwd] = useState<Extension | null>(null)
  const { confirm, dialog } = useConfirm()
  const toast = useToast()

  const remove = async (e: Extension) => {
    if (!(await confirm(`Delete extension ${e.number} ${e.name}? Its phones stop working, and its voicemail box is no longer reachable.`))) return
    try {
      const r = await api.del<{ apply: ApplyResult }>(`/api/extensions/${e.id}`)
      toast.applied(`Extension ${e.number} deleted`, r.apply)
      reload()
    } catch (x) { toast.err((x as Error).message) }
  }
  const dnd = async (e: Extension, on: boolean) => {
    try {
      await api.put(`/api/extensions/${e.id}/dnd`, { on })
      toast.ok(on ? `${e.number} is on do not disturb. Calls skip it.` : `${e.number} takes calls again.`)
      reloadPres()
    } catch (x) { toast.err((x as Error).message) }
  }

  const rows = data ?? []
  const registered = rows.filter((e) => pres?.[e.number] && pres[e.number].state !== 'offline').length

  return (
    <>
      <PageHeader title="Extensions" subtitle={data ? `${rows.length} extensions, ${registered} with a phone online.` : 'Loading…'}
        actions={isAdmin && <Button variant="primary" icon={<Plus className="size-4" />} onClick={() => setEdit(blank(nextNumber(rows)))}>Add extension</Button>} />
      <Card>
        {data && !rows.length ? (
          <Empty icon={<Phone className="size-5" />} title="No extensions yet">Each desk phone or softphone signs in to an extension. Add one, then enter its number and password on the phone.</Empty>
        ) : (
          <div className="-mx-5 -my-2 overflow-x-auto">
            <table className="w-full text-sm">
              <thead><tr className="text-left text-xs text-ink-2">
                <th className="px-5 py-2 font-medium">Number</th><th className="px-3 py-2 font-medium">Name</th><th className="px-3 py-2 font-medium">State</th>
                <th className="px-3 py-2 font-medium">Phones</th><th className="px-3 py-2 font-medium">Options</th><th className="px-5 py-2" />
              </tr></thead>
              <tbody className="divide-y divide-line">
                {rows.map((e) => {
                  const p = pres?.[e.number]
                  return (
                    <tr key={e.id} className="hover:bg-surface-2/50">
                      <td className="px-5 py-3 font-mono font-medium">{e.number}</td>
                      <td className="px-3 py-3">{e.name}</td>
                      <td className="px-3 py-3">
                        {p ? <PresenceBadge state={e.enabled ? p.state : 'offline'} /> : <span className="text-xs text-ink-2">…</span>}
                        {p?.forward && <div className="mt-0.5 text-xs text-ink-2">Forwarded to <span className="font-mono">{p.forward}</span></div>}
                      </td>
                      <td className="px-3 py-3 text-xs text-ink-2">
                        {p?.contacts.length ? p.contacts.map((c) => (
                          <div key={c.uri} className="truncate" title={c.uri}>
                            <span className="font-mono">{c.uri.replace(/^sips?:[^@]*@/, '').replace(/;.*$/, '')}</span>
                            {c.user_agent && <span> · {c.user_agent}</span>}
                            {c.rtt_ms > 0 && <span className="tabular"> · {c.rtt_ms.toFixed(0)} ms</span>}
                          </div>
                        )) : 'Not registered'}
                      </td>
                      <td className="px-3 py-3"><div className="flex flex-wrap gap-1">
                        {!e.enabled && <Pill>Disabled</Pill>}
                        {e.vm_enabled && <Pill>Voicemail</Pill>}
                        {e.record !== 'none' && <Pill className="text-[var(--warn)]">Recorded: {e.record === 'all' ? 'all' : e.record === 'in' ? 'incoming' : 'outgoing'}</Pill>}
                        {e.outbound_cid && <Pill>CID {e.outbound_cid}</Pill>}
                      </div></td>
                      <td className="px-5 py-3 text-right whitespace-nowrap">
                        {isAdmin && <>
                          <Button variant="ghost" className="h-8 px-2 text-xs" onClick={() => dnd(e, !p?.dnd)}>{p?.dnd ? 'DND off' : 'DND'}</Button>
                          <Button variant="ghost" className="h-8 px-2 text-xs" onClick={() => setFwd(e)}>Forward</Button>
                          <Button variant="ghost" className="h-8 px-2 text-xs" onClick={() => setCreds(e)}>Phone setup</Button>
                          <Button variant="ghost" className="h-8 px-2" onClick={() => setEdit(e)} aria-label={`Edit ${e.number}`}><Pencil className="size-4" /></Button>
                          <Button variant="ghost" className="h-8 px-2" onClick={() => remove(e)} aria-label={`Delete ${e.number}`}><Trash2 className="size-4" /></Button>
                        </>}
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
      </Card>
      {edit && <ExtensionForm initial={edit} onClose={() => setEdit(null)} onSaved={reload} />}
      {creds && <Credentials e={creds} onClose={() => setCreds(null)} />}
      {fwd && <ForwardForm e={fwd} current={pres?.[fwd.number]?.forward ?? ''} onClose={() => setFwd(null)} onSaved={reloadPres} />}
      {dialog}
    </>
  )
}
