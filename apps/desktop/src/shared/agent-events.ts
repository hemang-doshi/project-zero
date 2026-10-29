// Wire types for the daemon agent layer (Go: core/agents/event.go). The shared
// fixture proto/fixtures/agent-events.json holds one example of every kind and
// is parsed by both languages' tests, so the two sides cannot drift.

export const AGENT_EVENT_KINDS = [
  'user',
  'agent',
  'thought',
  'tool',
  'tool_update',
  'plan',
  'usage',
  'info',
  'config',
  'permission',
  'permission_answer',
  'hold',
  'hold_answer',
  'turn_end',
  'divider',
  'unknown'
] as const
export type AgentEventKind = (typeof AGENT_EVENT_KINDS)[number]

export type Attachment = { type: string; uri?: string; mimeType?: string; name?: string }
export type Location = { path: string; line?: number }
export type ToolContent =
  | { type: 'text'; text: string }
  | { type: 'diff'; path: string; oldText?: string; newText?: string }
  | { type: 'terminal'; output: string; exitCode?: number }
export type ToolData = {
  toolCallId: string
  title?: string
  kind?: string
  status?: string
  locations?: Location[]
  content?: ToolContent[]
  truncated?: boolean
}
export type PlanEntry = { content: string; priority: string; status: string }
export type PermissionOption = { id: string; name: string; kind: string }
export type ConfigOption = {
  id: string
  name: string
  category?: string
  currentValue: string
  values: { value: string; name: string }[]
}
export type AgentCommand = { name: string; description?: string; hint?: string }
export type Usage = { used: number; size: number; cost?: { amount: number; currency: string } }

type Base = { session: string; seq: number; time: string }
export type AgentEvent = Base &
  (
    | { kind: 'user'; data: { text: string; attachments?: Attachment[]; continued?: boolean } }
    | { kind: 'agent'; data: { messageId: string; text: string } }
    | { kind: 'thought'; data: { text: string; continued?: boolean } }
    | { kind: 'tool'; data: ToolData }
    | { kind: 'tool_update'; data: ToolData }
    | { kind: 'plan'; data: { entries: PlanEntry[] } }
    | {
        kind: 'permission'
        data: { request: string; toolCallId?: string; title?: string; options: PermissionOption[] }
      }
    | {
        kind: 'permission_answer'
        data: { request: string; option: string; by: string; grantId?: string }
      }
    | { kind: 'hold'; data: { hold: string; categories: string[] } }
    | { kind: 'hold_answer'; data: { hold: string; decision: string } }
    | { kind: 'usage'; data: Usage }
    | { kind: 'config'; data: { options: ConfigOption[] } }
    | { kind: 'info'; data: { title?: string; commands?: AgentCommand[] } }
    | { kind: 'divider'; data: { text: string; beforeSeq?: number } }
    | { kind: 'turn_end'; data: { stopReason: string; durationMs: number } }
    | { kind: 'unknown'; data: { type: string } }
  )

export type SessionRecord = {
  id: string
  adapter: string
  agentSessionId: string
  project: string
  cwd: string
  title: string
  model: string
  mode: string
  status: string
  bytes: number
  created: string
  updated: string
}

export type AdapterState = {
  name: string
  status: string
  reason: string
  capabilities: {
    loadSession: boolean
    image: boolean
    authMethods: Array<{ id: string; type: string }> // type: agent, terminal or env_var
  }
}

const isRecord = (v: unknown): v is Record<string, unknown> =>
  typeof v === 'object' && v !== null && !Array.isArray(v)

// Returns null for a malformed envelope. A kind this build does not know
// becomes an `unknown` event that keeps only the kind name, never a payload.
export function parseAgentEvent(value: unknown): AgentEvent | null {
  if (!isRecord(value)) return null
  const { session, seq, kind, time, data } = value
  if (
    typeof session !== 'string' ||
    typeof seq !== 'number' ||
    !Number.isInteger(seq) ||
    typeof kind !== 'string' ||
    typeof time !== 'string'
  )
    return null
  if (!(AGENT_EVENT_KINDS as readonly string[]).includes(kind)) {
    return { session, seq, time, kind: 'unknown', data: { type: kind } }
  }
  return { session, seq, time, kind, data: isRecord(data) ? data : {} } as AgentEvent
}
