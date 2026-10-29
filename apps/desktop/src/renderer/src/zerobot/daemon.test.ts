import { describe, expect, it, vi } from 'vitest'
import type { AgentPush } from '../../../main/agents-client'
import { createDaemonApi } from './daemon'

function fakeZero(handlers: Record<string, (payload: unknown) => unknown> = {}): {
  zero: Window['zero']
  invoke: ReturnType<typeof vi.fn>
  listeners: Set<(m: AgentPush) => void>
  push: (m: AgentPush) => void
} {
  const listeners = new Set<(m: AgentPush) => void>()
  const invoke = vi.fn(async (op: string, payload?: unknown) => {
    const h = handlers[op]
    if (!h) throw new Error(`unhandled ${op}`)
    return h(payload)
  })
  const zero = {
    invoke,
    subscribe: (_channel: string, cb: (m: AgentPush) => void) => {
      listeners.add(cb)
      return () => listeners.delete(cb)
    }
  } as unknown as Window['zero']
  return { zero, invoke, listeners, push: (m: AgentPush) => [...listeners].forEach((l) => l(m)) }
}

const rawEvent = (seq: number): object => ({
  session: 's1',
  seq,
  kind: 'agent',
  time: 't',
  data: { messageId: 'm', text: 'x' }
})

describe('createDaemonApi', () => {
  it('unwraps lists and sends commands as op + body', async () => {
    const f = fakeZero({
      'agents.list': () => ({ agents: [{ name: 'claude' }] }),
      'agents.sessions': () => ({ sessions: [{ id: 's1' }], cursor: '' }),
      'agents.command': () => ({ state: 'running' })
    })
    const api = createDaemonApi(f.zero)
    expect(await api.agents()).toEqual([{ name: 'claude' }])
    expect((await api.sessions()).sessions).toHaveLength(1)
    await api.command('agent.prompt', { session: 's1', text: 'hi' })
    expect(f.invoke).toHaveBeenLastCalledWith('agents.command', {
      op: 'agent.prompt',
      body: { session: 's1', text: 'hi' }
    })
  })

  it('forwards only matching watch pushes, drops malformed events, and unwatches on stop', async () => {
    const f = fakeZero({
      'agents.watch': () => ({ watch: 'w1' }),
      'agents.unwatch': () => ({ stopped: true })
    })
    const got: number[] = []
    const stop = await createDaemonApi(f.zero).watchSession(
      's1',
      0,
      (e) => got.push(e.seq),
      () => {}
    )
    f.push({ type: 'event', watch: 'w1', event: rawEvent(1) as never })
    f.push({ type: 'event', watch: 'other', event: rawEvent(2) as never })
    f.push({ type: 'event', watch: 'w1', event: { seq: 'bad' } as never })
    expect(got).toEqual([1])
    stop()
    expect(f.invoke).toHaveBeenLastCalledWith('agents.unwatch', { watch: 'w1' })
    expect(f.listeners.size).toBe(0)
  })

  it('replays a push that arrives before agents.watch resolves', async () => {
    let release: (v: { watch: string }) => void = () => {}
    const f = fakeZero({ 'agents.watch': () => new Promise((r) => (release = r)) })
    const got: number[] = []
    const pending = createDaemonApi(f.zero).watchSession(
      's1',
      0,
      (e) => got.push(e.seq),
      () => {}
    )
    await Promise.resolve()
    f.push({ type: 'event', watch: 'w9', event: rawEvent(7) as never })
    release({ watch: 'w9' })
    await pending
    expect(got).toEqual([7])
  })

  it('reports a closed stream once', async () => {
    const f = fakeZero({ 'agents.watch': () => ({ watch: 'w1' }) })
    const closed = vi.fn()
    await createDaemonApi(f.zero).watchList(() => {}, closed)
    f.push({ type: 'closed', watch: 'w1', status: 404 })
    f.push({ type: 'closed', watch: 'w1', status: 404 })
    expect(closed).toHaveBeenCalledTimes(1)
  })
})
