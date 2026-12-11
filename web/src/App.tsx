import { useEffect, useState } from 'react'
import { BrowserRouter, Navigate, Route, Routes, useOutletContext } from 'react-router-dom'
import { Loader2 } from 'lucide-react'
import { api, type User } from './lib/api'
import { Layout } from './components/Layout'
import { ToastProvider } from './components/ui'
import { Login } from './pages/Login'
import { Dashboard } from './pages/Dashboard'
import { Extensions } from './pages/Extensions'
import { RingGroups } from './pages/RingGroups'
import { Queues } from './pages/Queues'
import { IVRs } from './pages/IVRs'
import { VoicemailPage } from './pages/Voicemail'
import { Calls } from './pages/Calls'
import { Trunks } from './pages/Trunks'
import { SystemPage } from './pages/System'

export function useUser() {
  return useOutletContext<{ user: User }>().user
}

export default function App() {
  const [user, setUser] = useState<User | null | undefined>(undefined)
  const [needsSetup, setNeedsSetup] = useState(false)

  useEffect(() => {
    api.get<User>('/api/me').then(setUser).catch(async () => {
      const s = await api.get<{ needs_setup: boolean }>('/api/setup').catch(() => ({ needs_setup: false }))
      setNeedsSetup(s.needs_setup)
      setUser(null)
    })
    const out = () => setUser(null)
    window.addEventListener('phone:logout', out)
    return () => window.removeEventListener('phone:logout', out)
  }, [])

  if (user === undefined) {
    return <div className="flex h-full items-center justify-center text-ink-2"><Loader2 className="size-5 animate-spin" /></div>
  }

  return (
    <ToastProvider>
      {!user ? (
        <Login setup={needsSetup} onLogin={(u) => { setNeedsSetup(false); setUser(u) }} />
      ) : (
        <BrowserRouter>
          <Routes>
            <Route element={<Layout user={user} onLogout={() => api.post('/api/logout').finally(() => setUser(null))} />}>
              <Route index element={<Dashboard />} />
              <Route path="extensions" element={<Extensions />} />
              <Route path="ringgroups" element={<RingGroups />} />
              <Route path="queues" element={<Queues />} />
              <Route path="ivr" element={<IVRs />} />
              <Route path="voicemail" element={<VoicemailPage />} />
              <Route path="calls" element={<Calls />} />
              <Route path="trunks" element={<Trunks />} />
              <Route path="system" element={<SystemPage />} />
              <Route path="*" element={<Navigate to="/" replace />} />
            </Route>
          </Routes>
        </BrowserRouter>
      )}
    </ToastProvider>
  )
}
