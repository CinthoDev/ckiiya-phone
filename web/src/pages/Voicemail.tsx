import { useState } from 'react'
import { Download, Trash2, Voicemail } from 'lucide-react'
import { api, type VMBox, type VMMessage } from '../lib/api'
import { fmtDateTime, fmtDuration } from '../lib/format'
import { Button, Card, Empty, PageHeader, Pill, cx, useConfirm, usePoll, useToast } from '../components/ui'
import { PlayButton } from '../components/phone'
import { useUser } from '../App'

function Messages({ box, onChange }: { box: VMBox; onChange: () => void }) {
  const { data, reload } = usePoll(() => api.get<VMMessage[]>(`/api/voicemail/${box.number}`), 15000, [box.number])
  const { confirm, dialog } = useConfirm()
  const toast = useToast()
  const remove = async (m: VMMessage) => {
    if (!(await confirm('Delete this message? The phone\'s message light updates.'))) return
    try { await api.del(`/api/voicemail/${box.number}/${m.folder}/${m.id}`); reload(); onChange() } catch (x) { toast.err((x as Error).message) }
  }
  if (data && !data.length) return <p className="text-sm text-ink-2">No messages.</p>
  return (
    <div className="divide-y divide-line">
      {(data ?? []).map((m) => {
        const src = `/api/voicemail/${box.number}/${m.folder}/${m.id}/audio`
        return (
          <div key={m.folder + m.id} className="flex items-center gap-3 py-2.5 first:pt-0 last:pb-0">
            <PlayButton src={src} label={`message from ${m.callerid}`} />
            <div className="min-w-0 flex-1">
              <div className="truncate text-sm">{m.callerid || 'Unknown caller'}</div>
              <div className="text-xs text-ink-2">{fmtDateTime(m.origtime)} · {fmtDuration(m.duration)}</div>
            </div>
            {m.folder === 'INBOX' || m.folder === 'Urgent' ? <Pill className="text-accent">New</Pill> : <Pill>Heard</Pill>}
            <a href={src + '?download=1'} className="rounded-md p-1.5 text-ink-2 hover:bg-surface-2" aria-label="Download"><Download className="size-4" /></a>
            <Button variant="ghost" className="h-8 px-2" onClick={() => remove(m)} aria-label="Delete message"><Trash2 className="size-4" /></Button>
          </div>
        )
      })}
      {dialog}
    </div>
  )
}

export function VoicemailPage() {
  const isAdmin = useUser().role === 'admin'
  const { data, reload } = usePoll(() => api.get<VMBox[]>('/api/voicemail'), 15000)
  const [open, setOpen] = useState<string | null>(null)
  const boxes = data ?? []
  const sel = boxes.find((b) => b.number === open) ?? null
  return (
    <>
      <PageHeader title="Voicemail" subtitle="Messages left for each extension. From a phone, dial *97 for your own box or *98 for any box." />
      {data && !boxes.length ? (
        <Card><Empty icon={<Voicemail className="size-5" />} title="No voicemail boxes">Turn on voicemail for an extension and calls it misses go there.</Empty></Card>
      ) : (
        <div className="grid gap-4 lg:grid-cols-[18rem_1fr]">
          <Card className="self-start">
            <div className="-mx-2 -my-2 space-y-0.5">
              {boxes.map((b) => (
                <button key={b.number} onClick={() => setOpen(b.number)}
                  className={cx('flex w-full items-center gap-3 rounded-lg px-3 py-2 text-left text-sm', open === b.number ? 'bg-surface-2' : 'hover:bg-surface-2/60')}>
                  <span className="font-mono font-medium">{b.number}</span>
                  <span className="flex-1 truncate text-ink-2">{b.name}</span>
                  {b.new > 0 ? <span className="rounded-full bg-[var(--series-1)] px-2 py-0.5 text-xs font-medium text-white tabular">{b.new} new</span> : <span className="text-xs text-ink-2 tabular">{b.old}</span>}
                </button>
              ))}
            </div>
          </Card>
          <Card title={sel ? `${sel.number} ${sel.name}` : 'Messages'}>
            {!sel ? <p className="text-sm text-ink-2">Pick a box to see its messages.</p>
              : isAdmin ? <Messages box={sel} onChange={reload} />
                : <p className="text-sm text-ink-2">{sel.new} new, {sel.old} heard. Listening to messages needs the admin role.</p>}
          </Card>
        </div>
      )}
    </>
  )
}
