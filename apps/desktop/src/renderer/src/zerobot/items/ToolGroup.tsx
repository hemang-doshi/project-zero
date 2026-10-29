import { useState } from 'react'
import type { ToolEntry } from '../acp.reducer'

const PHRASES: Record<string, [string, string]> = {
  read: ['read', 'files'],
  search: ['searched', 'patterns'],
  fetch: ['fetched', 'pages'],
  think: ['thought', 'times']
}
const singular = (plural: string): string =>
  plural === 'files'
    ? 'file'
    : plural === 'patterns'
      ? 'pattern'
      : plural === 'pages'
        ? 'page'
        : 'time'

function groupSummary(entries: ToolEntry[]): string {
  const counts = new Map<string, number>()
  for (const e of entries) counts.set(e.kind, (counts.get(e.kind) ?? 0) + 1)
  const parts = [...counts].map(([kind, n]) => {
    const [verb, noun] = PHRASES[kind] ?? ['ran', 'tools']
    return `${verb} ${n} ${n === 1 ? singular(noun) : noun}`
  })
  const text = parts.join(', ')
  return text.charAt(0).toUpperCase() + text.slice(1)
}

const statusMark = (entries: ToolEntry[]): { mark: string; cls: string; name: string } =>
  entries.some((e) => e.status === 'failed')
    ? { mark: '✕', cls: 'zb-fail', name: 'failed' }
    : entries.every((e) => e.status === 'completed')
      ? { mark: '✓', cls: 'zb-ok', name: 'done' }
      : { mark: '…', cls: '', name: 'in progress' }

export function ToolGroup(p: { entries: ToolEntry[] }): React.JSX.Element {
  const [open, setOpen] = useState(false)
  const s = statusMark(p.entries)
  return (
    <div className="zb-turn">
      <button
        type="button"
        className="zb-disclosure"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        {groupSummary(p.entries)}{' '}
        <span className={s.cls} role="img" aria-label={s.name}>
          {s.mark}
        </span>
      </button>
      {open ? (
        <ul className="zb-toollist">
          {p.entries.map((e) => (
            <li key={e.toolCallId}>
              {e.title} {e.status === 'failed' ? <span className="zb-fail">✕</span> : null}
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  )
}
