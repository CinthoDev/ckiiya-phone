import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from 'react'
import { AlertTriangle, CheckCircle2, CircleSlash, Loader2, X, XCircle } from 'lucide-react'
import type { ApplyResult } from '../lib/api'

export function cx(...c: (string | false | null | undefined)[]) {
  return c.filter(Boolean).join(' ')
}

export function Card({ children, className, title, action }: { children: ReactNode; className?: string; title?: ReactNode; action?: ReactNode }) {
  return (
    <section className={cx('rounded-xl bg-surface ring-1 ring-[var(--ring)]', className)}>
      {(title || action) && (
        <header className="flex items-center justify-between gap-3 px-5 pt-4">
          <h2 className="text-sm font-semibold text-ink">{title}</h2>
          {action}
        </header>
      )}
      <div className="p-5">{children}</div>
    </section>
  )
}

export function PageHeader({ title, subtitle, actions }: { title: string; subtitle?: string; actions?: ReactNode }) {
  return (
    <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 className="text-xl font-semibold tracking-tight">{title}</h1>
        {subtitle && <p className="mt-1 text-sm text-ink-2">{subtitle}</p>}
      </div>
      {actions && <div className="flex items-center gap-2">{actions}</div>}
    </div>
  )
}

type BtnProps = React.ButtonHTMLAttributes<HTMLButtonElement> & { variant?: 'primary' | 'secondary' | 'danger' | 'ghost'; busy?: boolean; icon?: ReactNode }
export function Button({ variant = 'secondary', busy, icon, className, children, disabled, ...rest }: BtnProps) {
  const styles = {
    primary: 'bg-primary text-primary-ink font-semibold hover:brightness-105',
    secondary: 'bg-surface ring-1 ring-[var(--ring)] text-ink hover:bg-surface-2',
    danger: 'bg-critical text-white hover:brightness-110',
    ghost: 'text-ink-2 hover:bg-surface-2 hover:text-ink',
  }[variant]
  return (
    <button
      {...rest}
      disabled={disabled || busy}
      className={cx('inline-flex h-9 items-center gap-2 rounded-lg px-3.5 text-sm font-medium transition disabled:cursor-not-allowed disabled:opacity-50', styles, className)}
    >
      {busy ? <Loader2 className="size-4 animate-spin" /> : icon}
      {children}
    </button>
  )
}

export function Field({ label, hint, children, className }: { label: string; hint?: ReactNode; children: ReactNode; className?: string }) {
  return (
    <label className={cx('block', className)}>
      <span className="mb-1.5 block text-xs font-medium text-ink-2">{label}</span>
      {children}
      {hint && <span className="mt-1 block text-xs text-ink-2">{hint}</span>}
    </label>
  )
}

const inputCls = 'h-9 w-full rounded-lg bg-surface px-3 text-sm text-ink ring-1 ring-[var(--ring)] outline-none placeholder:text-ink-2/60 focus:ring-2 focus:ring-focus'

export function Input(props: React.InputHTMLAttributes<HTMLInputElement>) {
  return <input {...props} className={cx(inputCls, props.className)} />
}

export function NumberInput({ value, onChange, ...rest }: { value: number; onChange: (n: number) => void } & Omit<React.InputHTMLAttributes<HTMLInputElement>, 'value' | 'onChange'>) {
  return <Input type="number" inputMode="numeric" value={Number.isFinite(value) ? value : ''} onChange={(e) => onChange(e.target.value === '' ? 0 : Number(e.target.value))} {...rest} />
}

export function Select({ options, value, onChange, className }: { options: { value: string; label: string }[]; value: string; onChange: (v: string) => void; className?: string }) {
  return (
    <select value={value} onChange={(e) => onChange(e.target.value)} className={cx(inputCls, 'pr-8', className)}>
      {options.map((o) => (
        <option key={o.value} value={o.value}>{o.label}</option>
      ))}
    </select>
  )
}

export function Toggle({ checked, onChange, label, hint }: { checked: boolean; onChange: (v: boolean) => void; label: string; hint?: string }) {
  return (
    <label className="flex cursor-pointer items-start gap-3">
      <button
        type="button"
        role="switch"
        aria-checked={checked}
        onClick={() => onChange(!checked)}
        className={cx('relative mt-0.5 h-5 w-9 shrink-0 rounded-full transition', checked ? 'bg-primary' : 'bg-[var(--axis)]')}
      >
        <span className={cx('absolute top-0.5 size-4 rounded-full bg-white shadow transition', checked ? 'left-[18px]' : 'left-0.5')} />
      </button>
      <span>
        <span className="block text-sm text-ink">{label}</span>
        {hint && <span className="block text-xs text-ink-2">{hint}</span>}
      </span>
    </label>
  )
}

/** Status is never color alone: icon + label + color. */
export function StatusBadge({ state }: { state?: string }) {
  const s = state || 'unknown'
  const map: Record<string, { cls: string; icon: ReactNode; label: string }> = {
    up: { cls: 'text-good-ink bg-good/10', icon: <CheckCircle2 className="size-3.5" />, label: 'Up' },
    down: { cls: 'text-critical bg-critical/10', icon: <XCircle className="size-3.5" />, label: 'Down' },
    disabled: { cls: 'text-ink-2 bg-surface-2', icon: <CircleSlash className="size-3.5" />, label: 'Disabled' },
    registered: { cls: 'text-good-ink bg-good/10', icon: <CheckCircle2 className="size-3.5" />, label: 'Registered' },
  }
  const m = map[s] ?? { cls: 'text-ink-2 bg-surface-2', icon: <AlertTriangle className="size-3.5" />, label: s.charAt(0).toUpperCase() + s.slice(1) }
  return <span className={cx('inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-xs font-medium', m.cls)}>{m.icon}{m.label}</span>
}

export function Pill({ children, className }: { children: ReactNode; className?: string }) {
  return <span className={cx('inline-flex items-center rounded-md bg-surface-2 px-1.5 py-0.5 text-xs font-medium text-ink-2', className)}>{children}</span>
}

export function Modal({ open, onClose, title, children, footer, wide }: { open: boolean; onClose: () => void; title: string; children: ReactNode; footer?: ReactNode; wide?: boolean }) {
  useEffect(() => {
    if (!open) return
    const h = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
    window.addEventListener('keydown', h)
    return () => window.removeEventListener('keydown', h)
  }, [open, onClose])
  if (!open) return null
  return (
    <div className="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-black/40 p-4 pt-[8vh] backdrop-blur-[2px]" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className={cx('w-full rounded-xl bg-surface shadow-2xl ring-1 ring-[var(--ring)]', wide ? 'max-w-3xl' : 'max-w-xl')} role="dialog" aria-modal="true" aria-label={title}>
        <div className="flex items-center justify-between border-b border-line px-5 py-3.5">
          <h3 className="font-semibold">{title}</h3>
          <button onClick={onClose} className="rounded-md p-1 text-ink-2 hover:bg-surface-2" aria-label="Close"><X className="size-4" /></button>
        </div>
        <div className="max-h-[70vh] overflow-y-auto p-5">{children}</div>
        {footer && <div className="flex justify-end gap-2 border-t border-line px-5 py-3.5">{footer}</div>}
      </div>
    </div>
  )
}

export function Empty({ icon, title, children }: { icon: ReactNode; title: string; children?: ReactNode }) {
  return (
    <div className="flex flex-col items-center justify-center px-6 py-14 text-center">
      <div className="mb-3 rounded-full bg-surface-2 p-3 text-ink-2">{icon}</div>
      <p className="font-medium">{title}</p>
      {children && <div className="mt-1 max-w-sm text-sm text-ink-2">{children}</div>}
    </div>
  )
}

export function ErrorNote({ children }: { children: ReactNode }) {
  if (!children) return null
  return <div className="mb-4 flex items-start gap-2 rounded-lg bg-critical/10 px-3 py-2 text-sm text-critical"><XCircle className="mt-0.5 size-4 shrink-0" />{children}</div>
}

// ---- toasts ----

type Toast = { id: number; kind: 'ok' | 'warn' | 'err'; text: string }
const ToastCtx = createContext<(kind: Toast['kind'], text: string) => void>(() => {})

export function ToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<Toast[]>([])
  const push = useCallback((kind: Toast['kind'], text: string) => {
    const id = Date.now() + Math.random()
    setToasts((t) => [...t, { id, kind, text }])
    setTimeout(() => setToasts((t) => t.filter((x) => x.id !== id)), kind === 'ok' ? 3500 : 7000)
  }, [])
  return (
    <ToastCtx.Provider value={push}>
      {children}
      <div className="pointer-events-none fixed right-4 bottom-4 z-[60] flex w-80 flex-col gap-2">
        {toasts.map((t) => (
          <div key={t.id} className="pointer-events-auto flex items-start gap-2 rounded-lg bg-surface px-3.5 py-3 text-sm shadow-lg ring-1 ring-[var(--ring)]">
            {t.kind === 'ok' ? <CheckCircle2 className="mt-0.5 size-4 shrink-0 text-good" /> : t.kind === 'warn' ? <AlertTriangle className="mt-0.5 size-4 shrink-0 text-serious" /> : <XCircle className="mt-0.5 size-4 shrink-0 text-critical" />}
            <span>{t.text}</span>
          </div>
        ))}
      </div>
    </ToastCtx.Provider>
  )
}

export function useToast() {
  const push = useContext(ToastCtx)
  return {
    ok: (t: string) => push('ok', t),
    warn: (t: string) => push('warn', t),
    err: (t: string) => push('err', t),
    /** Report the outcome of a change that was pushed to the SIP engine. */
    applied: (what: string, a?: ApplyResult) => {
      if (!a) return push('ok', what)
      if (!a.ok) return push('err', `${what}, but applying failed: ${a.error}`)
      if (a.warnings?.length) a.warnings.forEach((w) => push('warn', w))
      push('ok', a.restarted ? `${what}. The call engine is restarting with the new network settings.` : `${what}. Live for new calls.`)
    },
  }
}

export function useConfirm() {
  const [state, setState] = useState<{ text: string; resolve: (v: boolean) => void } | null>(null)
  const confirm = (text: string) => new Promise<boolean>((resolve) => setState({ text, resolve }))
  const dialog = (
    <Modal
      open={!!state}
      onClose={() => { state?.resolve(false); setState(null) }}
      title="Are you sure?"
      footer={<>
        <Button onClick={() => { state?.resolve(false); setState(null) }}>Cancel</Button>
        <Button variant="danger" onClick={() => { state?.resolve(true); setState(null) }}>Delete</Button>
      </>}
    >
      <p className="text-sm">{state?.text}</p>
    </Modal>
  )
  return { confirm, dialog }
}

/** Poll an async loader every `ms` while the tab is visible. */
export function usePoll<T>(load: () => Promise<T>, ms: number, deps: unknown[] = []) {
  const [data, setData] = useState<T | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [tick, setTick] = useState(0)
  useEffect(() => {
    let alive = true
    const run = () => {
      if (document.hidden) return
      load().then((d) => { if (alive) { setData(d); setError(null) } }).catch((e) => alive && setError(String(e.message ?? e)))
    }
    run()
    const t = ms > 0 ? setInterval(run, ms) : undefined
    return () => { alive = false; if (t) clearInterval(t) }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, tick])
  return { data, error, reload: () => setTick((t) => t + 1), setData }
}
