import { useState } from 'react'

function seconds(start: string, end?: string): number {
  const s = Date.parse(start)
  const e = end ? Date.parse(end) : NaN
  return Number.isFinite(s) && Number.isFinite(e) ? Math.max(1, Math.round((e - s) / 1000)) : 1
}

export function Thought(p: {
  text: string
  startedAt: string
  endedAt?: string
}): React.JSX.Element {
  const [open, setOpen] = useState(false)
  const label = p.endedAt ? `Thought for ${seconds(p.startedAt, p.endedAt)}s` : 'Thinking…'
  return (
    <div className="zb-turn">
      <button
        type="button"
        className="zb-disclosure"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        {label} {open ? '⌄' : '›'}
      </button>
      {open ? <div className="zb-thought-body">{p.text}</div> : null}
    </div>
  )
}
