import { afterEach, describe, expect, it } from 'vitest'
import * as fs from 'node:fs'
import * as http from 'node:http'
import * as os from 'node:os'
import * as path from 'node:path'
import {
  AGENT_EVENT_KINDS,
  agentCommand,
  commandTimeoutMs,
  listAgents,
  AgentWatches,
  streamSession,
  type AgentEvent
} from './agents-client'

type Handler = http.RequestListener
const servers: http.Server[] = []
const dirs: string[] = []

async function fake(handler: Handler): Promise<string> {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'zero-agents-'))
  dirs.push(dir)
  const sock = path.join(dir, 's.sock')
  const server = http.createServer(handler)
  servers.push(server)
  await new Promise<void>((resolve) => server.listen(sock, resolve))
  return sock
}

afterEach(async () => {
  for (const s of servers.splice(0)) {
    s.closeAllConnections()
    await new Promise((r) => s.close(r))
  }
  for (const d of dirs.splice(0)) fs.rmSync(d, { recursive: true, force: true })
})

const ev = (seq: number): AgentEvent => ({
  session: 's1',
  seq,
  kind: 'agent',
  time: '2026-10-29T10:00:00Z',
  data: { messageId: 'm', text: `m${seq}` }
})
const frame = (e: AgentEvent): string => `event: agent\ndata: ${JSON.stringify(e)}\n\n`

describe('agents-client', () => {
  it('streamSession resumes after disconnect from last seq', async () => {
    const afters: string[] = []
    const sock = await fake((req, res) => {
      const after = new URL(req.url ?? '', 'http://x').searchParams.get('after') ?? ''
      afters.push(after)
      res.writeHead(200, { 'Content-Type': 'text/event-stream' })
      if (afters.length === 1) {
        res.write(': hello\n\n' + frame(ev(1)) + frame(ev(2)))
        setTimeout(() => res.destroy(), 20) // dropped connection
      } else {
        res.write(frame(ev(2)) + frame(ev(3))) // replayed seq 2 must be deduped
      }
    })
    const got: number[] = []
    const stop = streamSession(sock, 's1', 0, (e) => got.push(e.seq), {
      minDelayMs: 10,
      maxDelayMs: 40
    })
    await vi_waitFor(() => got.length === 3)
    stop()
    expect(got).toEqual([1, 2, 3])
    expect(afters.slice(0, 2)).toEqual(['0', '2'])
  })

  it('stops reconnecting after cancel', async () => {
    let hits = 0
    const sock = await fake((_req, res) => {
      hits++
      res.writeHead(200, { 'Content-Type': 'text/event-stream' })
      res.end()
    })
    const stop = streamSession(sock, 's1', 0, () => {}, { minDelayMs: 5, maxDelayMs: 10 })
    await vi_waitFor(() => hits >= 2)
    stop()
    const seen = hits
    await new Promise((r) => setTimeout(r, 60))
    expect(hits).toBeLessThanOrEqual(seen + 1)
  })

  it('permanent 4xx pushes closed and frees the watch', async () => {
    const sock = await fake((_req, res) => {
      res.writeHead(400, { 'Content-Type': 'application/json' })
      res.end(JSON.stringify({ error: 'VALIDATION: unknown session' }))
    })
    const pushed: unknown[] = []
    const watches = new AgentWatches(sock)
    watches.setSink((m) => pushed.push(m))
    const watch = watches.watch('gone', 0)
    await vi_waitFor(() => pushed.length === 1)
    expect(pushed[0]).toEqual({ type: 'closed', watch, status: 400 })
    expect(watches.unwatch(watch)).toBe(false) // entry already freed
  })

  it('accepts a maximal 64 KiB event row', async () => {
    const big: AgentEvent = {
      ...ev(1),
      kind: 'agent',
      data: { messageId: 'm', text: 'x'.repeat(65_536) }
    }
    const sock = await fake((_req, res) => {
      res.writeHead(200, { 'Content-Type': 'text/event-stream' })
      res.write(frame(big))
    })
    const got: number[] = []
    const stop = streamSession(sock, 's1', 0, (e) => got.push(e.seq), { minDelayMs: 10 })
    await vi_waitFor(() => got.length === 1)
    stop()
  })

  it('repeated parse failure closes instead of looping', async () => {
    let hits = 0
    const sock = await fake((_req, res) => {
      hits++
      res.writeHead(200, { 'Content-Type': 'text/event-stream' })
      res.write(`event: agent\ndata: ${'x'.repeat(2 * 1024 * 1024)}\n\n`)
    })
    const closed: Array<number | string> = []
    const stop = streamSession(
      sock,
      's1',
      0,
      () => {},
      { minDelayMs: 5, maxDelayMs: 10 },
      (s) => closed.push(s)
    )
    await vi_waitFor(() => closed.length === 1)
    await new Promise((r) => setTimeout(r, 60))
    stop()
    expect(closed).toEqual(['frame-too-large'])
    expect(hits).toBe(3)
  })

  it('does not advance the resume point when onEvent throws', async () => {
    const afters: string[] = []
    const sock = await fake((req, res) => {
      afters.push(new URL(req.url ?? '', 'http://x').searchParams.get('after') ?? '')
      res.writeHead(200, { 'Content-Type': 'text/event-stream' })
      res.write(frame(ev(1)))
    })
    let calls = 0
    const stop = streamSession(
      sock,
      's1',
      0,
      () => {
        if (++calls === 1) throw new Error('boom')
      },
      { minDelayMs: 5, maxDelayMs: 10 }
    )
    await vi_waitFor(() => calls >= 2)
    stop()
    expect(afters.slice(0, 2)).toEqual(['0', '0'])
  })

  it('fixture kinds match AgentEventKind', () => {
    const file = path.resolve(__dirname, '../../../../proto/fixtures/agent-events.json')
    const rows = JSON.parse(fs.readFileSync(file, 'utf8')) as Array<{ kind: string }>
    const kinds = [...new Set(rows.map((r) => r.kind))].sort()
    expect(kinds).toEqual([...AGENT_EVENT_KINDS].sort())
    expect(AGENT_EVENT_KINDS).toHaveLength(16)
  })

  it('agentCommand surfaces daemon error text', async () => {
    const sock = await fake((req, res) => {
      req.resume()
      res.writeHead(400, { 'Content-Type': 'application/json' })
      res.end(JSON.stringify({ error: 'VALIDATION: unknown session' }))
    })
    await expect(agentCommand(sock, 'agent.prompt', { session: 'nope' })).rejects.toThrow(
      'VALIDATION: unknown session'
    )
  })

  it('agentCommand posts id/op/body and rejects ops outside the allowlist locally', async () => {
    let seen: unknown
    const sock = await fake((req, res) => {
      let b = ''
      req.on('data', (c) => (b += c))
      req.on('end', () => {
        seen = JSON.parse(b)
        res.writeHead(200, { 'Content-Type': 'application/json' })
        res.end(JSON.stringify({ version: '0.1', id: 'c1', status: 'SUCCEEDED', data: {} }))
      })
    })
    await agentCommand(sock, 'agent.cancel', { session: 's1' }, 'c1')
    expect(seen).toEqual({ id: 'c1', op: 'agent.cancel', body: { session: 's1' } })
    await expect(agentCommand(sock, 'cockpit.reset', {})).rejects.toThrow('unknown op')
  })

  it('agentCommand allows agent.adapter.retry', async () => {
    let seen: unknown
    const sock = await fake((req, res) => {
      let b = ''
      req.on('data', (c) => (b += c))
      req.on('end', () => {
        seen = JSON.parse(b)
        res.writeHead(200, { 'Content-Type': 'application/json' })
        res.end(JSON.stringify({ version: '0.1', id: 'r1', status: 'SUCCEEDED', data: {} }))
      })
    })
    await agentCommand(sock, 'agent.adapter.retry', { adapter: 'claude' }, 'r1')
    expect(seen).toEqual({ id: 'r1', op: 'agent.adapter.retry', body: { adapter: 'claude' } })
  })

  it('command timeouts cover the daemon write deadlines', () => {
    expect(commandTimeoutMs('agent.prompt')).toBeGreaterThan(2 * 60_000)
    expect(commandTimeoutMs('agent.login')).toBeGreaterThan(10 * 60_000)
  })

  it('listAgents unwraps the agents key', async () => {
    const sock = await fake((_req, res) => {
      res.writeHead(200, { 'Content-Type': 'application/json' })
      res.end(JSON.stringify({ version: '0.1', agents: [{ name: 'opencode', status: 'ready' }] }))
    })
    expect(await listAgents(sock)).toEqual([{ name: 'opencode', status: 'ready' }])
  })
})

async function vi_waitFor(cond: () => boolean, ms = 3000): Promise<void> {
  const end = Date.now() + ms
  while (!cond()) {
    if (Date.now() > end) throw new Error('timeout waiting for condition')
    await new Promise((r) => setTimeout(r, 5))
  }
}
