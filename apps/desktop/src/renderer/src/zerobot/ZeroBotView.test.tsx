// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { AgentEvent, SessionRecord } from '../../../shared/agent-events'
import type { DaemonApi } from './daemon'
import { createZeroBotStore } from './useZeroBot'
import { ZeroBotView } from './ZeroBotView'
import { act, byRole, cleanup, click, key, mount } from './testing'

const rec = (id: string, over: Partial<SessionRecord> = {}): SessionRecord => ({
  id,
  adapter: 'claude',
  agentSessionId: '',
  project: 'p1',
  cwd: '/repo',
  title: `Thread ${id}`,
  model: '',
  mode: '',
  status: 'idle',
  bytes: 0,
  created: '2026-10-29T10:00:00Z',
  updated: '2026-10-29T10:00:00Z',
  ...over
})
const ev = (seq: number, kind: string, data: object): AgentEvent =>
  ({ session: 's1', seq, kind, time: '2026-10-29T10:00:00Z', data }) as AgentEvent

const history: AgentEvent[] = [
  ev(1, 'user', { text: 'run the tests' }),
  ev(2, 'tool', { toolCallId: 't1', title: 'go test ./...', kind: 'execute', status: 'pending' }),
  ev(3, 'permission', {
    request: 'r1',
    toolCallId: 't1',
    title: 'Run go test',
    options: [
      { id: 'o1', name: 'Allow once', kind: 'allow_once' },
      { id: 'o3', name: 'Reject', kind: 'reject_once' }
    ]
  }),
  ev(4, 'plan', { entries: [{ content: 'Run tests', priority: 'high', status: 'in_progress' }] })
]

function setup(over: Partial<DaemonApi> = {}): {
  command: ReturnType<typeof vi.fn>
  view: () => React.JSX.Element
} {
  const command = vi.fn(async () => ({}))
  const api: DaemonApi = {
    agents: async () => [
      {
        name: 'claude',
        status: 'ready',
        reason: '',
        capabilities: { loadSession: true, image: true, authMethods: [] }
      }
    ],
    sessions: async () => ({ sessions: [rec('s1', { status: 'waiting' })], cursor: '' }),
    events: async () => history,
    command: command as DaemonApi['command'],
    projects: async () => [{ id: 'p1', name: 'zero', path: '/repo' }],
    watchSession: async () => () => {},
    watchList: async () => () => {},
    ...over
  }
  const controller = createZeroBotStore(api, { schedule: () => () => {} })
  return { command, view: () => <ZeroBotView onDesktop={vi.fn()} controller={controller} /> }
}
const settle = async (): Promise<void> => {
  await act(async () => {
    await new Promise((r) => setTimeout(r, 0))
  })
}

beforeEach(() => {
  ;(window as unknown as { zero: unknown }).zero = {
    invoke: async () => null,
    subscribe: () => () => undefined
  }
})
afterEach(cleanup)

describe('ZeroBotView', () => {
  it('lists threads, opens one, and answers a permission through the daemon', async () => {
    const { command, view } = setup()
    const V = view()
    const m = mount(V)
    await settle()
    expect(m.container.textContent).toContain('Thread s1')
    expect(m.container.textContent).toContain('zero')
    click(byRole(m.container, 'button', /Thread s1/)[0])
    await settle()
    expect(m.container.textContent).toContain('run the tests')
    expect(m.container.textContent).toContain('Plan 0/1 · ◐ Run tests')
    click(byRole(m.container, 'button', 'Allow once')[0])
    expect(command).toHaveBeenCalledWith('agent.permission.answer', {
      session: 's1',
      request: 'r1',
      option: 'o1'
    })
  })

  it('toggles the inspector with ⌘I and opens the palette with ⌘K', async () => {
    const m = mount(setup().view())
    await settle()
    expect(m.container.querySelector('[aria-label="Inspector"]')).toBeNull()
    key(window, 'i', { metaKey: true, code: 'KeyI' })
    expect(m.container.querySelector('[aria-label="Inspector"]')).not.toBeNull()
    key(window, 'i', { metaKey: true, code: 'KeyI' })
    expect(m.container.querySelector('[aria-label="Inspector"]')).toBeNull()
    key(window, 'k', { metaKey: true, code: 'KeyK' })
    expect(byRole(m.container, 'dialog', 'Command palette')).toHaveLength(1)
    key(byRole(m.container, 'dialog')[0], 'Escape')
    expect(byRole(m.container, 'dialog')).toHaveLength(0)
  })

  it('shows one banner and a disabled composer when the daemon is unreachable', async () => {
    const m = mount(
      setup({
        agents: async () => {
          throw new Error('ECONNREFUSED')
        }
      }).view()
    )
    await settle()
    expect(byRole(m.container, 'alert').map((a) => a.textContent)).toContain(
      "Can't reach the Zero daemon" + 'Retry'
    )
    expect((byRole(m.container, 'textbox', 'Message')[0] as HTMLTextAreaElement).disabled).toBe(
      true
    )
    expect(m.container.querySelectorAll('.zb-banner')).toHaveLength(1)
  })

  it('offers project chips on the empty state and starts a thread in that project', async () => {
    const { command, view } = setup({ sessions: async () => ({ sessions: [], cursor: '' }) })
    const m = mount(view())
    await settle()
    expect(m.container.textContent).toContain('What should we work on?')
    command.mockResolvedValueOnce({ session: 's9' })
    click(byRole(m.container, 'button', 'zero')[0])
    await settle()
    expect(command).toHaveBeenCalledWith('agent.session.new', { project: 'p1' })
  })

  it('has no Codex, OpenCode or bridge wording anywhere on screen', async () => {
    const m = mount(setup().view())
    await settle()
    expect(m.container.textContent).not.toMatch(/codex|opencode|bridge/i)
  })
})
