import type { Attachment } from '../../../../shared/agent-events'

export function UserBubble(p: {
  text: string
  attachments: Attachment[]
  onEdit: (text: string) => void
}): React.JSX.Element {
  return (
    <div className="zb-turn zb-user-wrap">
      <div className="zb-user">
        {p.text}
        {p.attachments.map((a, i) => (
          <div key={i} className="zb-meta">
            {a.name ?? a.uri ?? a.type}
          </div>
        ))}
      </div>
      <div className="zb-hover-actions zb-hover-actions--end">
        <button type="button" className="zb-btn zb-btn--ghost" onClick={() => p.onEdit(p.text)}>
          Edit
        </button>
      </div>
    </div>
  )
}
