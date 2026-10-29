import { useLayoutEffect, useRef, useState } from 'react'
import type { TranscriptItem } from './acp.reducer'
import { AgentMessage } from './items/AgentMessage'
import { Divider } from './items/Divider'
import { HoldCard, PermissionCard } from './items/PermissionCard'
import { Thought } from './items/Thought'
import { ToolGroup } from './items/ToolGroup'
import { DiffCard, ExecCard, ToolLine } from './items/ToolCards'
import { UserBubble } from './items/UserBubble'

export type TranscriptProps = {
  items: TranscriptItem[]
  trimmed: boolean
  running: boolean
  agentLabel: string
  onPermission: (request: string, option: string, remember?: 'project') => void
  onHold: (hold: string, decision: 'send_once' | 'cancel') => void
  onHoldEdit: (hold: string) => void
  canSendOnce: (hold: string) => boolean
  onRetry: () => void
  onEdit: (text: string) => void
}

const FOLLOW_PX = 48
const WINDOW = 200 // rendered tail; older rows load as you scroll up
const STEP = 100

export function Transcript(p: TranscriptProps): React.JSX.Element {
  const scroller = useRef<HTMLDivElement>(null)
  const stick = useRef(true)
  const grew = useRef<number | null>(null)
  const [away, setAway] = useState(false)
  const [limit, setLimit] = useState(WINDOW)
  const start = Math.max(0, p.items.length - limit)
  const visible = p.items.slice(start)
  const lastAgent = p.items.map((i) => i.type).lastIndexOf('agent')
  const activePermission = [...p.items]
    .reverse()
    .find((i) => i.type === 'permission' && !i.resolved)

  useLayoutEffect(() => {
    const el = scroller.current
    if (!el) return
    if (grew.current !== null) {
      el.scrollTop += el.scrollHeight - grew.current
      grew.current = null
    } else if (stick.current) el.scrollTop = el.scrollHeight
  }, [p.items, limit])

  const onScroll = (): void => {
    const el = scroller.current
    if (!el) return
    const dist = el.scrollHeight - el.scrollTop - el.clientHeight
    stick.current = dist <= FOLLOW_PX
    setAway(!stick.current)
    if (el.scrollTop < 200 && start > 0 && grew.current === null) {
      grew.current = el.scrollHeight
      setLimit((l) => l + STEP)
    }
  }
  const jump = (): void => {
    const el = scroller.current
    if (el) el.scrollTop = el.scrollHeight
    stick.current = true
    setAway(false)
  }

  return (
    <div className="zb-transcript">
      <div
        className="zb-scroll"
        role="log"
        aria-label="Conversation"
        ref={scroller}
        onScroll={onScroll}
      >
        <div className="zb-column">
          {p.trimmed && start === 0 ? <Divider text="Earlier items not shown" /> : null}
          {visible.map((item, i) => {
            const idx = start + i
            const prev = p.items[idx - 1]
            return (
              <div
                key={item.id}
                id={`zb-item-${item.id}`}
                className={item.type === 'user' && idx > 0 ? 'zb-gap' : undefined}
              >
                {item.type === 'user' ? (
                  <UserBubble text={item.text} attachments={item.attachments} onEdit={p.onEdit} />
                ) : item.type === 'agent' ? (
                  <AgentMessage
                    text={item.text}
                    meta={prev === undefined || prev.type === 'user' ? p.agentLabel : undefined}
                    canRetry={idx === lastAgent && !p.running}
                    onRetry={p.onRetry}
                  />
                ) : item.type === 'thought' ? (
                  <Thought text={item.text} startedAt={item.startedAt} endedAt={item.endedAt} />
                ) : item.type === 'toolGroup' ? (
                  <ToolGroup entries={item.entries} />
                ) : item.type === 'diff' ? (
                  <DiffCard item={item} />
                ) : item.type === 'exec' ? (
                  <ExecCard item={item} />
                ) : item.type === 'tool' ? (
                  <ToolLine item={item} />
                ) : item.type === 'permission' ? (
                  <PermissionCard
                    item={item}
                    active={item === activePermission}
                    showPreview={
                      !(
                        prev &&
                        (prev.type === 'exec' || prev.type === 'diff' || prev.type === 'tool') &&
                        prev.toolCallId === item.toolCallId
                      )
                    }
                    onAnswer={p.onPermission}
                  />
                ) : item.type === 'hold' ? (
                  <HoldCard
                    item={item}
                    canSendOnce={p.canSendOnce(item.hold)}
                    onAnswer={p.onHold}
                    onEdit={() => p.onHoldEdit(item.hold)}
                  />
                ) : (
                  <Divider text={item.text} />
                )}
              </div>
            )
          })}
        </div>
      </div>
      {away ? (
        <button type="button" className="zb-btn zb-jump" onClick={jump}>
          Jump to latest
        </button>
      ) : null}
    </div>
  )
}
