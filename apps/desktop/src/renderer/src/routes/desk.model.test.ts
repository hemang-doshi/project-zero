import { describe, expect, it } from 'vitest'
import { agentRuns, bassPolyline, initBass, pushBass, TRACE_WINDOW } from './desk.model'
import type { SessionRecord } from '../../../shared/agent-events'

const session = (id: string, status: string, title = `Thread ${id}`): SessionRecord => ({
  id,
  adapter: 'claude',
  agentSessionId: '',
  project: 'p1',
  cwd: '/repo',
  title,
  model: '',
  mode: '',
  status,
  bytes: 0,
  created: '2026-10-29T10:00:00Z',
  updated: '2026-10-29T10:00:00Z'
})

describe('pushBass', () => {
  it('starts as a flat zero window', () => {
    const trace = initBass()
    expect(trace.points).toHaveLength(TRACE_WINDOW)
    expect(trace.points.every((p) => p === 0)).toBe(true)
  })

  it('damps each new live sample toward the target (visual interpolation)', () => {
    let trace = initBass()
    trace = pushBass(trace, { bass: 255, status: 'ACTIVE' }, true, true)
    const damped = trace.points[trace.points.length - 1]
    expect(damped).toBeGreaterThan(0)
    expect(damped).toBeLessThan(1)
    trace = pushBass(trace, { bass: 255, status: 'ACTIVE' }, true, true)
    expect(trace.points[trace.points.length - 1]).toBeGreaterThan(damped)
    expect(trace.points[trace.points.length - 1]).toBeLessThan(1)
  })

  it('flattens toward zero while playback is paused', () => {
    let trace = initBass()
    for (let i = 0; i < 20; i++) {
      trace = pushBass(trace, { bass: 255, status: 'ACTIVE' }, true, true)
    }
    trace = pushBass(trace, { bass: 255, status: 'ACTIVE' }, true, false)
    expect(trace.points[trace.points.length - 1]).toBeLessThan(
      trace.points[trace.points.length - 2]
    )
  })

  it('appends the decayed value when the daemon reports paused/unavailable capture', () => {
    let trace = initBass()
    for (let i = 0; i < 20; i++) {
      trace = pushBass(trace, { bass: 255, status: 'ACTIVE' }, true, true)
    }
    for (let i = 0; i < 60; i++) {
      trace = pushBass(trace, { bass: 255, status: 'PAUSED' }, true, true)
    }
    expect(trace.points.every((p) => p === 0)).toBe(true)
  })

  it('flattens the whole window when the runtime connection is not live', () => {
    let trace = initBass()
    for (let i = 0; i < 10; i++) {
      trace = pushBass(trace, { bass: 255, status: 'ACTIVE' }, true, true)
    }
    expect(trace.points.some((p) => p > 0)).toBe(true)
    trace = pushBass(trace, { bass: 255, status: 'ACTIVE' }, false, true)
    expect(trace.points.every((p) => p === 0)).toBe(true)
  })

  it('rolls the window (keeps the newest TRACE_WINDOW samples)', () => {
    let trace = initBass()
    for (let i = 0; i < TRACE_WINDOW + 30; i++) {
      trace = pushBass(trace, { bass: i % 256, status: 'ACTIVE' }, true, true)
    }
    expect(trace.points).toHaveLength(TRACE_WINDOW)
    const last = trace.points[trace.points.length - 1]
    const prev = trace.points[trace.points.length - 2]
    expect(last).not.toBe(prev)
  })
})

describe('bassPolyline', () => {
  it('maps the damped window to an SVG trace with the newest sample right-most', () => {
    const trace = initBass()
    let next = trace
    for (let i = 0; i < 8; i++) {
      next = pushBass(next, { bass: 255, status: 'ACTIVE' }, true, true)
    }
    const points = bassPolyline(next.points, 220, 44)
    const coords = points.split(' ')
    expect(coords).toHaveLength(TRACE_WINDOW)
    const first = coords[0].split(',').map(Number)
    const last = coords[coords.length - 1].split(',').map(Number)
    expect(first[0]).toBe(1)
    expect(last[0]).toBe(219)
    // flat trace sits on the baseline; a live trace rises above it
    const flat = bassPolyline(trace.points, 220, 44)
    expect(flat.split(' ')[0]).toBe('1,40')
    expect(last[1]).toBeLessThan(40)
  })
})

describe('agentRuns', () => {
  it('lists running and waiting sessions only, labelled by title', () => {
    const runs = agentRuns([
      session('a', 'running', 'Fix tests'),
      session('b', 'idle'),
      session('c', 'waiting'),
      session('d', 'failed'),
      session('e', 'interrupted')
    ])
    expect(runs).toEqual([
      { id: 'a', agent: 'claude', label: 'Fix tests', state: 'RUNNING' },
      { id: 'c', agent: 'claude', label: 'Thread c', state: 'WAITING' }
    ])
  })

  it('names an untitled session and bounds the list to eight', () => {
    expect(agentRuns([session('a', 'running', '')])[0].label).toBe('New thread')
    const many = Array.from({ length: 12 }, (_, i) => session(`s${i}`, 'running'))
    expect(agentRuns(many)).toHaveLength(8)
  })

  it('shows nothing when no session is active', () => {
    expect(agentRuns([])).toEqual([])
  })
})
