import * as http from 'node:http'
import { randomUUID } from 'node:crypto'
import { SSEParser } from '../shared/protocol'
import { AGENT_COMMAND_OPS } from '../shared/ipc'

export const AGENT_EVENT_KINDS = [
  'user',
  'agent',
  'thought',
  'tool',
  'tool_update',
  'plan',
  'usage',
  'info',
  'config',
  'permission',
  'permission_answer',
  'hold',
  'hold_answer',
  'turn_end',
  'divider',
  'unknown'
] as const
export type AgentEventKind = (typeof AGENT_EVENT_KINDS)[number]
export type AgentEvent = {
  session: string
  seq: number
  kind: AgentEventKind
  time: string
  data: unknown
}
export type SessionRecord = {
  id: string
  adapter: string
  agentSessionId: string
  project: string
  cwd: string
  title: string
  model: string
  mode: string
  status: string
  bytes: number
  created: string
  updated: string
}
export type AdapterState = {
  name: string
  status: string
  reason: string
  capabilities: {
    loadSession: boolean
    image: boolean
    authMethods: Array<{ id: string; type: string }> // type: agent, terminal or env_var
  }
}
export type SessionQuery = { project?: string; limit?: number; cursor?: string }

const REQUEST_TIMEOUT_MS = 30_000
const STREAM_IDLE_MS = 60_000 // daemon keep-alive is 15 s
const MAX_RESPONSE_BYTES = 16 * 1024 * 1024
export const BACKOFF_MIN_MS = 1_000
export const BACKOFF_MAX_MS = 30_000

function errorText(status: number, raw: string): string {
  try {
    const parsed = JSON.parse(raw) as { error?: unknown }
    if (typeof parsed.error === 'string' && parsed.error) return parsed.error
  } catch {
    // fall through to the generic message
  }
  return `Agent request rejected (${status})`
}

// Commands are synchronous on the daemon (2 min write deadline; 10 min for
// agent.login), so the client waits a little longer than that.
export function commandTimeoutMs(op: string): number {
  return (op === 'agent.login' ? 10 : 2) * 60_000 + 15_000
}

function request(
  socketPath: string,
  method: 'GET' | 'POST',
  path: string,
  body?: unknown,
  timeoutMs = REQUEST_TIMEOUT_MS
): Promise<unknown> {
  return new Promise((resolve, reject) => {
    const payload = body === undefined ? undefined : JSON.stringify(body)
    const req = http.request(
      {
        socketPath,
        path,
        method,
        headers:
          payload === undefined
            ? { Accept: 'application/json' }
            : {
                Accept: 'application/json',
                'Content-Type': 'application/json',
                'Content-Length': Buffer.byteLength(payload)
              }
      },
      (res) => {
        const chunks: Buffer[] = []
        let size = 0
        res.on('data', (c: Buffer) => {
          size += c.length
          if (size > MAX_RESPONSE_BYTES) {
            req.destroy(new Error('Agent response too large'))
            return
          }
          chunks.push(c)
        })
        res.on('end', () => {
          const raw = Buffer.concat(chunks).toString('utf8')
          if (res.statusCode !== 200) {
            reject(new Error(errorText(res.statusCode ?? 0, raw)))
            return
          }
          try {
            resolve(JSON.parse(raw))
          } catch {
            reject(new Error('Invalid agent response encoding'))
          }
        })
        res.on('error', reject)
      }
    )
    req.setTimeout(timeoutMs, () => req.destroy(new Error('Agent request timed out')))
    req.on('error', reject)
    req.end(payload)
  })
}

function field(value: unknown, key: string): unknown[] {
  const raw =
    typeof value === 'object' && value !== null
      ? (value as Record<string, unknown>)[key]
      : undefined
  return Array.isArray(raw) ? raw : []
}

export async function listAgents(socketPath: string): Promise<AdapterState[]> {
  return field(await request(socketPath, 'GET', '/v0.1/agents'), 'agents') as AdapterState[]
}

export async function listSessions(
  socketPath: string,
  q: SessionQuery = {}
): Promise<{ sessions: SessionRecord[]; cursor: string }> {
  const params = new URLSearchParams()
  if (q.project) params.set('project', q.project)
  if (q.limit !== undefined) params.set('limit', String(q.limit))
  if (q.cursor) params.set('cursor', q.cursor)
  const qs = params.toString()
  const res = await request(socketPath, 'GET', `/v0.1/agents/sessions${qs ? `?${qs}` : ''}`)
  const cursor = (res as { cursor?: unknown } | null)?.cursor
  return {
    sessions: field(res, 'sessions') as SessionRecord[],
    cursor: typeof cursor === 'string' ? cursor : ''
  }
}

export async function sessionEvents(
  socketPath: string,
  id: string,
  after = 0,
  limit?: number
): Promise<AgentEvent[]> {
  const params = new URLSearchParams({ after: String(after) })
  if (limit !== undefined) params.set('limit', String(limit))
  const res = await request(
    socketPath,
    'GET',
    `/v0.1/agents/sessions/${encodeURIComponent(id)}/events?${params.toString()}`
  )
  return field(res, 'events') as AgentEvent[]
}

export function isAgentCommandOp(op: unknown): op is (typeof AGENT_COMMAND_OPS)[number] {
  return typeof op === 'string' && (AGENT_COMMAND_OPS as readonly string[]).includes(op)
}

export function agentCommand(
  socketPath: string,
  op: string,
  body: Record<string, unknown> = {},
  id: string = randomUUID()
): Promise<unknown> {
  if (!isAgentCommandOp(op)) return Promise.reject(new Error(`VALIDATION: unknown op ${op}`))
  return request(
    socketPath,
    'POST',
    '/v0.1/agents/commands',
    { id, op, body },
    commandTimeoutMs(op)
  )
}

type StreamHooks = {
  /** Called per parsed frame of the wanted name; false means ignored (duplicate). */
  onFrame: (data: unknown) => boolean
  /** Called once when the stream is permanently over (never on cancel). */
  onClosed: (status: number | string) => void
  /** Identifies the resume point, so repeated parse failures at it can be counted. */
  resumeKey: () => string
  /** Path for the next connection attempt (lets the caller resume). */
  path: () => string
  eventName: string
  minDelayMs: number
  maxDelayMs: number
}

// One long-lived SSE subscription: reconnects with exponential backoff
// (min -> max, reset once a frame arrives) and stops only when cancelled or
// when the daemon answers 4xx (the resource is gone; retrying cannot help).
const MAX_FRAME_BYTES = 1024 * 1024
const MAX_PARSE_FAILURES = 3

function openSse(socketPath: string, hooks: StreamHooks): () => void {
  let stopped = false
  let delay = hooks.minDelayMs
  let timer: ReturnType<typeof setTimeout> | null = null
  let req: http.ClientRequest | null = null
  let failKey = ''
  let failCount = 0

  const close = (status: number | string): void => {
    if (stopped) return
    stopped = true
    if (timer) clearTimeout(timer)
    timer = null
    hooks.onClosed(status)
  }

  const retry = (): void => {
    if (stopped || timer) return
    timer = setTimeout(() => {
      timer = null
      connect()
    }, delay)
    delay = Math.min(delay * 2, hooks.maxDelayMs)
  }

  const connect = (): void => {
    if (stopped) return
    const parser = new SSEParser(MAX_FRAME_BYTES)
    let finished = false
    const finish = (again: boolean): void => {
      if (finished) return
      finished = true
      if (again) retry()
    }
    const r = http.request(
      { socketPath, path: hooks.path(), method: 'GET', headers: { Accept: 'text/event-stream' } },
      (res) => {
        const ct = String(res.headers['content-type'] ?? '')
        const status = res.statusCode ?? 0
        if (status !== 200 || !ct.startsWith('text/event-stream')) {
          res.resume()
          // 4xx (except timeouts/throttling) means the target is gone.
          const permanent = status >= 400 && status < 500 && status !== 408 && status !== 429
          finish(!permanent)
          if (permanent) close(status)
          return
        }
        res.on('data', (chunk: Buffer) => {
          let events: ReturnType<SSEParser['append']>
          try {
            events = parser.append(chunk)
          } catch {
            r.destroy()
            const key = hooks.resumeKey()
            failCount = key === failKey ? failCount + 1 : 1
            failKey = key
            if (failCount >= MAX_PARSE_FAILURES) {
              finished = true
              close('frame-too-large')
            } else finish(true)
            return
          }
          try {
            for (const ev of events) {
              if (ev.name !== hooks.eventName) continue
              let parsed: unknown
              try {
                parsed = JSON.parse(ev.data)
              } catch {
                continue
              }
              if (hooks.onFrame(parsed)) {
                delay = hooks.minDelayMs
                failCount = 0
              }
            }
          } catch {
            // A consumer error leaves the resume point unchanged: reconnect.
            r.destroy()
            finish(true)
          }
        })
        res.on('end', () => finish(true))
        res.on('error', () => finish(true))
      }
    )
    req = r
    r.setTimeout(STREAM_IDLE_MS, () => r.destroy(new Error('Agent stream idle')))
    r.on('error', () => finish(true))
    r.end()
  }

  connect()
  return () => {
    stopped = true
    if (timer) clearTimeout(timer)
    timer = null
    req?.destroy()
    req = null
  }
}

export type StreamOpts = { minDelayMs?: number; maxDelayMs?: number }

export function streamSession(
  socketPath: string,
  id: string,
  after: number,
  onEvent: (e: AgentEvent) => void,
  opts: StreamOpts = {},
  onClosed: (status: number | string) => void = () => {}
): () => void {
  let last = after
  return openSse(socketPath, {
    eventName: 'agent',
    minDelayMs: opts.minDelayMs ?? BACKOFF_MIN_MS,
    maxDelayMs: opts.maxDelayMs ?? BACKOFF_MAX_MS,
    path: () => `/v0.1/agents/sessions/${encodeURIComponent(id)}/stream?after=${last}`,
    onFrame: (data) => {
      const ev = data as AgentEvent
      if (typeof ev?.seq !== 'number' || ev.seq <= last) return false
      onEvent(ev)
      last = ev.seq
      return true
    },
    resumeKey: () => String(last),
    onClosed
  })
}

export function streamSessionList(
  socketPath: string,
  onRecord: (r: SessionRecord) => void,
  opts: StreamOpts = {},
  onClosed: (status: number | string) => void = () => {}
): () => void {
  return openSse(socketPath, {
    eventName: 'session',
    minDelayMs: opts.minDelayMs ?? BACKOFF_MIN_MS,
    maxDelayMs: opts.maxDelayMs ?? BACKOFF_MAX_MS,
    path: () => '/v0.1/agents/stream',
    onFrame: (data) => {
      if (typeof data !== 'object' || data === null) return false
      onRecord(data as SessionRecord)
      return true
    },
    resumeKey: () => '',
    onClosed
  })
}

export type AgentPush =
  | { type: 'event'; watch: string; event: AgentEvent }
  | { type: 'session'; watch: string; record: SessionRecord }
  | { type: 'closed'; watch: string; status: number | string }

export type AgentStreamFns = {
  streamSession: typeof streamSession
  streamSessionList: typeof streamSessionList
}

// Tracks renderer-initiated watches so the window can drop them all on close.
export class AgentWatches {
  private readonly stops = new Map<string, () => void>()
  private sink: ((m: AgentPush) => void) | null = null
  constructor(
    private readonly socketPath: string,
    private readonly fns: AgentStreamFns = { streamSession, streamSessionList }
  ) {}
  setSink(sink: ((m: AgentPush) => void) | null): void {
    this.sink = sink
  }
  watch(session: string | undefined, after = 0): string {
    if (this.stops.size >= 32) throw new Error('Too many agent watches')
    const watch = randomUUID()
    const push = (m: AgentPush): void => this.sink?.(m)
    const closed = (status: number | string): void => {
      this.stops.delete(watch)
      push({ type: 'closed', watch, status })
    }
    this.stops.set(
      watch,
      session === undefined
        ? this.fns.streamSessionList(
            this.socketPath,
            (record) => push({ type: 'session', watch, record }),
            {},
            closed
          )
        : this.fns.streamSession(
            this.socketPath,
            session,
            after,
            (event) => push({ type: 'event', watch, event }),
            {},
            closed
          )
    )
    return watch
  }
  unwatch(watch: string): boolean {
    const stop = this.stops.get(watch)
    if (!stop) return false
    this.stops.delete(watch)
    stop()
    return true
  }
  closeAll(): void {
    for (const stop of this.stops.values()) stop()
    this.stops.clear()
  }
}
