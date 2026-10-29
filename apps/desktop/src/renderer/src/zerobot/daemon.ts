import type { AgentPush } from '../../../main/agents-client'
import type { ProjectListItem } from '../../../shared/ipc'
import {
  parseAgentEvent,
  type AdapterState,
  type AgentEvent,
  type SessionRecord
} from '../../../shared/agent-events'

export type AgentCommandOp =
  | 'agent.session.new'
  | 'agent.prompt'
  | 'agent.hold.answer'
  | 'agent.cancel'
  | 'agent.permission.answer'
  | 'agent.config.set'
  | 'agent.session.rename'
  | 'agent.session.delete'
  | 'agent.login'
  | 'agent.adapter.retry'

export type DaemonApi = {
  agents(): Promise<AdapterState[]>
  sessions(q?: {
    project?: string
    limit?: number
    cursor?: string
  }): Promise<{ sessions: SessionRecord[]; cursor: string }>
  events(session: string, after?: number, limit?: number): Promise<AgentEvent[]>
  command(op: AgentCommandOp, body?: Record<string, unknown>): Promise<unknown>
  watchSession(
    session: string,
    after: number,
    onEvent: (e: AgentEvent) => void,
    onClosed: () => void
  ): Promise<() => void>
  watchList(onRecord: (r: SessionRecord) => void, onClosed: () => void): Promise<() => void>
  projects(): Promise<ProjectListItem[]>
}

// Thin typed wrapper over the preload bridge: every call is one IPC op that
// main forwards to the daemon socket. Nothing here can reach anything else.
export function createDaemonApi(zero: Window['zero'] = window.zero): DaemonApi {
  const watch = async (
    payload: { session?: string; after?: number },
    onPush: (m: AgentPush) => void,
    onClosed: () => void
  ): Promise<() => void> => {
    // Pushes can arrive before agents.watch resolves with its id, so listen
    // first and replay what matched once the id is known.
    let id: string | null = null
    let stopped = false
    const early: AgentPush[] = []
    const off = zero.subscribe('agents', (m) => {
      if (id === null) early.push(m)
      else if (m.watch === id) deliver(m)
    })
    const deliver = (m: AgentPush): void => {
      if (stopped) return
      if (m.type === 'closed') {
        stopped = true
        off()
        onClosed()
      } else onPush(m)
    }
    try {
      id = ((await zero.invoke('agents.watch', payload)) as { watch: string }).watch
    } catch (e) {
      off()
      throw e
    }
    early.filter((m) => m.watch === id).forEach(deliver)
    return () => {
      if (stopped) return
      stopped = true
      off()
      void zero.invoke('agents.unwatch', { watch: id }).catch(() => undefined)
    }
  }

  return {
    async agents() {
      return ((await zero.invoke('agents.list')) as { agents: AdapterState[] }).agents
    },
    async sessions(q = {}) {
      const r = (await zero.invoke('agents.sessions', q)) as {
        sessions: SessionRecord[]
        cursor: string
      }
      return { sessions: r.sessions ?? [], cursor: r.cursor ?? '' }
    },
    async events(session, after = 0, limit) {
      const r = (await zero.invoke('agents.events', { session, after, limit })) as {
        events: unknown[]
      }
      return (r.events ?? []).flatMap((e) => {
        const parsed = parseAgentEvent(e)
        return parsed ? [parsed] : []
      })
    },
    command(op, body = {}) {
      return zero.invoke('agents.command', { op, body })
    },
    watchSession(session, after, onEvent, onClosed) {
      return watch(
        { session, after },
        (m) => {
          if (m.type !== 'event') return
          const parsed = parseAgentEvent(m.event)
          if (parsed) onEvent(parsed)
        },
        onClosed
      )
    },
    watchList(onRecord, onClosed) {
      return watch(
        {},
        (m) => {
          if (m.type === 'session') onRecord(m.record)
        },
        onClosed
      )
    },
    async projects() {
      return (await zero.invoke('projects.list')) as ProjectListItem[]
    }
  }
}
