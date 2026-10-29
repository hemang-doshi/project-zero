import { describe, expect, it, vi } from 'vitest'
import type { AdapterState, AgentEvent, SessionRecord } from '../../../shared/agent-events'
import type { DaemonApi } from './daemon'
import { createZeroBotStore } from './useZeroBot'

const rec = (id: string, extra: Partial<SessionRecord> = {}): SessionRecord => ({
  id,
  adapter: 'claude',
  agentSessionId: '',
  project: 'p1',
  cwd: '/repo',
  title: id,
  model: '',
  mode: '',
  status: 'idle',
  bytes: 0,
  created: '2026-10-29T10:00:00Z',
  updated: '2026-10-29T10:00:00Z',
  ...extra
})
const adapter = (status = 'ready', reason = ''): AdapterState => ({
  name: 'claude',
  status,
  reason,
  capabilities: { loadSession: true, image: true, authMethods: [] }
})
const agentEv = (session: string, seq: number, text = 'x'): AgentEvent => ({
  session,
  seq,
  kind: 'agent',
  time: 't',
  data: { messageId: 'm', text }
})

function fakeApi(over: Partial<DaemonApi> = {}): {
  api: DaemonApi
  live: Map<string, (e: AgentEvent) => void>
  stops: string[]
  pushRecord: (r: SessionRecord) => void
  closeList: () => void
} {
  const live = new Map<string, (e: AgentEvent) => void>()
  const stops: string[] = []
  let listCb: (r: SessionRecord) => void = () => {}
  let listClosed: () => void = () => {}
  const api: DaemonApi = {
    agents: async () => [adapter()],
    sessions: async () => ({ sessions: [rec('s1'), rec('s2')], cursor: '' }),
    events: async () => [],
    command: vi.fn(async () => ({})),
    projects: async () => [{ id: 'p1', name: 'zero', path: '/repo' }],
    watchSession: async (id, _after, onEvent) => {
      live.set(id, onEvent)
      return () => stops.push(id)
    },
    watchList: async (onRecord, onClosed) => {
      listCb = onRecord
      listClosed = onClosed
      return () => {}
    },
    ...over
  }
  return {
    api,
    live,
    stops,
    pushRecord: (r: SessionRecord) => listCb(r),
    closeList: () => listClosed()
  }
}
const tick = (): Promise<void> => new Promise((r) => setTimeout(r, 0))

describe('zero bot controller', () => {
  it('loads adapters, sessions and projects', async () => {
    const f = fakeApi()
    const { store, actions } = createZeroBotStore(f.api)
    actions.start()
    await tick()
    expect(store.getState()).toMatchObject({ daemon: 'ok' })
    expect(store.getState().sessions).toHaveLength(2)
    expect(store.getState().projects[0].name).toBe('zero')
  })

  it('reports an unreachable daemon and recovers on the retry timer', async () => {
    let fail = true
    const timers: Array<() => void> = []
    const f = fakeApi({
      agents: async () => {
        if (fail) throw new Error('ECONNREFUSED')
        return [adapter()]
      }
    })
    const { store, actions } = createZeroBotStore(f.api, {
      schedule: (fn) => {
        timers.push(fn)
        return () => {}
      }
    })
    actions.start()
    await tick()
    expect(store.getState().daemon).toBe('unreachable')
    fail = false
    timers.shift()!()
    await tick()
    expect(store.getState().daemon).toBe('ok')
  })

  it('replays stored events then applies live ones and ignores a duplicate seq', async () => {
    const f = fakeApi({ events: async () => [agentEv('s1', 1, 'a'), agentEv('s1', 2, 'b')] })
    const { store, actions } = createZeroBotStore(f.api)
    await actions.select('s1')
    f.live.get('s1')!(agentEv('s1', 2, 'dup'))
    f.live.get('s1')!(agentEv('s1', 3, 'c'))
    const t = store.getState().views['s1'].transcript
    expect(t.items).toMatchObject([{ text: 'abc' }])
    expect(store.getState().views['s1'].loading).toBe(false)
  })

  it('closes the previous watch when another session is selected', async () => {
    const f = fakeApi()
    const { actions } = createZeroBotStore(f.api)
    await actions.select('s1')
    await actions.select('s2')
    expect(f.stops).toEqual(['s1'])
  })

  it('reconnects immediately on demand instead of waiting for the timer', async () => {
    let fail = true
    const f = fakeApi({
      agents: async () => {
        if (fail) throw new Error('ECONNREFUSED')
        return [adapter()]
      }
    })
    const { store, actions } = createZeroBotStore(f.api, { schedule: () => () => {} })
    actions.start()
    await tick()
    expect(store.getState().daemon).toBe('unreachable')
    fail = false
    actions.reconnect()
    await tick()
    expect(store.getState().daemon).toBe('ok')
  })

  it('creates a thread first when sending with none selected', async () => {
    const command = vi.fn(async (op: string) =>
      op === 'agent.session.new' ? { session: 's1' } : { state: 'running' }
    )
    const f = fakeApi({ command: command as DaemonApi['command'] })
    const { store, actions } = createZeroBotStore(f.api)
    actions.start()
    await tick()
    await actions.send('hello')
    expect(command.mock.calls.map((c) => c[0])).toEqual(['agent.session.new', 'agent.prompt'])
    expect(command).toHaveBeenLastCalledWith('agent.prompt', { session: 's1', text: 'hello' })
    expect(store.getState().selected).toBe('s1')
  })

  it('keeps a held prompt and re-sends exactly that text on Send once', async () => {
    const command = vi.fn(async (op: string) =>
      op === 'agent.prompt'
        ? { state: 'held', hold: 'h1', categories: ['api_key'] }
        : { state: 'running' }
    )
    const f = fakeApi({ command: command as DaemonApi['command'] })
    const { store, actions } = createZeroBotStore(f.api)
    actions.start()
    await tick()
    await actions.select('s1')
    await actions.send('key sk-123')
    expect(store.getState().pending['s1']).toMatchObject({ hold: 'h1', text: 'key sk-123' })
    await actions.answerHold('h1', 'send_once')
    expect(command).toHaveBeenLastCalledWith('agent.hold.answer', {
      session: 's1',
      hold: 'h1',
      decision: 'send_once',
      text: 'key sk-123'
    })
    expect(store.getState().pending['s1']).toBeUndefined()
  })

  it('refuses Send once when the held text is gone but still allows Cancel', async () => {
    const command = vi.fn(async () => ({}))
    const f = fakeApi({ command: command as DaemonApi['command'] })
    const { store, actions } = createZeroBotStore(f.api)
    await actions.select('s1')
    await actions.answerHold('h9', 'send_once')
    expect(command).not.toHaveBeenCalled()
    expect(store.getState().notice['s1']).toMatch(/no longer available/)
    await actions.answerHold('h9', 'cancel')
    expect(command).toHaveBeenCalledWith(
      'agent.hold.answer',
      expect.objectContaining({ decision: 'cancel' })
    )
  })

  it('shows one specific reason when the adapter cannot take a prompt', async () => {
    const f = fakeApi({ agents: async () => [adapter('failed', 'not installed')] })
    const { store, actions } = createZeroBotStore(f.api)
    actions.start()
    await tick()
    await actions.select('s1')
    await actions.send('hi')
    expect(f.api.command).not.toHaveBeenCalled()
    expect(store.getState().notice['s1']).toBe('Claude is unavailable — not installed')
  })

  it('surfaces a stale permission answer instead of dropping it', async () => {
    const f = fakeApi({
      command: vi.fn(async () => {
        throw new Error(
          "Error invoking remote method 'zero:invoke': Error: VALIDATION: unknown permission request"
        )
      }) as DaemonApi['command']
    })
    const { store, actions } = createZeroBotStore(f.api)
    await actions.select('s1')
    await actions.answerPermission('r1', 'o1')
    expect(store.getState().notice['s1']).toBe('unknown permission request')
  })

  it('stops with agent.cancel and flags unread for non-selected updates', async () => {
    const f = fakeApi()
    const { store, actions } = createZeroBotStore(f.api)
    actions.start()
    await tick()
    await actions.select('s1')
    await actions.stop()
    expect(f.api.command).toHaveBeenCalledWith('agent.cancel', { session: 's1' })
    f.pushRecord(rec('s2', { updated: '2026-10-29T11:00:00Z' }))
    expect(store.getState().unread['s2']).toBe(true)
    await actions.select('s2')
    expect(store.getState().unread['s2']).toBe(false)
  })
})
