export function fmtNum(n: number, digits = 0): string {
  if (!isFinite(n)) return '–'
  return n.toLocaleString(undefined, { maximumFractionDigits: digits, minimumFractionDigits: digits })
}

export function fmtDuration(seconds: number): string {
  if (!isFinite(seconds) || seconds <= 0) return '0s'
  const s = Math.round(seconds)
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const r = s % 60
  if (h > 0) return `${h}h ${m}m`
  if (m > 0) return `${m}m ${r.toString().padStart(2, '0')}s`
  return `${r}s`
}

export function fmtTime(unix: number): string {
  return new Date(unix * 1000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })
}

export function fmtDateTime(unix: number): string {
  const d = new Date(unix * 1000)
  const today = new Date()
  const sameDay = d.toDateString() === today.toDateString()
  return sameDay
    ? d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })
    : d.toLocaleString([], { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' })
}

export function fmtAgo(unix: number): string {
  const s = Math.max(0, Date.now() / 1000 - unix)
  if (s < 60) return `${Math.floor(s)}s ago`
  if (s < 3600) return `${Math.floor(s / 60)}m ago`
  if (s < 86400) return `${Math.floor(s / 3600)}h ago`
  return `${Math.floor(s / 86400)}d ago`
}

export function fmtUptime(s: number): string {
  const d = Math.floor(s / 86400)
  const h = Math.floor((s % 86400) / 3600)
  const m = Math.floor((s % 3600) / 60)
  return d > 0 ? `${d}d ${h}h` : h > 0 ? `${h}h ${m}m` : `${m}m`
}

/** Groups a number for people (E.164 in data): +256414000100 -> +256 414 000 100. */
export function fmtPhone(n: string): string {
  if (/^\+?256\d{9}$/.test(n)) {
    const d = n.replace(/^\+/, '')
    return `+256 ${d.slice(3, 6)} ${d.slice(6, 9)} ${d.slice(9)}`
  }
  return n
}
