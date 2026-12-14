export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const isForm = body instanceof FormData
  const res = await fetch(path, {
    method,
    credentials: 'same-origin',
    headers: body !== undefined && !isForm ? { 'Content-Type': 'application/json' } : undefined,
    body: body === undefined ? undefined : isForm ? body : JSON.stringify(body),
  })
  const text = await res.text()
  let data: unknown = null
  try { data = text ? JSON.parse(text) : null } catch { data = text }
  if (!res.ok) {
    const msg = (data && typeof data === 'object' && 'error' in data) ? String((data as { error: string }).error) : res.statusText
    if (res.status === 401 && !path.startsWith('/api/login')) window.dispatchEvent(new Event('phone:logout'))
    throw new ApiError(res.status, msg)
  }
  return data as T
}

export const api = {
  get: <T>(p: string) => request<T>('GET', p),
  post: <T>(p: string, b?: unknown) => request<T>('POST', p, b ?? {}),
  put: <T>(p: string, b: unknown) => request<T>('PUT', p, b),
  del: <T>(p: string) => request<T>('DELETE', p),
}

export type User = { id: number; username: string; role: 'admin' | 'viewer'; created_at: number }
export type ApplyResult = { ts: number; ok: boolean; restarted: boolean; reloaded: string[] | null; warnings: string[] | null; error?: string }

type Base = { id: number; name: string; number: string; created_at?: number; updated_at?: number }
/** Where a call goes: "ext:2104", "vm:2104", "group:3", "queue:2", "ivr:1", "hangup:". */
export type Dest = string

export type Extension = Base & {
  secret?: string
  email: string
  vm_enabled: boolean
  vm_pin?: string
  ring_seconds: number
  record: 'none' | 'in' | 'out' | 'all'
  outbound_cid: string
  max_contacts: number
  enabled: boolean
}
export type RingGroup = Base & { strategy: 'ringall' | 'hunt'; members: string[]; ring_seconds: number; fail_dest: Dest; record: boolean; cid_prefix: string }
export type Queue = Base & {
  strategy: string; members: string[]; agent_seconds: number; max_wait: number; max_callers: number
  announce_position: boolean; wrapup: number; fail_dest: Dest; record: boolean
}
export type IVR = Base & { prompt: number; options: Record<string, Dest>; timeout: number; repeats: number; timeout_dest: Dest; invalid_dest: Dest; direct_dial: boolean }
export type Prompt = Base & { duration_ms: number }
export type Trunk = Base & {
  kind: 'sbc' | 'carrier'; host: string; port: number; transport: 'udp' | 'tcp'; match_ips: string[]
  auth_user: string; auth_pass?: string; has_password?: boolean; register: boolean; from_user: string; from_domain: string
  outbound_cid: string; max_channels: number; enabled: boolean
}
export type InboundRoute = Base & { did: string; trunk: number; dest: Dest }
export type OutboundRoute = Base & { priority: number; patterns: string[]; strip: number; prepend: string; trunks: number[]; enabled: boolean }

export type PresenceState = 'available' | 'ringing' | 'on-call' | 'on-hold' | 'dnd' | 'offline'
export type Contact = { uri: string; user_agent: string; status: string; rtt_ms: number }
export type Presence = { number: string; state: PresenceState; device: string; dnd: boolean; forward: string; contacts: Contact[] }

export type LiveCall = { id: string; from: string; from_name: string; to: string; state: 'ringing' | 'talking' | 'waiting'; where: string; channels: string[]; seconds: number; inbound: boolean; outbound: boolean }
export type QueueMember = { number: string; name: string; status: string; paused: boolean; calls_taken: number; last_call: number }
export type QueueCaller = { position: number; from: string; name: string; wait: number }
export type QueueLive = { id: number; number: string; name: string; waiting: number; longest: number; completed: number; abandoned: number; holdtime: number; members: QueueMember[]; callers: QueueCaller[] }
export type TrunkState = { id: number; name: string; kind: string; state: string; rtt_ms: number; reg_state?: string }
export type CallSummary = { total: number; answered: number; missed: number; inbound: number; outbound: number; internal: number; avg_talk: number; minutes: number }
export type HourBucket = { t: number; inbound: number; outbound: number; internal: number }
export type Dashboard = {
  asterisk_up: boolean; today: CallSummary; hourly: HourBucket[]; extensions: number; presence: Record<string, number>
  calls: LiveCall[]; queues: QueueLive[]; trunks: TrunkState[]
}

export type Call = {
  id: string; start: number; from: string; from_name: string; to: string; answered_by: string
  status: 'answered' | 'voicemail' | 'missed' | 'busy' | 'failed'; direction: 'inbound' | 'outbound' | 'internal'
  talk: number; duration: number; recording: string; legs: number
}

export type VMBox = { number: string; name: string; new: number; old: number }
export type VMMessage = { folder: string; id: string; callerid: string; origtime: number; duration: number }

export type Settings = {
  sip_ip: string; sip_port: number; tcp: boolean; public_ip: string; local_nets: string; rtp_min: number; rtp_max: number
  codecs: string; country_code: string; language: string; tone: string; operator_ext: string; record_notice: number; user_agent: string
  vm_max_messages: number; vm_max_seconds: number; cdr_days: number; recording_days: number
}

export type Status = {
  version: string; asterisk_up: boolean; asterisk_version: string; asterisk_uptime_s?: number; last_apply: ApplyResult
  sip_ip: string; detected_ip: string; sip_port: number; public_ip: string; uptime_s: number; disk?: number; disk_free_gb?: number
}
