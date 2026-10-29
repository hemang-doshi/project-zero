import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'
import { AGENT_EVENT_KINDS, parseAgentEvent } from './agent-events'

const fixture = JSON.parse(
  readFileSync(join(__dirname, '../../../../proto/fixtures/agent-events.json'), 'utf8')
) as unknown[]

describe('agent event model', () => {
  it('parses every row of the shared Go fixture, one per kind', () => {
    const parsed = fixture.map(parseAgentEvent)
    expect(parsed.every((e) => e !== null)).toBe(true)
    expect(parsed.map((e) => e!.kind)).toEqual([...AGENT_EVENT_KINDS].sort(order(parsed)))
    expect(new Set(parsed.map((e) => e!.kind))).toEqual(new Set(AGENT_EVENT_KINDS))
  })

  it('rejects malformed envelopes', () => {
    expect(parseAgentEvent({})).toBeNull()
    expect(parseAgentEvent({ session: 's', seq: 'x', kind: 'user', time: 't' })).toBeNull()
    expect(parseAgentEvent(null)).toBeNull()
    expect(parseAgentEvent([])).toBeNull()
  })

  it('turns a kind this build does not know into an unknown event with only its name', () => {
    const e = parseAgentEvent({ session: 's', seq: 3, kind: 'future', time: 't', data: { x: 1 } })
    expect(e).toEqual({
      session: 's',
      seq: 3,
      kind: 'unknown',
      time: 't',
      data: { type: 'future' }
    })
  })
})

function order(parsed: Array<{ kind: string } | null>): (a: string, b: string) => number {
  const rank = new Map(parsed.map((e, i) => [e!.kind, i]))
  return (a, b) => (rank.get(a) ?? 0) - (rank.get(b) ?? 0)
}
