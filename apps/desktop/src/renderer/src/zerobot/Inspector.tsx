import { useState } from 'react'
import type { SessionRecord } from '../../../shared/agent-events'
import type { TranscriptState } from './acp.reducer'

function Kv({ k, v }: { k: string; v: string }): React.JSX.Element {
  return (
    <div className="zb-kv">
      <span>{k}</span>
      <span title={v}>{v || '—'}</span>
    </div>
  )
}

export function Inspector(p: {
  session: SessionRecord | null
  projectName: string
  transcript: TranscriptState
  onJump: (itemId: string) => void
}): React.JSX.Element {
  const [advanced, setAdvanced] = useState(false)
  const t = p.transcript
  const s = p.session
  const pct = t.usage && t.usage.size > 0 ? Math.round((t.usage.used / t.usage.size) * 100) : null
  return (
    <aside className="zb-inspector" aria-label="Inspector">
      <section className="zb-section">
        <h2 className="zb-section-title">Session</h2>
        <Kv k="Agent" v={s?.adapter ?? ''} />
        <Kv k="Model" v={s?.model ?? ''} />
        <Kv k="Mode" v={s?.mode ?? ''} />
        <Kv k="Project" v={p.projectName} />
        <Kv k="Folder" v={s?.cwd ?? ''} />
      </section>
      <section className="zb-section">
        <h2 className="zb-section-title">Context</h2>
        <Kv k="Used" v={pct === null ? '' : `${pct}%`} />
        <Kv
          k="Tokens"
          v={t.usage ? `${t.usage.used.toLocaleString()} / ${t.usage.size.toLocaleString()}` : ''}
        />
        {t.usage?.cost ? (
          <Kv k="Cost" v={`${t.usage.cost.amount} ${t.usage.cost.currency}`} />
        ) : null}
      </section>
      <section className="zb-section">
        <h2 className="zb-section-title">Tools</h2>
        {Object.keys(t.toolCounts).length === 0 ? <div className="zb-meta">None yet</div> : null}
        {Object.entries(t.toolCounts).map(([kind, n]) => (
          <Kv key={kind} k={kind} v={String(n)} />
        ))}
      </section>
      <section className="zb-section">
        <h2 className="zb-section-title">Changes</h2>
        {Object.keys(t.changes).length === 0 ? (
          <div className="zb-meta">No files changed</div>
        ) : null}
        {Object.entries(t.changes).map(([path, c]) => (
          <button
            key={path}
            type="button"
            className="zb-link zb-mono"
            onClick={() => p.onJump(c.itemId)}
          >
            {path.split('/').slice(-2).join('/')} +{c.added} −{c.removed}
          </button>
        ))}
      </section>
      <section className="zb-section">
        <button
          type="button"
          className="zb-disclosure"
          aria-expanded={advanced}
          onClick={() => setAdvanced(!advanced)}
        >
          Advanced {advanced ? '⌄' : '›'}
        </button>
        {advanced ? (
          <div>
            <Kv k="Unknown updates" v={String(t.unknownCount)} />
            <ul className="zb-toollist zb-mono" aria-label="Recent events">
              {t.raw.map((r) => (
                <li key={r.seq}>
                  {r.kind} · {r.time.slice(11, 19)} · {r.size} B
                </li>
              ))}
            </ul>
          </div>
        ) : null}
      </section>
    </aside>
  )
}
