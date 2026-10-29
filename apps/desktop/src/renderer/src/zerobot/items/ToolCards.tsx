import { useState } from 'react'
import type { TranscriptItem } from '../acp.reducer'

type Diff = Extract<TranscriptItem, { type: 'diff' }>
type Exec = Extract<TranscriptItem, { type: 'exec' }>
type Tool = Extract<TranscriptItem, { type: 'tool' }>

const StatusMark = ({ status }: { status: string }): React.JSX.Element =>
  status === 'failed' ? (
    <span className="zb-fail" role="img" aria-label="failed">
      ✕
    </span>
  ) : status === 'completed' ? (
    <span className="zb-ok" role="img" aria-label="done">
      ✓
    </span>
  ) : (
    <span role="img" aria-label="in progress">
      …
    </span>
  )

export function DiffCard({ item }: { item: Diff }): React.JSX.Element {
  const hidden = item.added + item.removed - item.lines.length
  return (
    <div className="zb-card">
      <div className="zb-card-head">
        <span className="zb-mono">{item.path}</span>
        <span>
          <span className="zb-diff-add">+{item.added}</span>{' '}
          <span className="zb-diff-del">−{item.removed}</span> <StatusMark status={item.status} />
        </span>
      </div>
      <pre className="zb-card-pre">
        {item.lines.map((l, i) => (
          <div key={i} className={l.op === 'add' ? 'zb-diff-add' : 'zb-diff-del'}>
            {l.op === 'add' ? '+' : '−'} {l.text}
          </div>
        ))}
      </pre>
      {hidden > 0 ? <div className="zb-meta">{hidden} more changed lines</div> : null}
    </div>
  )
}

export function ExecCard({ item }: { item: Exec }): React.JSX.Element {
  const exit =
    item.exitCode === undefined ? null : (
      <span className={item.exitCode === 0 ? 'zb-ok' : 'zb-fail'}>exit {item.exitCode}</span>
    )
  return (
    <div className="zb-card">
      <div className="zb-card-head">
        <span className="zb-mono">{item.command}</span>
        {exit ?? <StatusMark status={item.status} />}
      </div>
      {item.output ? <pre className="zb-card-pre">{item.output}</pre> : null}
    </div>
  )
}

export function ToolLine({ item }: { item: Tool }): React.JSX.Element {
  const [open, setOpen] = useState(false)
  return (
    <div className="zb-turn">
      <button
        type="button"
        className="zb-disclosure"
        aria-expanded={open}
        disabled={!item.text}
        onClick={() => setOpen(!open)}
      >
        {item.title} <StatusMark status={item.status} />
      </button>
      {open && item.text ? <pre className="zb-card-pre">{item.text}</pre> : null}
    </div>
  )
}
