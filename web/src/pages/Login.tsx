import { useState } from 'react'
import { Lockup, Mark } from '../components/Logo'
import { api, type User } from '../lib/api'
import { Button, ErrorNote, Field, Input } from '../components/ui'
import { useTheme } from '../components/Layout'

export function Login({ setup, onLogin }: { setup: boolean; onLogin: (u: User) => void }) {
  useTheme()
  const [username, setUsername] = useState(setup ? 'admin' : '')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [token, setToken] = useState('')
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setErr('')
    if (setup && password !== confirm) return setErr('The passwords do not match.')
    setBusy(true)
    try {
      onLogin(await api.post<User>(setup ? '/api/setup' : '/api/login', setup ? { username, password, token: token.trim() } : { username, password }))
    } catch (e) {
      setErr((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="flex min-h-full items-center justify-center p-6">
      <form onSubmit={submit} className="w-full max-w-sm rounded-2xl bg-surface p-8 shadow-xl ring-1 ring-[var(--ring)]">
        <div className="mb-7">
          <h1 className="sr-only">Ckiiya Phone</h1>
          <Mark className="mb-4 size-12" />
          <Lockup size={30} />
          <p className="mt-3 text-sm text-ink-2">{setup ? 'Create the first administrator' : 'Sign in to continue'}</p>
        </div>
        <ErrorNote>{err}</ErrorNote>
        <div className="space-y-4">
          {setup && (
            <Field label="Setup token" hint="Printed in the service log and saved in setup-token in the data directory.">
              <Input autoFocus autoComplete="off" spellCheck={false} value={token} onChange={(e) => setToken(e.target.value)} required />
            </Field>
          )}
          <Field label="Username"><Input autoFocus={!setup} autoComplete="username" value={username} onChange={(e) => setUsername(e.target.value)} required /></Field>
          <Field label="Password" hint={setup ? 'At least 10 characters.' : undefined}>
            <Input type="password" autoComplete={setup ? 'new-password' : 'current-password'} value={password} onChange={(e) => setPassword(e.target.value)} required />
          </Field>
          {setup && <Field label="Confirm password"><Input type="password" autoComplete="new-password" value={confirm} onChange={(e) => setConfirm(e.target.value)} required /></Field>}
          <Button variant="primary" className="w-full justify-center" busy={busy} type="submit">{setup ? 'Create account' : 'Sign in'}</Button>
        </div>
      </form>
    </div>
  )
}
