import { useRef, useState } from 'react'
import { Music, Pencil, Plus, Trash2, Upload, Workflow } from 'lucide-react'
import { api, type ApplyResult, type IVR, type Prompt } from '../lib/api'
import { Button, Card, Empty, ErrorNote, Field, Input, Modal, NumberInput, PageHeader, Select, Toggle, useConfirm, usePoll, useToast } from '../components/ui'
import { DestPicker, PlayButton, destLabel, type Catalog } from '../components/phone'
import { useCatalog } from '../lib/catalog'
import { useUser } from '../App'

const keys = ['1', '2', '3', '4', '5', '6', '7', '8', '9', '0', '*', '#']
const blank: IVR = { id: 0, name: '', number: '', prompt: 0, options: {}, timeout: 5, repeats: 2, timeout_dest: '', invalid_dest: '', direct_dial: false }

function IVRForm({ initial, catalog, prompts, onClose, onSaved }: { initial: IVR; catalog: Catalog | null; prompts: Prompt[]; onClose: () => void; onSaved: () => void }) {
  const [v, setV] = useState<IVR>({ ...initial, options: { ...initial.options } })
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const toast = useToast()
  const set = <K extends keyof IVR>(k: K, x: IVR[K]) => setV((o) => ({ ...o, [k]: x }))
  const setKey = (k: string, d: string) => setV((o) => {
    const options = { ...o.options }
    if (d) options[k] = d
    else delete options[k]
    return { ...o, options }
  })
  const save = async () => {
    setBusy(true); setErr('')
    try {
      const res = v.id ? await api.put<{ apply: ApplyResult }>(`/api/ivrs/${v.id}`, v) : await api.post<{ apply: ApplyResult }>('/api/ivrs', v)
      toast.applied(`IVR ${v.name} saved`, res.apply)
      onSaved(); onClose()
    } catch (x) { setErr((x as Error).message) } finally { setBusy(false) }
  }
  return (
    <Modal open onClose={onClose} wide title={v.id ? `Edit IVR ${initial.name}` : 'Add an IVR menu'}
      footer={<><Button onClick={onClose}>Cancel</Button><Button variant="primary" busy={busy} onClick={save}>Save</Button></>}>
      <ErrorNote>{err}</ErrorNote>
      <p className="mb-4 text-sm text-ink-2">Saving applies to new calls. Callers in the menu now finish on the old one.</p>
      <div className="grid gap-4 sm:grid-cols-3">
        <Field label="Name" className="sm:col-span-2"><Input value={v.name} onChange={(x) => set('name', x.target.value)} placeholder="Main menu" autoFocus /></Field>
        <Field label="Internal number" hint="Optional, for testing from a phone."><Input className="font-mono" inputMode="numeric" value={v.number} onChange={(x) => set('number', x.target.value.trim())} /></Field>
        <Field label="Greeting" className="sm:col-span-2" hint='Short and warm, one choice per line: "Thank you for calling. For sales, press 1. For support, press 2."'>
          <Select value={String(v.prompt)} onChange={(x) => set('prompt', Number(x))} options={[{ value: '0', label: 'No greeting (silence)' }, ...prompts.map((p) => ({ value: String(p.id), label: p.name }))]} />
        </Field>
        <div className="pt-6"><Toggle checked={v.direct_dial} onChange={(x) => set('direct_dial', x)} label="Callers may dial an extension" /></div>
      </div>
      <h4 className="mt-6 mb-3 text-xs font-semibold tracking-wide text-ink-2 uppercase">Keys</h4>
      <div className="grid gap-2 sm:grid-cols-2">
        {keys.map((k) => (
          <div key={k} className="flex items-center gap-2">
            <span className="flex size-9 shrink-0 items-center justify-center rounded-lg bg-surface-2 font-mono font-medium">{k}</span>
            <DestPicker value={v.options[k] ?? ''} onChange={(d) => setKey(k, d)} catalog={catalog} allowEmpty emptyLabel="Not used" exclude={v.id ? `ivr:${v.id}` : undefined} />
          </div>
        ))}
      </div>
      <h4 className="mt-6 mb-3 text-xs font-semibold tracking-wide text-ink-2 uppercase">When nobody presses a key</h4>
      <div className="grid gap-4 sm:grid-cols-4">
        <Field label="Wait for a key (s)"><NumberInput value={v.timeout} onChange={(x) => set('timeout', x)} min={1} max={30} /></Field>
        <Field label="Play the menu" hint="Times in total."><NumberInput value={v.repeats} onChange={(x) => set('repeats', x)} min={1} max={5} /></Field>
        <Field label="Then go to"><DestPicker value={v.timeout_dest} onChange={(x) => set('timeout_dest', x)} catalog={catalog} allowEmpty /></Field>
        <Field label="After wrong keys"><DestPicker value={v.invalid_dest} onChange={(x) => set('invalid_dest', x)} catalog={catalog} allowEmpty /></Field>
      </div>
    </Modal>
  )
}

function Prompts({ prompts, isAdmin, reload }: { prompts: Prompt[]; isAdmin: boolean; reload: () => void }) {
  const file = useRef<HTMLInputElement>(null)
  const [busy, setBusy] = useState(false)
  const { confirm, dialog } = useConfirm()
  const toast = useToast()
  const upload = async (f: File) => {
    setBusy(true)
    try {
      const fd = new FormData()
      fd.append('file', f)
      await api.post('/api/prompts', fd)
      toast.ok(`${f.name} uploaded and converted for phone calls`)
      reload()
    } catch (x) { toast.err((x as Error).message) } finally { setBusy(false); if (file.current) file.current.value = '' }
  }
  const remove = async (p: Prompt) => {
    if (!(await confirm(`Delete the recording ${p.name}?`))) return
    try { await api.del(`/api/prompts/${p.id}`); reload() } catch (x) { toast.err((x as Error).message) }
  }
  return (
    <Card title="Recordings for menus and notices" action={isAdmin && <>
      <input ref={file} type="file" accept=".wav,audio/wav,audio/x-wav" className="hidden" onChange={(e) => e.target.files?.[0] && upload(e.target.files[0])} />
      <Button busy={busy} icon={<Upload className="size-4" />} onClick={() => file.current?.click()}>Upload WAV</Button>
    </>}>
      {!prompts.length ? (
        <p className="text-sm text-ink-2">Upload a WAV recording of each greeting. Any sample rate works; it is converted to 8 kHz mono for calls.</p>
      ) : (
        <div className="divide-y divide-line">
          {prompts.map((p) => (
            <div key={p.id} className="flex items-center gap-3 py-2 first:pt-0 last:pb-0">
              <PlayButton src={`/api/prompts/${p.id}/audio`} label={p.name} />
              <span className="flex-1 text-sm">{p.name}</span>
              <span className="text-xs text-ink-2 tabular">{(p.duration_ms / 1000).toFixed(1)} s</span>
              {isAdmin && <Button variant="ghost" className="h-8 px-2" onClick={() => remove(p)} aria-label={`Delete ${p.name}`}><Trash2 className="size-4" /></Button>}
            </div>
          ))}
        </div>
      )}
      {dialog}
    </Card>
  )
}

export function IVRs() {
  const isAdmin = useUser().role === 'admin'
  const { data: cat, reload } = useCatalog()
  const { data: prompts, reload: reloadPrompts } = usePoll(() => api.get<Prompt[]>('/api/prompts'), 0)
  const [edit, setEdit] = useState<IVR | null>(null)
  const { confirm, dialog } = useConfirm()
  const toast = useToast()
  const remove = async (v: IVR) => {
    if (!(await confirm(`Delete the IVR menu ${v.name}?`))) return
    try { const r = await api.del<{ apply: ApplyResult }>(`/api/ivrs/${v.id}`); toast.applied(`${v.name} deleted`, r.apply); reload() } catch (x) { toast.err((x as Error).message) }
  }
  const rows = cat?.ivrs ?? []
  const promptName = (id: number) => prompts?.find((p) => p.id === id)?.name
  return (
    <>
      <PageHeader title="IVR menus" subtitle="Voice menus: a greeting, then a place to go for each key."
        actions={isAdmin && <Button variant="primary" icon={<Plus className="size-4" />} onClick={() => setEdit({ ...blank })}>Add IVR menu</Button>} />
      <div className="space-y-4">
        {cat && !rows.length ? (
          <Card><Empty icon={<Workflow className="size-5" />} title="No IVR menus yet">Upload a greeting below, then add a menu and send your main number to it from Trunks.</Empty></Card>
        ) : rows.map((v) => (
          <Card key={v.id} title={<span>{v.name}{v.number && <span className="ml-2 font-mono text-ink-2">{v.number}</span>}</span>}
            action={isAdmin && <div>
              <Button variant="ghost" className="h-8 px-2" onClick={() => setEdit(v)} aria-label={`Edit ${v.name}`}><Pencil className="size-4" /></Button>
              <Button variant="ghost" className="h-8 px-2" onClick={() => remove(v)} aria-label={`Delete ${v.name}`}><Trash2 className="size-4" /></Button>
            </div>}>
            <div className="mb-3 flex items-center gap-2 text-sm text-ink-2">
              <Music className="size-4" />{v.prompt ? <>{promptName(v.prompt)} <PlayButton src={`/api/prompts/${v.prompt}/audio`} label="greeting" /></> : 'No greeting'}
            </div>
            <div className="grid gap-1.5 text-sm sm:grid-cols-2 lg:grid-cols-3">
              {keys.filter((k) => v.options[k]).map((k) => (
                <div key={k} className="flex items-center gap-2"><span className="flex size-6 items-center justify-center rounded bg-surface-2 font-mono text-xs">{k}</span>{destLabel(v.options[k], cat)}</div>
              ))}
              {v.direct_dial && <div className="text-ink-2">Or dial an extension</div>}
            </div>
            <p className="mt-3 text-xs text-ink-2">No key after {v.timeout} s, {v.repeats} times: {v.timeout_dest ? destLabel(v.timeout_dest, cat) : 'hang up'}.</p>
          </Card>
        ))}
        <Prompts prompts={prompts ?? []} isAdmin={isAdmin} reload={reloadPrompts} />
      </div>
      {edit && <IVRForm initial={edit} catalog={cat} prompts={prompts ?? []} onClose={() => setEdit(null)} onSaved={reload} />}
      {dialog}
    </>
  )
}
