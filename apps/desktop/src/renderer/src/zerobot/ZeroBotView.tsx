import { useEffect, useMemo, useRef, useState } from 'react'
import { useStore } from 'zustand'
import { EMPTY_TRANSCRIPT } from './acp.reducer'
import { CommandPalette, type PaletteItem } from './CommandPalette'
import { Composer } from './Composer'
import { Inspector } from './Inspector'
import { PlanStrip } from './PlanStrip'
import { Sidebar } from './Sidebar'
import { Banner, TopBar } from './TopBar'
import { Transcript } from './Transcript'
import { sharedController, type ZeroBotController } from './useZeroBot'

type Appearance = 'system' | 'light' | 'dark'
const SIDEBAR_MIN = 200
const SIDEBAR_MAX = 320
const label = (name: string): string => name.charAt(0).toUpperCase() + name.slice(1)

function stored(key: string): string | null {
  try {
    return window.localStorage.getItem(key)
  } catch {
    return null
  }
}
function keep(key: string, value: string): void {
  try {
    window.localStorage.setItem(key, value)
  } catch {
    // Per-viewer convenience only; the view works without it.
  }
}

export function ZeroBotView(p: {
  onDesktop: () => void
  controller?: ZeroBotController
}): React.JSX.Element {
  const c = p.controller ?? sharedController()
  const s = useStore(c.store)
  const a = c.actions
  const [sidebarOpen, setSidebarOpen] = useState(true)
  const [inspectorOpen, setInspectorOpen] = useState(false)
  const [paletteOpen, setPaletteOpen] = useState(false)
  const [moreOpen, setMoreOpen] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [draft, setDraft] = useState<{ text: string; nonce: number } | undefined>()
  const [width, setWidth] = useState(() =>
    Math.min(SIDEBAR_MAX, Math.max(SIDEBAR_MIN, Number(stored('zb-sidebar-w')) || 232))
  )
  const [appearance, setAppearance] = useState<Appearance>(
    () => (stored('zb-appearance') as Appearance | null) ?? 'system'
  )
  const onDesktop = p.onDesktop

  useEffect(() => a.start(), [a])

  useEffect(() => {
    const root = document.documentElement
    if (appearance === 'system') delete root.dataset.theme
    else root.dataset.theme = appearance
    keep('zb-appearance', appearance)
  }, [appearance])

  const rec = s.sessions.find((x) => x.id === s.selected)
  const t = (s.selected ? s.views[s.selected]?.transcript : undefined) ?? EMPTY_TRANSCRIPT
  const project = s.projects.find((x) => x.id === rec?.project)
  const running = rec?.status === 'running' || rec?.status === 'waiting'
  const adapter = s.adapters.find((x) => x.name === (rec?.adapter ?? s.adapters[0]?.name))
  const agentName = label(rec?.adapter ?? adapter?.name ?? 'agent')
  const modelOpt = t.options.find((o) => o.category === 'model')
  const modelName = modelOpt?.values.find((v) => v.value === modelOpt.currentValue)?.name
  const notice = (s.selected ? s.notice[s.selected] : undefined) ?? s.notice['']
  const unreachable = s.daemon === 'unreachable'
  const lastUser = [...t.items].reverse().find((i) => i.type === 'user')

  const newThread = (): void => void a.newThread()
  const toggleInspector = (): void => setInspectorOpen((v) => !v)
  const toggleSidebar = (): void => setSidebarOpen((v) => !v)
  const openPalette = (): void => setPaletteOpen(true)

  useEffect(() => {
    const onKey = (e: KeyboardEvent): void => {
      if (!(e.metaKey || e.ctrlKey)) return
      const run = (fn: () => void): void => {
        e.preventDefault()
        fn()
      }
      if (e.code === 'KeyS' && e.altKey) run(toggleSidebar)
      else if (e.altKey) return
      else if (e.code === 'KeyK') run(openPalette)
      else if (e.code === 'KeyN') run(newThread)
      else if (e.code === 'KeyI') run(toggleInspector)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useEffect(
    () =>
      window.zero.subscribe('menu', (cmd) => {
        if (cmd === 'new-thread') newThread()
        else if (cmd === 'toggle-inspector') toggleInspector()
        else if (cmd === 'toggle-sidebar') toggleSidebar()
        else if (cmd === 'palette') openPalette()
      }),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    []
  )

  const dragging = useRef(false)
  const startResize = (e: React.PointerEvent): void => {
    e.preventDefault()
    dragging.current = true
    const move = (ev: PointerEvent): void => {
      if (dragging.current) setWidth(Math.min(SIDEBAR_MAX, Math.max(SIDEBAR_MIN, ev.clientX)))
    }
    const up = (): void => {
      dragging.current = false
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
  }
  useEffect(() => keep('zb-sidebar-w', String(width)), [width])

  const items: PaletteItem[] = useMemo(
    () => [
      { id: 'new', label: 'New thread', run: newThread },
      { id: 'desktop', label: 'Open Desktop', run: onDesktop },
      { id: 'inspector', label: 'Toggle inspector', run: toggleInspector },
      { id: 'sidebar', label: 'Toggle sidebar', run: toggleSidebar },
      { id: 'ap-system', label: 'Appearance: System', run: () => setAppearance('system') },
      { id: 'ap-light', label: 'Appearance: Light', run: () => setAppearance('light') },
      { id: 'ap-dark', label: 'Appearance: Dark', run: () => setAppearance('dark') },
      { id: 'reconnect', label: 'Reconnect to daemon', run: () => a.reconnect() },
      ...s.sessions.slice(0, 20).map((x) => ({
        id: `go-${x.id}`,
        label: `Go to ${x.title || 'New thread'}`,
        run: () => void a.select(x.id)
      }))
    ],
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [s.sessions, onDesktop, a]
  )

  const statusText =
    rec?.status === 'running'
      ? 'Working'
      : rec?.status === 'waiting'
        ? 'Waiting for your answer'
        : rec?.status === 'failed'
          ? 'Failed'
          : rec?.status === 'interrupted'
            ? 'Interrupted'
            : 'Ready'
  const status = [statusText, modelName ? `${agentName} ${modelName}` : agentName, project?.name]
    .filter(Boolean)
    .join(' · ')
  const heldText = (hold: string): boolean =>
    s.selected !== null && s.pending[s.selected]?.hold === hold

  return (
    <div
      className={sidebarOpen ? 'zb-app' : 'zb-app zb-app--no-sidebar'}
      style={{ ['--zb-sidebar-w' as string]: `${width}px` }}
    >
      <Sidebar
        sessions={s.sessions}
        projects={s.projects}
        selected={s.selected}
        unread={s.unread}
        onSelect={(id) => void a.select(id)}
        onNew={newThread}
        onDesktop={onDesktop}
        onSettings={openPalette}
      />
      {sidebarOpen ? (
        <div className="zb-resizer" style={{ left: width }} onPointerDown={startResize} />
      ) : null}
      <main className="zb-main">
        {unreachable ? (
          <Banner message="Can't reach the Zero daemon" onRetry={() => a.reconnect()} />
        ) : null}
        <TopBar
          title={t.title ?? rec?.title ?? (rec ? 'New thread' : 'Zero Bot')}
          status={status}
          onPalette={openPalette}
          onMore={() => {
            setMoreOpen((v) => !v)
            setConfirmDelete(false)
          }}
        />
        {moreOpen && rec ? (
          <div className="zb-popover zb-more" role="menu">
            <button
              type="button"
              role="menuitem"
              className="zb-menu-item"
              onClick={() => {
                if (!confirmDelete) return setConfirmDelete(true)
                setMoreOpen(false)
                void a.remove(rec.id)
              }}
            >
              {confirmDelete ? 'Confirm delete' : 'Delete thread'}
            </button>
          </div>
        ) : null}
        {rec ? (
          <Transcript
            items={t.items}
            trimmed={t.trimmed}
            running={running}
            agentLabel={modelName ? `${agentName} · ${modelName}` : agentName}
            onPermission={(request, option, remember) =>
              void a.answerPermission(request, option, remember)
            }
            onHold={(hold, decision) => void a.answerHold(hold, decision)}
            onHoldEdit={(hold) => {
              const pending = s.selected ? s.pending[s.selected] : undefined
              if (pending) setDraft({ text: pending.text, nonce: (draft?.nonce ?? 0) + 1 })
              void a.answerHold(hold, 'cancel')
            }}
            canSendOnce={heldText}
            onRetry={() => lastUser?.type === 'user' && void a.send(lastUser.text)}
            onEdit={(text) => setDraft({ text, nonce: (draft?.nonce ?? 0) + 1 })}
          />
        ) : (
          <div className="zb-empty">
            <h1>What should we work on?</h1>
            <div>
              {s.projects.map((x) => (
                <button
                  key={x.id}
                  type="button"
                  className="zb-chip"
                  onClick={() => void a.newThread(x.id)}
                >
                  {x.name}
                </button>
              ))}
            </div>
            {s.projects.length === 0 && s.daemon === 'ok' ? (
              <div className="zb-meta">Register a project in Zero to start a thread</div>
            ) : null}
          </div>
        )}
        <div className="zb-dock">
          <PlanStrip plan={t.plan} />
          <Composer
            running={running}
            disabledReason={unreachable ? "Can't reach the Zero daemon" : undefined}
            notice={notice}
            options={t.options}
            agentName={agentName}
            usage={t.usage}
            commands={t.commands}
            canAttachImage={adapter?.capabilities.image === true}
            draft={draft}
            onSend={(text, attachments) => void a.send(text, attachments)}
            onStop={() => void a.stop()}
            onConfig={(option, value) => void a.setConfig(option, value)}
          />
        </div>
      </main>
      {inspectorOpen ? (
        <Inspector
          session={rec ?? null}
          projectName={project?.name ?? ''}
          transcript={t}
          onJump={(id) =>
            document.getElementById(`zb-item-${id}`)?.scrollIntoView({ block: 'center' })
          }
        />
      ) : null}
      <CommandPalette open={paletteOpen} items={items} onClose={() => setPaletteOpen(false)} />
    </div>
  )
}
