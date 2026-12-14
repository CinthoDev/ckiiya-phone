import { NavLink, Outlet } from 'react-router-dom'
import { CheckCircle2, Gauge, History, ListOrdered, LogOut, Moon, Network, Settings, Sun, Users, Voicemail, Workflow, XCircle, Phone } from 'lucide-react'
import { useEffect, useState } from 'react'
import { api, type Status, type User } from '../lib/api'
import { cx } from './ui'
import { Lockup } from './Logo'

const nav = [
  { to: '/', label: 'Dashboard', icon: Gauge, end: true },
  { to: '/extensions', label: 'Extensions', icon: Phone },
  { to: '/ringgroups', label: 'Ring groups', icon: Users },
  { to: '/queues', label: 'Queues', icon: ListOrdered },
  { to: '/ivr', label: 'IVR menus', icon: Workflow },
  { to: '/voicemail', label: 'Voicemail', icon: Voicemail },
  { to: '/calls', label: 'Call history', icon: History },
  { to: '/trunks', label: 'Trunks', icon: Network },
  { to: '/system', label: 'System', icon: Settings },
]

export function useTheme() {
  const [theme, setTheme] = useState<'light' | 'dark'>(() => (localStorage.getItem('phone-theme') === 'dark' ? 'dark' : 'light'))
  useEffect(() => {
    document.documentElement.dataset.theme = theme
    localStorage.setItem('phone-theme', theme)
  }, [theme])
  return { theme, toggle: () => setTheme((t) => (t === 'dark' ? 'light' : 'dark')) }
}

function Health() {
  const [s, setS] = useState<Status | null>(null)
  useEffect(() => {
    const load = () => api.get<Status>('/api/status').then(setS).catch(() => {})
    load()
    const t = setInterval(load, 15000)
    return () => clearInterval(t)
  }, [])
  if (!s) return null
  return (
    <div className="space-y-1.5 px-3 text-xs">
      <div className="flex items-center gap-2 text-ink-2">
        {s.asterisk_up ? <CheckCircle2 className="size-3.5 text-good" /> : <XCircle className="size-3.5 text-critical" />}
        Call engine {s.asterisk_up ? 'running' : 'down'}
      </div>
      {s.last_apply && !s.last_apply.ok && s.last_apply.ts > 0 && <div className="text-critical">Last change was not applied. See System.</div>}
      <div className="pt-1 text-ink-2/70">v{s.version}{s.asterisk_version && ` · Asterisk ${s.asterisk_version.replace(/^Asterisk\s+/, '')}`}</div>
    </div>
  )
}

export function Layout({ user, onLogout }: { user: User; onLogout: () => void }) {
  const { theme, toggle } = useTheme()
  return (
    <div className="flex min-h-full">
      <aside className="sticky top-0 hidden h-screen w-60 shrink-0 flex-col border-r border-line bg-surface md:flex">
        <div className="px-5 pt-6 pb-5">
          <Lockup size={24} />
          <div className="mt-1.5 text-xs text-ink-2">Every call, answered inside.</div>
        </div>
        <nav className="flex-1 space-y-0.5 overflow-y-auto px-3">
          {nav.map((n) => (
            <NavLink
              key={n.to}
              to={n.to}
              end={n.end}
              className={({ isActive }) => cx('flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm transition', isActive ? 'bg-surface-2 font-medium text-ink shadow-[inset_3px_0_0_var(--series-1)]' : 'text-ink-2 hover:bg-surface-2 hover:text-ink')}
            >
              <n.icon className="size-4" />
              {n.label}
            </NavLink>
          ))}
        </nav>
        <div className="space-y-3 border-t border-line py-4">
          <Health />
          <div className="flex items-center justify-between px-3">
            <span className="truncate text-xs text-ink-2">{user.username} · {user.role}</span>
            <div className="flex gap-1">
              <button onClick={toggle} className="rounded-md p-1.5 text-ink-2 hover:bg-surface-2" aria-label="Toggle dark mode">{theme === 'dark' ? <Sun className="size-4" /> : <Moon className="size-4" />}</button>
              <button onClick={onLogout} className="rounded-md p-1.5 text-ink-2 hover:bg-surface-2" aria-label="Log out"><LogOut className="size-4" /></button>
            </div>
          </div>
        </div>
      </aside>
      <div className="min-w-0 flex-1">
        <header className="sticky top-0 z-30 flex items-center gap-1 overflow-x-auto border-b border-line bg-surface px-3 py-2 md:hidden">
          {nav.map((n) => (
            <NavLink key={n.to} to={n.to} end={n.end} className={({ isActive }) => cx('flex shrink-0 items-center gap-1.5 rounded-md px-2.5 py-1.5 text-xs', isActive ? 'bg-surface-2 font-medium text-ink' : 'text-ink-2')}>
              <n.icon className="size-3.5" />{n.label}
            </NavLink>
          ))}
          <button onClick={toggle} className="ml-auto shrink-0 rounded-md p-1.5 text-ink-2" aria-label="Toggle dark mode">{theme === 'dark' ? <Sun className="size-4" /> : <Moon className="size-4" />}</button>
        </header>
        <main className="mx-auto max-w-7xl p-5 md:p-8">
          <Outlet context={{ user }} />
        </main>
      </div>
    </div>
  )
}
