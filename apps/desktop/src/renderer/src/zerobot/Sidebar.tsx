import type { ProjectListItem } from '../../../shared/ipc'
import type { SessionRecord } from '../../../shared/agent-events'
import { relTime } from './relTime'

type Props = {
  sessions: SessionRecord[]
  projects: ProjectListItem[]
  selected: string | null
  unread: Record<string, boolean>
  onSelect: (id: string) => void
  onNew: () => void
  onDesktop: () => void
  onSettings: () => void
  now?: number
}

const OTHER = 'Other'

function groups(
  sessions: SessionRecord[],
  projects: ProjectListItem[]
): [string, SessionRecord[]][] {
  const names = new Map(projects.map((p) => [p.id, p.name]))
  const map = new Map<string, SessionRecord[]>()
  for (const s of sessions) {
    const name = names.get(s.project) ?? OTHER
    map.set(name, [...(map.get(name) ?? []), s])
  }
  // Sessions arrive newest first, so insertion order is most-recent-first.
  return [...map].sort(([a], [b]) => (a === OTHER ? 1 : b === OTHER ? -1 : 0))
}

function Dot({ s, unread }: { s: SessionRecord; unread: boolean }): React.JSX.Element {
  if (s.status === 'running')
    return <span className="zb-dot zb-dot--running" role="img" aria-label="Running" />
  if (s.status === 'waiting')
    return <span className="zb-dot zb-dot--waiting" role="img" aria-label="Waiting for you" />
  if (unread) return <span className="zb-dot zb-dot--unread" role="img" aria-label="Unread" />
  return <span className="zb-dot" aria-hidden="true" />
}

export function Sidebar(p: Props): React.JSX.Element {
  return (
    <nav className="zb-sidebar" aria-label="Threads">
      <div className="zb-sidebar-top">
        <button type="button" className="zb-btn zb-new" onClick={p.onNew}>
          New thread
        </button>
      </div>
      <div className="zb-sidebar-list">
        {groups(p.sessions, p.projects).map(([name, list]) => (
          <section key={name}>
            <h2 className="zb-group-title">{name}</h2>
            {list.map((s) => (
              <button
                key={s.id}
                type="button"
                className={s.id === p.selected ? 'zb-row zb-row--sel' : 'zb-row'}
                aria-current={s.id === p.selected ? 'true' : undefined}
                onClick={() => p.onSelect(s.id)}
              >
                <Dot s={s} unread={p.unread[s.id] === true} />
                <span className="zb-row-title">{s.title || 'New thread'}</span>
                <span className="zb-row-time">{relTime(s.updated, p.now)}</span>
              </button>
            ))}
          </section>
        ))}
      </div>
      <div className="zb-sidebar-foot">
        <button type="button" className="zb-btn zb-btn--ghost" onClick={p.onDesktop}>
          Desktop
        </button>
        <button
          type="button"
          className="zb-btn zb-btn--ghost"
          aria-label="Settings"
          onClick={p.onSettings}
        >
          ⚙
        </button>
      </div>
    </nav>
  )
}
