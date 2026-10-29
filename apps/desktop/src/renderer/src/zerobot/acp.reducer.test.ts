import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'
import { parseAgentEvent, type AgentEvent } from '../../../shared/agent-events'
import { EMPTY_TRANSCRIPT, MAX_ITEMS, applyAcpUpdate, type TranscriptState } from './acp.reducer'

let seq = 0
const ev = (kind: string, data: unknown, at = seq + 1): AgentEvent => {
  seq = at
  return parseAgentEvent({
    session: 's1',
    seq: at,
    kind,
    time: `2026-10-29T10:00:${String(at % 60).padStart(2, '0')}Z`,
    data
  })!
}
const run = (events: AgentEvent[], from: TranscriptState = EMPTY_TRANSCRIPT): TranscriptState =>
  events.reduce(applyAcpUpdate, from)
const reset = (): void => {
  seq = 0
}
const tool = (id: string, kind: string, extra: object = {}): AgentEvent =>
  ev('tool', { toolCallId: id, title: `${kind} ${id}`, kind, status: 'completed', ...extra })

function deepFreeze<T>(value: T): T {
  if (typeof value === 'object' && value !== null && !Object.isFrozen(value)) {
    Object.freeze(value)
    Object.values(value).forEach(deepFreeze)
  }
  return value
}

describe('applyAcpUpdate', () => {
  it('shows a user prompt and opens the turn', () => {
    reset()
    const s = run([ev('user', { text: 'fix it' })])
    expect(s.items).toMatchObject([{ type: 'user', text: 'fix it' }])
    expect(s.turnOpen).toBe(true)
  })

  it('joins agent rows with the same messageId and splits on a new id', () => {
    reset()
    const s = run([
      ev('agent', { messageId: 'm1', text: 'Hel' }),
      ev('agent', { messageId: 'm1', text: 'lo ' }),
      ev('agent', { messageId: 'm1', text: 'there' }),
      ev('agent', { messageId: 'm2', text: 'next' })
    ])
    expect(s.items).toMatchObject([
      { type: 'agent', messageId: 'm1', text: 'Hello there' },
      { type: 'agent', messageId: 'm2', text: 'next' }
    ])
  })

  it('appends continued thought and user rows', () => {
    reset()
    const s = run([
      ev('user', { text: 'long ' }),
      ev('user', { text: 'prompt', continued: true }),
      ev('thought', { text: 'think ' }),
      ev('thought', { text: 'more', continued: true })
    ])
    expect(s.items).toMatchObject([
      { type: 'user', text: 'long prompt' },
      { type: 'thought', text: 'think more' }
    ])
  })

  it('groups consecutive read/search tools and breaks the group on other items', () => {
    reset()
    const s = run([
      tool('a', 'read'),
      tool('b', 'search'),
      ev('agent', { messageId: 'm1', text: 'ok' }),
      tool('c', 'read')
    ])
    expect(s.items.map((i) => i.type)).toEqual(['toolGroup', 'agent', 'toolGroup'])
    expect(s.items[0]).toMatchObject({ entries: [{ toolCallId: 'a' }, { toolCallId: 'b' }] })
    expect(s.toolCounts).toEqual({ read: 2, search: 1 })
  })

  it('turns an edit with a diff into a diff card with counts and at most 12 lines', () => {
    reset()
    const oldText = Array.from({ length: 20 }, (_, i) => `old${i}`).join('\n')
    const newText = ['keep', ...Array.from({ length: 20 }, (_, i) => `new${i}`)].join('\n')
    const s = run([
      tool('e1', 'edit', {
        title: 'Edit core/a.go',
        content: [{ type: 'diff', path: '/repo/core/a.go', oldText, newText }]
      })
    ])
    const card = s.items[0]
    expect(card).toMatchObject({ type: 'diff', path: '/repo/core/a.go', added: 21, removed: 20 })
    expect(card.type === 'diff' && card.lines).toHaveLength(12)
    expect(s.changes['/repo/core/a.go']).toMatchObject({ added: 21, removed: 20 })
  })

  it('turns an execute tool into an exec card keeping the last 12 output lines', () => {
    reset()
    const output = Array.from({ length: 30 }, (_, i) => `line${i}`).join('\n')
    const s = run([
      tool('x1', 'execute', {
        title: 'go test ./...',
        content: [{ type: 'terminal', output, exitCode: 1 }]
      })
    ])
    const card = s.items[0]
    expect(card).toMatchObject({ type: 'exec', command: 'go test ./...', exitCode: 1 })
    expect(card.type === 'exec' && card.output.split('\n')).toHaveLength(12)
    expect(card.type === 'exec' && card.output.endsWith('line29')).toBe(true)
  })

  it('renders other tool kinds as a one-line tool and updates it in place, keeping failed', () => {
    reset()
    const s = run([
      ev('tool', { toolCallId: 'o1', title: 'Ask docs', kind: 'other', status: 'in_progress' }),
      ev('tool_update', {
        toolCallId: 'o1',
        status: 'failed',
        content: [{ type: 'text', text: 'boom' }]
      })
    ])
    expect(s.items).toHaveLength(1)
    expect(s.items[0]).toMatchObject({
      type: 'tool',
      title: 'Ask docs',
      status: 'failed',
      text: 'boom'
    })
  })

  it('creates an item for a tool_update whose call was never seen', () => {
    reset()
    const s = run([
      ev('tool_update', { toolCallId: 'ghost', title: 'Late', kind: 'other', status: 'completed' })
    ])
    expect(s.items).toMatchObject([{ type: 'tool', toolCallId: 'ghost', title: 'Late' }])
  })

  it('shows a permission request with the tool preview and collapses it when answered', () => {
    reset()
    const options = [
      { id: 'o1', name: 'Allow once', kind: 'allow_once' },
      { id: 'o3', name: 'Reject once', kind: 'reject_once' }
    ]
    const asked = run([
      tool('x1', 'execute', { title: 'go test ./...', status: 'pending' }),
      ev('permission', { request: 'r1', toolCallId: 'x1', title: 'Run go test', options })
    ])
    expect(asked.items[1]).toMatchObject({
      type: 'permission',
      preview: { kind: 'command', text: 'go test ./...' }
    })
    const answered = run(
      [ev('permission_answer', { request: 'r1', option: 'o1', by: 'grant' })],
      asked
    )
    expect(answered.items[1]).toMatchObject({
      resolved: { option: 'o1', by: 'grant', summary: 'Allowed once' }
    })
    const cancelled = run(
      [ev('permission_answer', { request: 'r1', option: 'cancelled', by: 'user' })],
      asked
    )
    expect(cancelled.items[1]).toMatchObject({ resolved: { summary: 'Cancelled' } })
  })

  it('tracks an Airlock hold and its answer', () => {
    reset()
    const held = run([ev('hold', { hold: 'h1', categories: ['api_key'] })])
    expect(held.items[0]).toMatchObject({ type: 'hold', hold: 'h1', categories: ['api_key'] })
    const done = run([ev('hold_answer', { hold: 'h1', decision: 'cancel' })], held)
    expect(done.items[0]).toMatchObject({ resolved: 'cancel' })
  })

  it('feeds plan, usage, config and info without adding transcript items', () => {
    reset()
    const s = run([
      ev('plan', { entries: [{ content: 'a', priority: 'high', status: 'in_progress' }] }),
      ev('usage', { used: 5, size: 100 }),
      ev('config', {
        options: [{ id: 'model', name: 'Model', category: 'model', currentValue: 'a', values: [] }]
      }),
      ev('info', { title: 'Fix tests', commands: [{ name: 'compact' }] })
    ])
    expect(s.items).toEqual([])
    expect(s.plan).toHaveLength(1)
    expect(s.usage).toEqual({ used: 5, size: 100 })
    expect(s.options[0].id).toBe('model')
    expect(s.title).toBe('Fix tests')
    expect(s.commands[0].name).toBe('compact')
  })

  it('renders dividers, closes the turn and stamps the open thought', () => {
    reset()
    const s = run([
      ev('user', { text: 'go' }),
      ev('thought', { text: 'hm' }),
      ev('divider', { text: 'Agent context restarted' }),
      ev('turn_end', { stopReason: 'end_turn', durationMs: 5 })
    ])
    expect(s.items.map((i) => i.type)).toEqual(['user', 'thought', 'divider'])
    expect(s.items[1]).toMatchObject({ endedAt: expect.any(String) })
    expect(s.turnOpen).toBe(false)
  })

  it('counts unknown updates and never adds an item', () => {
    reset()
    const s = run([ev('unknown', { type: 'future_update' }), ev('weird_kind', { x: 1 })])
    expect(s.items).toEqual([])
    expect(s.unknownCount).toBe(2)
  })

  it('ignores duplicate and older sequence numbers', () => {
    reset()
    const first = ev('agent', { messageId: 'm1', text: 'a' }, 5)
    const s = run([first, first, ev('agent', { messageId: 'm1', text: 'b' }, 3)])
    expect(s.items).toMatchObject([{ text: 'a' }])
    expect(s.lastSeq).toBe(5)
  })

  it('caps the transcript at 400 items and flags the trim', () => {
    reset()
    const s = run(Array.from({ length: 450 }, (_, i) => ev('divider', { text: `d${i}` })))
    expect(s.items).toHaveLength(MAX_ITEMS)
    expect(s.trimmed).toBe(true)
    expect(s.items[0]).toMatchObject({ text: 'd50' })
  })

  it('keeps only metadata in the raw event list, capped at 200', () => {
    reset()
    const s = run(
      Array.from({ length: 250 }, () => ev('agent', { messageId: 'm', text: 'secret-token' }))
    )
    expect(s.raw).toHaveLength(200)
    expect(JSON.stringify(s.raw)).not.toContain('secret-token')
    expect(s.raw[0]).toEqual({
      seq: 51,
      kind: 'agent',
      time: expect.any(String),
      size: expect.any(Number)
    })
  })

  it('never mutates its input', () => {
    reset()
    const frozen = deepFreeze(run([ev('user', { text: 'x' }), tool('a', 'read')]))
    expect(() =>
      run(
        [
          ev('agent', { messageId: 'm', text: 'y' }),
          tool('b', 'read'),
          ev('tool_update', { toolCallId: 'a', status: 'failed' }),
          ev('turn_end', { stopReason: 'end_turn', durationMs: 1 })
        ],
        frozen
      )
    ).not.toThrow()
  })

  it('applies the whole shared Go fixture without throwing', () => {
    const fixture = JSON.parse(
      readFileSync(join(__dirname, '../../../../../../proto/fixtures/agent-events.json'), 'utf8')
    ) as unknown[]
    const s = run(fixture.map((r) => parseAgentEvent(r)!))
    expect(s.lastSeq).toBe(16)
    expect(s.unknownCount).toBe(1)
    expect(s.items.some((i) => i.type === 'permission')).toBe(true)
  })
})
