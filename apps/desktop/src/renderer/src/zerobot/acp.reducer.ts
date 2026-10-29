import type {
  AgentCommand,
  AgentEvent,
  Attachment,
  ConfigOption,
  PermissionOption,
  PlanEntry,
  ToolData,
  Usage
} from '../../../shared/agent-events'

export const MAX_ITEMS = 400
const MAX_RAW = 200
const MAX_TOOLS = 1024
const PREVIEW_LINES = 12
const GROUP_KINDS = new Set(['read', 'search', 'fetch', 'think'])
const DIFF_KINDS = new Set(['edit', 'delete', 'move'])

export type DiffLine = { op: 'add' | 'del'; text: string }
export type ToolEntry = { toolCallId: string; title: string; kind: string; status: string }
export type PermissionResolution = { option: string; label: string; by: string; summary: string }

export type TranscriptItem =
  | { id: string; type: 'user'; text: string; attachments: Attachment[]; seq: number }
  | { id: string; type: 'agent'; messageId: string; text: string; seq: number }
  | {
      id: string
      type: 'thought'
      text: string
      seq: number
      startedAt: string
      endedAt?: string
    }
  | { id: string; type: 'toolGroup'; entries: ToolEntry[] }
  | {
      id: string
      type: 'diff'
      toolCallId: string
      title: string
      path: string
      added: number
      removed: number
      lines: DiffLine[]
      status: string
      truncated: boolean
    }
  | {
      id: string
      type: 'exec'
      toolCallId: string
      command: string
      output: string
      exitCode?: number
      status: string
      truncated: boolean
    }
  | { id: string; type: 'tool'; toolCallId: string; title: string; status: string; text: string }
  | {
      id: string
      type: 'permission'
      request: string
      toolCallId?: string
      title: string
      options: PermissionOption[]
      preview?: { kind: 'command' | 'diff'; text: string }
      resolved?: PermissionResolution
    }
  | {
      id: string
      type: 'hold'
      hold: string
      categories: string[]
      resolved?: 'send_once' | 'cancel'
    }
  | { id: string; type: 'divider'; text: string }

export type TranscriptState = {
  items: TranscriptItem[]
  lastSeq: number
  trimmed: boolean
  plan: PlanEntry[] | null
  usage: Usage | null
  options: ConfigOption[]
  commands: AgentCommand[]
  title: string | null
  turnOpen: boolean
  turnStartedAt: string | null
  unknownCount: number
  changes: Record<string, { added: number; removed: number; itemId: string }>
  toolCounts: Record<string, number>
  tools: Record<string, ToolData>
  raw: { seq: number; kind: string; time: string; size: number }[]
}

export const EMPTY_TRANSCRIPT: TranscriptState = {
  items: [],
  lastSeq: 0,
  trimmed: false,
  plan: null,
  usage: null,
  options: [],
  commands: [],
  title: null,
  turnOpen: false,
  turnStartedAt: null,
  unknownCount: 0,
  changes: {},
  toolCounts: {},
  tools: {},
  raw: []
}

function tailLines(text: string, n: number): string {
  const lines = text.replace(/\n$/, '').split('\n')
  return lines.length <= n ? text : lines.slice(-n).join('\n')
}

// Changed lines only: the common prefix and suffix are trimmed, then the
// removed lines precede the added ones. `lines` keeps the first PREVIEW_LINES.
function lineDiff(
  oldText = '',
  newText = ''
): { added: number; removed: number; lines: DiffLine[] } {
  const a = oldText === '' ? [] : oldText.split('\n')
  const b = newText === '' ? [] : newText.split('\n')
  let start = 0
  while (start < a.length && start < b.length && a[start] === b[start]) start += 1
  let endA = a.length
  let endB = b.length
  while (endA > start && endB > start && a[endA - 1] === b[endB - 1]) {
    endA -= 1
    endB -= 1
  }
  const removed = a.slice(start, endA)
  const added = b.slice(start, endB)
  const lines: DiffLine[] = [
    ...removed.map((text): DiffLine => ({ op: 'del', text })),
    ...added.map((text): DiffLine => ({ op: 'add', text }))
  ].slice(0, PREVIEW_LINES)
  return { added: added.length, removed: removed.length, lines }
}

function mergeTool(prev: ToolData | undefined, next: ToolData): ToolData {
  if (!prev) return { ...next }
  return {
    toolCallId: next.toolCallId,
    title: next.title || prev.title,
    kind: next.kind || prev.kind,
    status: next.status || prev.status,
    locations: next.locations?.length ? next.locations : prev.locations,
    content: next.content?.length ? next.content : prev.content,
    truncated: next.truncated ?? prev.truncated
  }
}

function toolText(tool: ToolData): string {
  return (tool.content ?? [])
    .flatMap((c) => (c.type === 'text' ? [c.text] : c.type === 'terminal' ? [c.output] : []))
    .join('\n')
}

function toEntry(tool: ToolData): ToolEntry {
  return {
    toolCallId: tool.toolCallId,
    title: tool.title ?? '',
    kind: tool.kind ?? 'other',
    status: tool.status ?? 'pending'
  }
}

type ToolItem = Extract<TranscriptItem, { type: 'diff' | 'exec' | 'tool' }>

function toolItem(id: string, tool: ToolData): ToolItem {
  const status = tool.status ?? 'pending'
  const truncated = tool.truncated === true
  const diff = tool.content?.find((c) => c.type === 'diff')
  const term = tool.content?.find((c) => c.type === 'terminal')
  if (DIFF_KINDS.has(tool.kind ?? '') && diff && diff.type === 'diff') {
    const d = lineDiff(diff.oldText, diff.newText)
    return {
      id,
      type: 'diff',
      toolCallId: tool.toolCallId,
      title: tool.title ?? diff.path,
      path: diff.path,
      added: d.added,
      removed: d.removed,
      lines: d.lines,
      status,
      truncated
    }
  }
  if (tool.kind === 'execute' || term) {
    return {
      id,
      type: 'exec',
      toolCallId: tool.toolCallId,
      command: tool.title ?? '',
      output: term && term.type === 'terminal' ? tailLines(term.output, PREVIEW_LINES) : '',
      exitCode: term && term.type === 'terminal' ? term.exitCode : undefined,
      status,
      truncated
    }
  }
  return {
    id,
    type: 'tool',
    toolCallId: tool.toolCallId,
    title: tool.title ?? '',
    status,
    text: toolText(tool)
  }
}

function previewFor(
  tool: ToolData | undefined
): { kind: 'command' | 'diff'; text: string } | undefined {
  if (!tool) return undefined
  const item = toolItem('', tool)
  if (item.type === 'exec') return { kind: 'command', text: item.command }
  if (item.type === 'diff')
    return { kind: 'diff', text: `${item.path}  +${item.added} −${item.removed}` }
  return undefined
}

function permissionSummary(options: PermissionOption[], option: string): string {
  if (option === 'cancelled') return 'Cancelled'
  const kind = options.find((o) => o.id === option)?.kind ?? ''
  if (kind === 'allow_once') return 'Allowed once'
  if (kind === 'allow_always') return 'Always allowed'
  if (kind.startsWith('reject')) return 'Rejected'
  return 'Answered'
}

function replaceAt<T>(list: T[], index: number, value: T): T[] {
  const out = list.slice()
  out[index] = value
  return out
}

function applyTool(
  state: TranscriptState,
  event: AgentEvent & { kind: 'tool' | 'tool_update' }
): TranscriptState {
  const incoming = event.data
  if (typeof incoming?.toolCallId !== 'string') return state
  const seen = state.tools[incoming.toolCallId] !== undefined
  const merged = mergeTool(state.tools[incoming.toolCallId], incoming)
  let tools = { ...state.tools, [merged.toolCallId]: merged }
  const keys = Object.keys(tools)
  if (keys.length > MAX_TOOLS) tools = Object.fromEntries(Object.entries(tools).slice(-MAX_TOOLS))
  const toolCounts = seen
    ? state.toolCounts
    : {
        ...state.toolCounts,
        [merged.kind ?? 'other']: (state.toolCounts[merged.kind ?? 'other'] ?? 0) + 1
      }

  let items = state.items
  let changes = state.changes
  const group = GROUP_KINDS.has(merged.kind ?? '')
  // Update in place when the call is already on screen.
  const at = items.findIndex((it) =>
    it.type === 'toolGroup'
      ? it.entries.some((e) => e.toolCallId === merged.toolCallId)
      : (it.type === 'diff' || it.type === 'exec' || it.type === 'tool') &&
        it.toolCallId === merged.toolCallId
  )
  if (at >= 0) {
    const it = items[at]
    if (it.type === 'toolGroup') {
      items = replaceAt(items, at, {
        ...it,
        entries: it.entries.map((e) => (e.toolCallId === merged.toolCallId ? toEntry(merged) : e))
      })
    } else {
      items = replaceAt(items, at, toolItem(it.id, merged))
    }
  } else if (group) {
    const last = items[items.length - 1]
    items =
      last?.type === 'toolGroup'
        ? replaceAt(items, items.length - 1, {
            ...last,
            entries: [...last.entries, toEntry(merged)]
          })
        : [...items, { id: `g${event.seq}`, type: 'toolGroup', entries: [toEntry(merged)] }]
  } else {
    items = [...items, toolItem(`t${event.seq}`, merged)]
  }
  const shown = items.find((it) => it.type === 'diff' && it.toolCallId === merged.toolCallId)
  if (shown && shown.type === 'diff') {
    changes = {
      ...changes,
      [shown.path]: { added: shown.added, removed: shown.removed, itemId: shown.id }
    }
  }
  return { ...state, items, tools, toolCounts, changes }
}

function applyEvent(state: TranscriptState, event: AgentEvent): TranscriptState {
  const last = state.items[state.items.length - 1]
  switch (event.kind) {
    case 'user': {
      const d = event.data
      if (d.continued && last?.type === 'user') {
        return {
          ...state,
          items: replaceAt(state.items, state.items.length - 1, {
            ...last,
            text: last.text + d.text
          })
        }
      }
      return {
        ...state,
        turnOpen: true,
        turnStartedAt: event.time,
        items: [
          ...state.items,
          {
            id: `u${event.seq}`,
            type: 'user',
            text: d.text ?? '',
            attachments: d.attachments ?? [],
            seq: event.seq
          }
        ]
      }
    }
    case 'agent': {
      const d = event.data
      if (last?.type === 'agent' && last.messageId === d.messageId) {
        return {
          ...state,
          items: replaceAt(state.items, state.items.length - 1, {
            ...last,
            text: last.text + d.text
          })
        }
      }
      return {
        ...state,
        items: [
          ...state.items,
          {
            id: `a${event.seq}`,
            type: 'agent',
            messageId: d.messageId,
            text: d.text ?? '',
            seq: event.seq
          }
        ]
      }
    }
    case 'thought': {
      const d = event.data
      if (d.continued && last?.type === 'thought') {
        return {
          ...state,
          items: replaceAt(state.items, state.items.length - 1, {
            ...last,
            text: last.text + d.text
          })
        }
      }
      return {
        ...state,
        items: [
          ...state.items,
          {
            id: `h${event.seq}`,
            type: 'thought',
            text: d.text ?? '',
            seq: event.seq,
            startedAt: event.time
          }
        ]
      }
    }
    case 'tool':
    case 'tool_update':
      return applyTool(state, event as AgentEvent & { kind: 'tool' | 'tool_update' })
    case 'plan':
      return { ...state, plan: event.data.entries?.length ? event.data.entries : null }
    case 'usage':
      return { ...state, usage: event.data }
    case 'config':
      return { ...state, options: event.data.options ?? [] }
    case 'info':
      return {
        ...state,
        title: event.data.title ?? state.title,
        commands: event.data.commands ?? state.commands
      }
    case 'permission': {
      const d = event.data
      return {
        ...state,
        items: [
          ...state.items,
          {
            id: `p${event.seq}`,
            type: 'permission',
            request: d.request,
            toolCallId: d.toolCallId,
            title: d.title ?? '',
            options: d.options ?? [],
            preview: previewFor(d.toolCallId ? state.tools[d.toolCallId] : undefined)
          }
        ]
      }
    }
    case 'permission_answer': {
      const d = event.data
      const at = state.items.findIndex((it) => it.type === 'permission' && it.request === d.request)
      if (at < 0) return state
      const it = state.items[at]
      if (it.type !== 'permission') return state
      const label = it.options.find((o) => o.id === d.option)?.name ?? d.option
      return {
        ...state,
        items: replaceAt(state.items, at, {
          ...it,
          resolved: {
            option: d.option,
            label,
            by: d.by,
            summary: permissionSummary(it.options, d.option)
          }
        })
      }
    }
    case 'hold':
      return {
        ...state,
        items: [
          ...state.items,
          {
            id: `k${event.seq}`,
            type: 'hold',
            hold: event.data.hold,
            categories: event.data.categories ?? []
          }
        ]
      }
    case 'hold_answer': {
      const at = state.items.findIndex((it) => it.type === 'hold' && it.hold === event.data.hold)
      if (at < 0) return state
      const it = state.items[at]
      if (it.type !== 'hold') return state
      return {
        ...state,
        items: replaceAt(state.items, at, {
          ...it,
          resolved: event.data.decision === 'cancel' ? 'cancel' : 'send_once'
        })
      }
    }
    case 'divider':
      return {
        ...state,
        items: [
          ...state.items,
          { id: `d${event.seq}`, type: 'divider', text: event.data.text ?? '' }
        ]
      }
    case 'turn_end': {
      let items = state.items
      for (let i = items.length - 1; i >= 0; i -= 1) {
        const it = items[i]
        if (it.type === 'thought' && it.endedAt === undefined) {
          items = replaceAt(items, i, { ...it, endedAt: event.time })
        }
        if (it.type === 'user') break
      }
      return { ...state, items, turnOpen: false, turnStartedAt: null }
    }
    case 'unknown':
      return { ...state, unknownCount: state.unknownCount + 1 }
    default:
      return { ...state, unknownCount: state.unknownCount + 1 }
  }
}

// Pure: maps one daemon agent event to the next transcript state. Duplicate or
// older sequence numbers are ignored so replays and reconnects are idempotent.
export function applyAcpUpdate(state: TranscriptState, event: AgentEvent): TranscriptState {
  if (event.seq <= state.lastSeq) return state
  let next = applyEvent(state, event)
  const raw = [
    ...next.raw,
    {
      seq: event.seq,
      kind: event.kind,
      time: event.time,
      size: JSON.stringify(event.data ?? null).length
    }
  ].slice(-MAX_RAW)
  const overflow = next.items.length - MAX_ITEMS
  next = {
    ...next,
    raw,
    lastSeq: event.seq,
    items: overflow > 0 ? next.items.slice(overflow) : next.items,
    trimmed: next.trimmed || overflow > 0
  }
  return next
}
