import type { SessionRecord } from '../../../shared/agent-events'

// --- Bass waveform (desk display trace, Task 26) -----------------------------
//
// Ports the desk firmware's narrow bass-trace VISUAL behavior as a fresh SVG
// renderer, per the handoff: samples arrive coarse (the daemon's cockpit
// projection carries one damped level/bass pair per snapshot), the trace
// interpolates between samples with a one-pole damp, and input that is stale,
// paused or disconnected FLATTENS to the baseline instead of freezing the last
// shape. No firmware code is reused.

export type BassSample = { bass: number | null; status: string }

export type BassTrace = { points: number[] }

export const TRACE_WINDOW = 48

// One-pole damping factor: the newest sample moves the last plotted point
// 60% toward its target, smoothing the coarse per-snapshot steps.
const DAMP = 0.6
const FLAT_EPSILON = 1 / 255

export function initBass(): BassTrace {
  return { points: Array<number>(TRACE_WINDOW).fill(0) }
}

export function pushBass(
  prev: BassTrace,
  sample: BassSample,
  live: boolean,
  playing: boolean
): BassTrace {
  if (!live) return initBass()
  const points = prev.points.slice(1)
  const last = points[points.length - 1] ?? 0
  const active = playing && sample.status.toUpperCase() === 'ACTIVE' && sample.bass !== null
  let next: number
  if (!active) {
    next = last * DAMP
  } else {
    const target = (sample.bass as number) / 255
    next = last + DAMP * (target - last)
  }
  if (Math.abs(next) < FLAT_EPSILON) next = 0
  points.push(next)
  return { points }
}

export function bassPolyline(points: number[], width: number, height: number): string {
  const baseline = height - 4
  const amplitude = height - 8
  const count = Math.max(2, points.length)
  return points
    .map((p, i) => {
      const x = 1 + (i * (width - 2)) / (count - 1)
      const y = baseline - p * amplitude
      return `${Math.round(x * 10) / 10},${Math.round(y * 10) / 10}`
    })
    .join(' ')
}

// --- Active agent runs --------------------------------------------------------
//
// Active runs are the daemon's agent sessions that are working or waiting for
// the owner. The daemon is the single source; nothing is inferred from events.

export type AgentRun = {
  id: string
  agent: string
  label: string
  state: 'RUNNING' | 'WAITING'
}

const MAX_RUNS = 8

export function agentRuns(sessions: SessionRecord[]): AgentRun[] {
  return sessions
    .filter((s) => s.status === 'running' || s.status === 'waiting')
    .slice(0, MAX_RUNS)
    .map((s) => ({
      id: s.id,
      agent: s.adapter,
      label: s.title || 'New thread',
      state: s.status === 'waiting' ? ('WAITING' as const) : ('RUNNING' as const)
    }))
}
