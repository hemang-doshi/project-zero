// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest'
import { Transcript, type TranscriptProps } from './Transcript'
import type { TranscriptItem } from './acp.reducer'
import { act, byRole, cleanup, click, key, mount } from './testing'

afterEach(cleanup)

const base = (items: TranscriptItem[], over: Partial<TranscriptProps> = {}): TranscriptProps => ({
  items,
  trimmed: false,
  running: false,
  agentLabel: 'Claude · Sonnet 5.5',
  onPermission: vi.fn(),
  onHold: vi.fn(),
  onHoldEdit: vi.fn(),
  canSendOnce: () => true,
  onRetry: vi.fn(),
  onEdit: vi.fn(),
  ...over
})
const agent = (text: string, id = 'a1'): TranscriptItem => ({
  id,
  type: 'agent',
  messageId: id,
  text,
  seq: 1
})
const options = [
  { id: 'o1', name: 'Allow once', kind: 'allow_once' },
  { id: 'o2', name: 'Always allow', kind: 'allow_always' },
  { id: 'o3', name: 'Reject', kind: 'reject_once' }
]
const permission = (over: object = {}): TranscriptItem =>
  ({
    id: 'p1',
    type: 'permission',
    request: 'r1',
    title: 'Run go test',
    options,
    ...over
  }) as TranscriptItem

describe('Transcript', () => {
  it('shows the user bubble with Edit, and the agent meta line', () => {
    const p = base([
      { id: 'u1', type: 'user', text: 'fix it', attachments: [], seq: 1 },
      agent('done')
    ])
    const m = mount(<Transcript {...p} />)
    expect(m.container.textContent).toContain('fix it')
    expect(m.container.textContent).toContain('Claude · Sonnet 5.5')
    click(byRole(m.container, 'button', 'Edit')[0])
    expect(p.onEdit).toHaveBeenCalledWith('fix it')
  })

  it('renders agent markdown with a copy control on code blocks', () => {
    const m = mount(
      <Transcript {...base([agent('# Title\n\nuse `x`\n\n```go\nfmt.Println()\n```')])} />
    )
    expect(m.container.querySelector('h1')?.textContent).toBe('Title')
    expect(m.container.querySelector('p code')?.textContent).toBe('x')
    expect(byRole(m.container, 'button', 'Copy')).toHaveLength(1)
  })

  it('renders hostile markdown inertly (raw html, javascript: links, remote images)', () => {
    const text =
      '<script>alert(1)</script>\n\n[x](javascript:alert(1))\n\n![pic](https://evil.example/x.png)\n\n[ok](https://example.com)'
    const m = mount(<Transcript {...base([agent(text)])} />)
    expect(m.container.querySelector('script')).toBeNull()
    expect(m.container.querySelector('img')).toBeNull()
    const hrefs = [...m.container.querySelectorAll('a')].map((a) => a.getAttribute('href'))
    expect(hrefs).toEqual(['https://example.com'])
    expect(m.container.querySelector('a')?.getAttribute('rel')).toContain('noopener')
  })

  it('collapses thoughts and tool groups until opened', () => {
    const items: TranscriptItem[] = [
      {
        id: 'h1',
        type: 'thought',
        text: 'secret reasoning',
        seq: 1,
        startedAt: '2026-10-29T10:00:00Z',
        endedAt: '2026-10-29T10:00:05Z'
      },
      {
        id: 'g1',
        type: 'toolGroup',
        entries: [
          { toolCallId: 'a', title: 'Read a.go', kind: 'read', status: 'completed' },
          { toolCallId: 'b', title: 'Read b.go', kind: 'read', status: 'completed' }
        ]
      }
    ]
    const m = mount(<Transcript {...base(items)} />)
    expect(m.container.textContent).not.toContain('secret reasoning')
    click(byRole(m.container, 'button', /Thought for 5s/)[0])
    expect(m.container.textContent).toContain('secret reasoning')
    expect(byRole(m.container, 'button', /Read 2 files/)).toHaveLength(1)
    expect(m.container.textContent).not.toContain('Read a.go')
    click(byRole(m.container, 'button', /Read 2 files/)[0])
    expect(m.container.textContent).toContain('Read a.go')
  })

  it('shows diff counts and exec status exactly once', () => {
    const items: TranscriptItem[] = [
      {
        id: 'd1',
        type: 'diff',
        toolCallId: 't1',
        title: 'Edit',
        path: '/repo/a.go',
        added: 3,
        removed: 1,
        lines: [{ op: 'add', text: 'x := 2' }],
        status: 'completed',
        truncated: false
      },
      {
        id: 'x1',
        type: 'exec',
        toolCallId: 't2',
        command: 'go test ./...',
        output: 'ok',
        exitCode: 0,
        status: 'completed',
        truncated: false
      }
    ]
    const m = mount(<Transcript {...base(items)} />)
    expect(m.container.textContent).toContain('/repo/a.go')
    expect(m.container.textContent).toContain('+3')
    expect(m.container.textContent).toContain('−1')
    expect(m.container.textContent?.match(/exit 0/g)).toHaveLength(1)
  })

  it('answers a permission with its buttons, Enter for the primary option and Esc to reject', () => {
    const p = base([permission()])
    const m = mount(<Transcript {...p} />)
    expect(byRole(m.container, 'button').map((b) => b.textContent)).toEqual([
      'Allow once',
      'Always allow',
      'Reject'
    ])
    key(document.body, 'Enter')
    expect(p.onPermission).toHaveBeenLastCalledWith('r1', 'o1', undefined)
    key(document.body, 'Escape')
    expect(p.onPermission).toHaveBeenLastCalledWith('r1', 'o3', undefined)
    click(byRole(m.container, 'button', 'Always allow')[0])
    expect(p.onPermission).toHaveBeenLastCalledWith('r1', 'o2', 'project')
  })

  it('does not repeat the command in the card when its tool card is right above', () => {
    const exec: TranscriptItem = {
      id: 'x1',
      type: 'exec',
      toolCallId: 't1',
      command: 'go test ./...',
      output: '',
      status: 'pending',
      truncated: false
    }
    const item = permission({
      toolCallId: 't1',
      preview: { kind: 'command', text: 'go test ./...' }
    })
    const m = mount(<Transcript {...base([exec, item])} />)
    expect(m.container.textContent?.match(/go test \.\/\.\.\./g)).toHaveLength(1)
    const alone = mount(<Transcript {...base([item])} />)
    expect(alone.container.textContent).toContain('go test ./...')
  })

  it('does not steal Enter from a text field', () => {
    const p = base([permission()])
    mount(<Transcript {...p} />)
    const input = document.body.appendChild(document.createElement('textarea'))
    key(input, 'Enter')
    expect(p.onPermission).not.toHaveBeenCalled()
    input.remove()
  })

  it('collapses an answered permission to one line', () => {
    const resolved = permission({
      resolved: { option: 'o1', label: 'Allow once', by: 'user', summary: 'Allowed once' }
    })
    const m = mount(<Transcript {...base([resolved])} />)
    expect(byRole(m.container, 'button')).toHaveLength(0)
    expect(m.container.textContent).toContain('allowed once')
  })

  it('offers only Cancel on a hold whose text is gone', () => {
    const hold: TranscriptItem = { id: 'k1', type: 'hold', hold: 'h1', categories: ['api_key'] }
    const gone = mount(<Transcript {...base([hold], { canSendOnce: () => false })} />)
    expect(byRole(gone.container, 'button').map((b) => b.textContent)).toEqual(['Cancel'])
    const p = base([hold])
    const live = mount(<Transcript {...p} />)
    expect(live.container.textContent).toContain('Possible secret in your message')
    click(byRole(live.container, 'button', 'Send once')[0])
    expect(p.onHold).toHaveBeenCalledWith('h1', 'send_once')
  })

  it('shows Jump to latest when scrolled away from the bottom', () => {
    const m = mount(<Transcript {...base([agent('a')])} />)
    const log = byRole(m.container, 'log')[0]
    Object.defineProperty(log, 'scrollHeight', { value: 1000, configurable: true })
    Object.defineProperty(log, 'clientHeight', { value: 400, configurable: true })
    log.scrollTop = 100
    act(() => {
      log.dispatchEvent(new Event('scroll'))
    })
    expect(byRole(m.container, 'button', 'Jump to latest')).toHaveLength(1)
    click(byRole(m.container, 'button', 'Jump to latest')[0])
    expect(byRole(m.container, 'button', 'Jump to latest')).toHaveLength(0)
  })

  it('renders only a window of a very long transcript and marks a trim', () => {
    const items = Array.from({ length: 450 }, (_, i): TranscriptItem => ({
      id: `d${i}`,
      type: 'divider',
      text: `row${i}`
    }))
    const m = mount(<Transcript {...base(items, { trimmed: true })} />)
    expect(m.container.querySelectorAll('.zb-divider-text').length).toBeLessThanOrEqual(201)
    expect(m.container.textContent).toContain('row449')
    expect(m.container.textContent).not.toContain('row0 ')
  })
})
