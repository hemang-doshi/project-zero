import { useState } from 'react'
import type { PlanEntry } from '../../../shared/agent-events'

const mark = (s: string): string => (s === 'completed' ? '✓' : s === 'in_progress' ? '◐' : '○')

export function PlanStrip({ plan }: { plan: PlanEntry[] | null }): React.JSX.Element | null {
  const [open, setOpen] = useState(false)
  if (!plan || plan.length === 0) return null
  const done = plan.filter((e) => e.status === 'completed').length
  const current =
    plan.find((e) => e.status === 'in_progress') ?? plan.find((e) => e.status !== 'completed')
  return (
    <div className="zb-plan">
      <button
        type="button"
        className="zb-disclosure"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        Plan {done}/{plan.length}
        {current ? ` · ${mark(current.status)} ${current.content}` : ''}
      </button>
      {open ? (
        <ul className="zb-popover zb-toollist" aria-label="Plan">
          {plan.map((e, i) => (
            <li key={i}>
              {mark(e.status)} {e.content}
            </li>
          ))}
        </ul>
      ) : null}
    </div>
  )
}
