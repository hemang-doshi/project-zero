import { useEffect } from 'react'
import type { TranscriptItem } from '../acp.reducer'

type Permission = Extract<TranscriptItem, { type: 'permission' }>
type Hold = Extract<TranscriptItem, { type: 'hold' }>

const isEditable = (t: EventTarget | null): boolean =>
  t instanceof HTMLElement &&
  (t.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(t.tagName))

export function PermissionCard(p: {
  item: Permission
  active: boolean
  /** False when the tool card it asks about is already on screen right above. */
  showPreview?: boolean
  onAnswer: (request: string, option: string, remember?: 'project') => void
}): React.JSX.Element {
  const { item } = p
  const primary = item.options.find((o) => o.kind.startsWith('allow'))
  const reject = item.options.find((o) => o.kind.startsWith('reject'))
  const answer = (id: string, kind: string): void =>
    p.onAnswer(item.request, id, kind === 'allow_always' ? 'project' : undefined)

  useEffect(() => {
    if (!p.active || item.resolved) return
    const onKey = (e: KeyboardEvent): void => {
      if (e.defaultPrevented || isEditable(e.target)) return
      if (e.key === 'Enter' && primary) {
        e.preventDefault()
        answer(primary.id, primary.kind)
      } else if (e.key === 'Escape' && reject) {
        e.preventDefault()
        answer(reject.id, reject.kind)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [p.active, item.resolved, item.request, primary?.id, reject?.id])

  if (item.resolved) {
    return (
      <div className="zb-turn zb-resolved">
        ✓ {item.title || 'Permission'} · {item.resolved.summary.toLowerCase()}
        {item.resolved.by === 'grant' ? ' (grant)' : ''}
      </div>
    )
  }
  return (
    <div className="zb-card zb-card--permission" role="group" aria-label="Permission request">
      <div className="zb-card-head">{item.title || 'Permission requested'}</div>
      {item.preview && p.showPreview !== false ? (
        <pre className="zb-card-pre">{item.preview.text}</pre>
      ) : null}
      <div className="zb-card-actions">
        {item.options.map((o) => (
          <button
            key={o.id}
            type="button"
            className={o === primary ? 'zb-btn zb-btn--primary' : 'zb-btn'}
            onClick={() => answer(o.id, o.kind)}
          >
            {o.name}
          </button>
        ))}
      </div>
    </div>
  )
}

export function HoldCard(p: {
  item: Hold
  canSendOnce: boolean
  onAnswer: (hold: string, decision: 'send_once' | 'cancel') => void
  onEdit: () => void
}): React.JSX.Element {
  const { item } = p
  if (item.resolved) {
    return (
      <div className="zb-turn zb-resolved">
        {item.resolved === 'cancel' ? 'Message cancelled' : 'Sent after review'}
      </div>
    )
  }
  return (
    <div className="zb-card zb-card--permission" role="group" aria-label="Airlock hold">
      <div className="zb-card-head">Possible secret in your message</div>
      <div className="zb-meta">{item.categories.join(', ')}</div>
      <div className="zb-card-actions">
        {p.canSendOnce ? (
          <button
            type="button"
            className="zb-btn zb-btn--primary"
            onClick={() => p.onAnswer(item.hold, 'send_once')}
          >
            Send once
          </button>
        ) : null}
        {p.canSendOnce ? (
          <button type="button" className="zb-btn" onClick={p.onEdit}>
            Edit
          </button>
        ) : null}
        <button type="button" className="zb-btn" onClick={() => p.onAnswer(item.hold, 'cancel')}>
          Cancel
        </button>
      </div>
    </div>
  )
}
