import { useEffect, useRef, useState } from 'react'
import { CheckCircle2, Download, Plus, Trash2, Upload, XCircle } from 'lucide-react'
import { api, type ApplyResult, type Prompt, type Settings, type Status, type User } from '../lib/api'
import { fmtDateTime, fmtUptime } from '../lib/format'
import { Button, Card, ErrorNote, Field, Input, Modal, NumberInput, PageHeader, Select, Toggle, useConfirm, usePoll, useToast } from '../components/ui'
import { useUser } from '../App'

function Section({ title, desc, children }: { title: string; desc: string; children: React.ReactNode }) {
  return (
    <div className="grid gap-4 border-b border-line py-6 first:pt-0 last:border-0 last:pb-0 lg:grid-cols-[260px_1fr]">
      <div><h3 className="text-sm font-semibold">{title}</h3><p className="mt-1 text-xs text-ink-2">{desc}</p></div>
      <div className="grid gap-4 sm:grid-cols-2">{children}</div>
    </div>
  )
}

function Up({ ok, yes, no }: { ok: boolean; yes: string; no: string }) {
  return <dd className="flex items-center gap-1.5">{ok ? <CheckCircle2 className="size-4 text-good" /> : <XCircle className="size-4 text-critical" />}{ok ? yes : no}</dd>
}

function SystemStatus() {
  const { data: s } = usePoll(() => api.get<Status>('/api/status'), 10000)
  if (!s) return null
  return (
    <Card title="System status">
      <dl className="grid grid-cols-2 gap-x-6 gap-y-3 text-sm sm:grid-cols-4">
        <div><dt className="text-xs text-ink-2">Call engine</dt><Up ok={s.asterisk_up} yes="Running" no="Not answering" /></div>
        <div><dt className="text-xs text-ink-2">SIP address</dt><dd className="font-mono text-xs">{s.sip_ip || s.detected_ip}:{s.sip_port}{s.public_ip && ` (public ${s.public_ip})`}</dd></div>
        <div><dt className="text-xs text-ink-2">Host uptime</dt><dd>{fmtUptime(s.uptime_s)}</dd></div>
        <div><dt className="text-xs text-ink-2">Disk free</dt><dd className="tabular">{s.disk_free_gb != null ? `${s.disk_free_gb.toFixed(1)} GB` : '–'}{s.disk != null && <span className="text-ink-2"> ({Math.round(s.disk)}% used)</span>}</dd></div>
        <div><dt className="text-xs text-ink-2">Ckiiya Phone</dt><dd>{s.version}</dd></div>
        <div className="col-span-2"><dt className="text-xs text-ink-2">Engine</dt><dd>{s.asterisk_version || '–'}{s.asterisk_uptime_s ? <span className="text-ink-2"> · up {fmtUptime(s.asterisk_uptime_s)}</span> : null}</dd></div>
      </dl>
      {s.last_apply?.ts > 0 && (
        <p className={s.last_apply.ok ? 'mt-4 text-xs text-ink-2' : 'mt-4 rounded-lg bg-critical/10 p-3 text-sm text-critical'}>
          Last change applied {fmtDateTime(s.last_apply.ts)}{s.last_apply.ok ? '.' : ` with an error: ${s.last_apply.error}`}
          {s.last_apply.warnings?.map((w) => <span key={w} className="block">{w}</span>)}
        </p>
      )}
    </Card>
  )
}

function Users() {
  const me = useUser()
  const { data, reload } = usePoll(() => api.get<User[]>('/api/users'), 0)
  const [open, setOpen] = useState(false)
  const [form, setForm] = useState({ username: '', password: '', role: 'viewer' })
  const [err, setErr] = useState('')
  const toast = useToast()
  const { confirm, dialog } = useConfirm()
  const add = async () => {
    setErr('')
    try {
      await api.post('/api/users', form)
      toast.ok(`User ${form.username} added`)
      setOpen(false)
      setForm({ username: '', password: '', role: 'viewer' })
      reload()
    } catch (x) { setErr((x as Error).message) }
  }
  return (
    <Card title="Users" action={<Button className="h-8" icon={<Plus className="size-4" />} onClick={() => setOpen(true)}>Add user</Button>}>
      <ul className="divide-y divide-line">
        {(data ?? []).map((u) => (
          <li key={u.id} className="flex items-center justify-between py-2 text-sm">
            <span>{u.username} <span className="text-xs text-ink-2">{u.role === 'admin' ? 'Administrator' : 'Read only'}</span></span>
            {u.id !== me.id && <Button variant="ghost" className="h-7 px-2" aria-label={`Delete ${u.username}`} onClick={async () => {
              if (await confirm(`Delete user ${u.username}?`)) { await api.del(`/api/users/${u.id}`); reload() }
            }}><Trash2 className="size-4" /></Button>}
          </li>
        ))}
      </ul>
      <Modal open={open} onClose={() => setOpen(false)} title="Add user" footer={<><Button onClick={() => setOpen(false)}>Cancel</Button><Button variant="primary" onClick={add}>Add</Button></>}>
        <ErrorNote>{err}</ErrorNote>
        <div className="grid gap-4">
          <Field label="Username"><Input value={form.username} onChange={(e) => setForm({ ...form, username: e.target.value })} /></Field>
          <Field label="Password" hint="At least 10 characters."><Input type="password" value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} autoComplete="new-password" /></Field>
          <Field label="Role"><Select value={form.role} onChange={(v) => setForm({ ...form, role: v })} options={[{ value: 'viewer', label: 'Read only' }, { value: 'admin', label: 'Administrator' }]} /></Field>
        </div>
      </Modal>
      {dialog}
    </Card>
  )
}

function Password() {
  const [cur, setCur] = useState('')
  const [next, setNext] = useState('')
  const toast = useToast()
  return (
    <Card title="Change your password">
      <form className="grid gap-3 sm:grid-cols-[1fr_1fr_auto] sm:items-end" onSubmit={async (e) => {
        e.preventDefault()
        try { await api.post('/api/password', { current: cur, new: next }); toast.ok('Password changed'); setCur(''); setNext('') } catch (x) { toast.err((x as Error).message) }
      }}>
        <Field label="Current password"><Input type="password" value={cur} onChange={(e) => setCur(e.target.value)} autoComplete="current-password" /></Field>
        <Field label="New password"><Input type="password" value={next} onChange={(e) => setNext(e.target.value)} autoComplete="new-password" /></Field>
        <Button type="submit">Change</Button>
      </form>
    </Card>
  )
}

function Backup() {
  const file = useRef<HTMLInputElement>(null)
  const toast = useToast()
  const { confirm, dialog } = useConfirm()
  const restore = async (f: File) => {
    if (!(await confirm('Restoring replaces every extension, group, queue, IVR, trunk, route and setting with the backup. Calls in progress may drop. Continue?'))) return
    try {
      const r = await api.post<{ apply: ApplyResult }>('/api/restore', JSON.parse(await f.text()))
      toast.applied('Backup restored', r.apply)
    } catch (x) { toast.err((x as Error).message) }
  }
  return (
    <Card title="Backup & restore">
      <p className="mb-3 text-sm text-ink-2">The backup holds settings and every PBX object, including extension and trunk passwords. Keep it somewhere safe. Voicemail, recordings and prompt audio are files on disk and are not in it.</p>
      <div className="flex gap-2">
        <a href="/api/backup"><Button icon={<Download className="size-4" />}>Download backup</Button></a>
        <Button icon={<Upload className="size-4" />} onClick={() => file.current?.click()}>Restore…</Button>
        <input ref={file} type="file" accept="application/json" hidden onChange={(e) => e.target.files?.[0] && restore(e.target.files[0])} />
      </div>
      {dialog}
    </Card>
  )
}

export function SystemPage() {
  const user = useUser()
  const isAdmin = user.role === 'admin'
  const [s, setS] = useState<Settings | null>(null)
  const [detected, setDetected] = useState('')
  const [prompts, setPrompts] = useState<Prompt[]>([])
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const toast = useToast()
  useEffect(() => {
    api.get<{ settings: Settings; detected_ip: string }>('/api/settings').then((r) => { setS(r.settings); setDetected(r.detected_ip) })
    api.get<Prompt[]>('/api/prompts').then(setPrompts).catch(() => {})
  }, [])
  if (!s) return null
  const set = <K extends keyof Settings>(k: K, v: Settings[K]) => setS({ ...s, [k]: v })

  const save = async () => {
    setBusy(true)
    setErr('')
    try {
      const r = await api.put<{ settings: Settings; apply: ApplyResult }>('/api/settings', s)
      setS(r.settings)
      toast.applied('Settings saved', r.apply)
    } catch (x) { setErr((x as Error).message) } finally { setBusy(false) }
  }

  return (
    <>
      <PageHeader title="System" actions={isAdmin && <Button variant="primary" busy={busy} onClick={save}>Save changes</Button>} />
      <div className="space-y-3">
        <SystemStatus />
        <Card>
          <ErrorNote>{err}</ErrorNote>
          <fieldset disabled={!isAdmin}>
            <Section title="Network" desc="Changing the address, port or TCP restarts the call engine, which drops calls in progress.">
              <Field label="SIP address" hint={`Leave empty to listen on every address (detected ${detected}).`}><Input className="font-mono" value={s.sip_ip} onChange={(e) => set('sip_ip', e.target.value.trim())} placeholder={detected} /></Field>
              <Field label="SIP port" hint="Phones register here; a Ckiiya SBC sends calls here."><NumberInput value={s.sip_port} onChange={(v) => set('sip_port', v)} /></Field>
              <Field label="Public IP (if behind NAT)" hint="Only for phones outside the office reaching this box directly. Leave empty behind a Ckiiya SBC."><Input className="font-mono" value={s.public_ip} onChange={(e) => set('public_ip', e.target.value.trim())} /></Field>
              <Field label="Local networks" hint="Comma separated. Addresses here are not rewritten to the public IP."><Input className="font-mono text-xs" value={s.local_nets} onChange={(e) => set('local_nets', e.target.value)} /></Field>
              <Field label="RTP ports from"><NumberInput value={s.rtp_min} onChange={(v) => set('rtp_min', v)} /></Field>
              <Field label="RTP ports to" hint="Open this UDP range between phones and this box."><NumberInput value={s.rtp_max} onChange={(v) => set('rtp_max', v)} /></Field>
              <Toggle checked={s.tcp} onChange={(v) => set('tcp', v)} label="SIP over TCP" hint="UDP is always on." />
            </Section>
            <Section title="Calls" desc="How calls sound and how numbers are read.">
              <Field label="Codecs, in order of preference" hint="alaw, ulaw, g722, gsm, g726. Most Ugandan carriers use alaw."><Input className="font-mono" value={s.codecs} onChange={(e) => set('codecs', e.target.value)} /></Field>
              <Field label="Country code" hint="Used to show local numbers in full. 256 for Uganda."><Input className="font-mono" value={s.country_code} onChange={(e) => set('country_code', e.target.value.trim())} /></Field>
              <Field label="Ring and busy tones"><Select value={s.tone} onChange={(v) => set('tone', v)} options={[{ value: 'uk', label: 'UK style (Uganda, Kenya, Tanzania)' }, { value: 'us', label: 'North American' }, { value: 'za', label: 'South African' }]} /></Field>
              <Field label="Operator extension" hint="Callers pressing 0 in voicemail go here. Empty = off."><Input className="font-mono" value={s.operator_ext} onChange={(e) => set('operator_ext', e.target.value.trim())} /></Field>
              <Field label="Recording notice" hint="Played to callers before a recorded inbound call. Upload prompts under IVR.">
                <Select value={String(s.record_notice)} onChange={(v) => set('record_notice', Number(v))} options={[{ value: '0', label: 'No notice' }, ...prompts.map((p) => ({ value: String(p.id), label: p.name }))]} />
              </Field>
              <Field label="Product name in SIP" hint="Left empty, Ckiiya Phone does not name itself in SIP headers."><Input value={s.user_agent} placeholder="Hidden" onChange={(e) => set('user_agent', e.target.value)} /></Field>
            </Section>
            <Section title="Voicemail" desc="Limits for every box.">
              <Field label="Messages per box"><NumberInput value={s.vm_max_messages} onChange={(v) => set('vm_max_messages', v)} /></Field>
              <Field label="Longest message (seconds)"><NumberInput value={s.vm_max_seconds} onChange={(v) => set('vm_max_seconds', v)} /></Field>
            </Section>
            <Section title="Data retention" desc="Older data is deleted every night to keep the disk from filling.">
              <Field label="Call history (days)"><NumberInput value={s.cdr_days} onChange={(v) => set('cdr_days', v)} /></Field>
              <Field label="Call recordings (days)"><NumberInput value={s.recording_days} onChange={(v) => set('recording_days', v)} /></Field>
            </Section>
          </fieldset>
        </Card>
        <div className="grid gap-3 lg:grid-cols-2">
          {isAdmin && <Users />}
          {isAdmin && <Backup />}
          <Password />
        </div>
      </div>
    </>
  )
}
