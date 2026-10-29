// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { SessionRecord } from '../../../shared/agent-events'
import { EMPTY_TRANSCRIPT, type TranscriptState } from './acp.reducer'
import { Inspector } from './Inspector'
import { PlanStrip } from './PlanStrip'
import { Sidebar } from './Sidebar'
import { Banner, TopBar } from './TopBar'
import { byRole, cleanup, click, mount } from './testing'

afterEach(cleanup)

const NOW = Date.parse('2026-10-29T12:00:00Z')
const rec = (id: string, over: Partial<SessionRecord> = {}): SessionRecord => ({
  id,
  adapter: 'claude',
  agentSessionId: '',
  project: 'p1',
  cwd: '/Users/x/zero',
  title: `Thread ${id}`,
  model: 'sonnet',
  mode: '',
  status: 'idle',
  bytes: 0,
  created: '2026-10-29T10:00:00Z',
  updated: '2026-10-29T11:55:00Z',
  ...over
})

describe('Sidebar', () => {
  const props = (over: object = {}): Parameters<typeof Sidebar>[0] => ({
    sessions: [
      rec('a', { status: 'running' }),
      rec('b', { project: '' }),
      rec('c', { status: 'waiting' })
    ],
    projects: [{ id: 'p1', name: 'zero', path: '/Users/x/zero' }],
    selected: 'a',
    unread: { b: true },
    onSelect: vi.fn(),
    onNew: vi.fn(),
    onDesktop: vi.fn(),
    onSettings: vi.fn(),
    now: NOW,
    ...over
  })

  it('groups by project name with Other last and hides paths and agents on rows', () => {
    const m = mount(<Sidebar {...props()} />)
    const titles = [...m.container.querySelectorAll('h2')].map((h) => h.textContent)
    expect(titles).toEqual(['zero', 'Other'])
    expect(m.container.textContent).not.toContain('/Users/x/zero')
    expect(m.container.textContent).not.toContain('claude')
    expect(m.container.textContent).toContain('5m')
  })

  it('marks running, waiting and unread rows by accessible state', () => {
    const m = mount(<Sidebar {...props()} />)
    expect(byRole(m.container, 'img').map((e) => e.getAttribute('aria-label'))).toEqual([
      'Running',
      'Waiting for you',
      'Unread'
    ])
  })

  it('selects, starts a thread and switches to Desktop', () => {
    const p = props()
    const m = mount(<Sidebar {...p} />)
    click(byRole(m.container, 'button', /Thread b/)[0])
    expect(p.onSelect).toHaveBeenCalledWith('b')
    click(byRole(m.container, 'button', 'New thread')[0])
    click(byRole(m.container, 'button', 'Desktop')[0])
    expect(p.onNew).toHaveBeenCalled()
    expect(p.onDesktop).toHaveBeenCalled()
    expect(m.container.querySelector('[aria-current="true"]')?.textContent).toContain('Thread a')
  })
})

describe('TopBar and Banner', () => {
  it('shows title and one status line with palette and more buttons', () => {
    const onPalette = vi.fn()
    const m = mount(
      <TopBar title="Fix tests" status="Running · Claude" onPalette={onPalette} onMore={vi.fn()} />
    )
    expect(m.container.textContent).toContain('Fix tests')
    expect(m.container.textContent).toContain('Running · Claude')
    click(byRole(m.container, 'button', 'Command palette')[0])
    expect(onPalette).toHaveBeenCalled()
    expect(byRole(m.container, 'button', 'More')).toHaveLength(1)
  })
  it('offers Retry on the banner', () => {
    const onRetry = vi.fn()
    const m = mount(<Banner message="Daemon unreachable" onRetry={onRetry} />)
    click(byRole(m.container, 'button', 'Retry')[0])
    expect(onRetry).toHaveBeenCalled()
  })
})

describe('PlanStrip', () => {
  const plan = [
    { content: 'Write test', priority: 'high', status: 'completed' },
    { content: 'Fix bug', priority: 'high', status: 'in_progress' },
    { content: 'Ship', priority: 'low', status: 'pending' }
  ]
  it('is hidden without a plan', () => {
    expect(mount(<PlanStrip plan={null} />).container.textContent).toBe('')
  })
  it('summarises progress and lists every entry on click', () => {
    const m = mount(<PlanStrip plan={plan} />)
    expect(m.container.textContent).toContain('Plan 1/3 · ◐ Fix bug')
    expect(m.container.textContent).not.toContain('Ship')
    click(byRole(m.container, 'button')[0])
    expect(m.container.textContent).toContain('Ship')
  })
})

describe('Inspector', () => {
  const transcript: TranscriptState = {
    ...EMPTY_TRANSCRIPT,
    usage: { used: 1200, size: 200000, cost: { amount: 0.05, currency: 'USD' } },
    toolCounts: { read: 3, edit: 1 },
    changes: { '/repo/core/a.go': { added: 2, removed: 1, itemId: 't4' } },
    unknownCount: 2,
    raw: [{ seq: 1, kind: 'agent', time: '2026-10-29T10:00:01Z', size: 42 }]
  }
  it('shows its sections in order, keeps Advanced collapsed and never shows payloads', () => {
    const onJump = vi.fn()
    const m = mount(
      <Inspector session={rec('a')} projectName="zero" transcript={transcript} onJump={onJump} />
    )
    expect([...m.container.querySelectorAll('h2')].map((h) => h.textContent)).toEqual([
      'Session',
      'Context',
      'Tools',
      'Changes'
    ])
    expect(m.container.textContent).toContain('1%')
    expect(m.container.textContent).not.toContain('agent · 10:00:01')
    click(byRole(m.container, 'button', /Advanced/)[0])
    expect(m.container.textContent).toContain('agent · 10:00:01 · 42 B')
    expect(m.container.textContent).toContain('2')
    click(byRole(m.container, 'button', /core\/a.go/)[0])
    expect(onJump).toHaveBeenCalledWith('t4')
  })
})
