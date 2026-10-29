import { DesktopCanvas } from './desktop/DesktopCanvas'
import { StatusBadge } from './components/StatusBadge'
import { bindCockpit } from './store/cockpit'
import { useWindows } from './store/windows'
import { hydrateView, useView } from './store/view'
import { ZeroBotView } from './zerobot/ZeroBotView'
import { useEffect } from 'react'

// The renderer must never white-screen on a missing preload bridge: bind the
// cockpit store only when `window.zero` exists, and render a visible error
// slate instead of the desktop when it does not.
const hasBridge: boolean = typeof window !== 'undefined' && window.zero !== undefined

if (hasBridge) bindCockpit()

const SLATE_STYLE: React.CSSProperties = {
  position: 'fixed',
  inset: 0,
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
  background: 'var(--z-wallpaper)',
  color: 'var(--z-ink)',
  fontFamily: 'Inter, system-ui, -apple-system, sans-serif',
  fontSize: 14
}

function App(): React.JSX.Element {
  const open = useWindows((s) => s.open)
  const zOrder = useWindows((s) => s.zOrder)
  const minimized = useWindows((s) => s.minimized)
  const maximized = useWindows((s) => s.maximized)
  const snapped = useWindows((s) => s.snapped)
  const rects = useWindows((s) => s.rects)
  const focus = useWindows((s) => s.focus)
  const close = useWindows((s) => s.close)
  const minimize = useWindows((s) => s.minimize)
  const maximize = useWindows((s) => s.maximize)
  const commit = useWindows((s) => s.commit)
  const view = useView((s) => s.view)
  const loaded = useView((s) => s.loaded)
  const setView = useView((s) => s.setView)
  useEffect(() => {
    if (!hasBridge) return
    void hydrateView()
    const offMenu = window.zero.subscribe('menu', (cmd) => {
      if (cmd === 'view:zerobot') setView('zerobot')
      else if (cmd === 'view:desktop') setView('desktop')
    })
    const onKey = (e: KeyboardEvent): void => {
      if (!(e.metaKey || e.ctrlKey) || e.altKey) return
      if (e.code === 'Digit1') setView('zerobot')
      else if (e.code === 'Digit2') setView('desktop')
      else return
      e.preventDefault()
    }
    window.addEventListener('keydown', onKey)
    return () => {
      offMenu()
      window.removeEventListener('keydown', onKey)
    }
  }, [setView])
  if (!hasBridge) {
    return (
      <div style={SLATE_STYLE}>
        Desktop bridge unavailable — renderer could not connect to the main process
      </div>
    )
  }
  if (!loaded) return <div style={SLATE_STYLE} />
  if (view === 'zerobot') return <ZeroBotView onDesktop={() => setView('desktop')} />
  return (
    <>
      <DesktopCanvas
        open={open}
        zOrder={zOrder}
        minimized={minimized}
        maximized={maximized}
        snapped={snapped}
        rects={rects}
        onSelect={focus}
        onClose={close}
        onMinimize={minimize}
        onMaximize={maximize}
        onCommit={commit}
      />
      <StatusBadge />
    </>
  )
}

export default App
