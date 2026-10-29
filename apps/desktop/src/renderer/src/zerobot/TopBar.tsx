export function TopBar(p: {
  title: string
  status: string
  onPalette: () => void
  onMore: () => void
}): React.JSX.Element {
  return (
    <header className="zb-topbar">
      <div className="zb-topbar-text">
        <div className="zb-title">{p.title}</div>
        <div className="zb-status">{p.status}</div>
      </div>
      <button
        type="button"
        className="zb-btn zb-btn--ghost"
        aria-label="Command palette"
        onClick={p.onPalette}
      >
        ⌘K
      </button>
      <button type="button" className="zb-btn zb-btn--ghost" aria-label="More" onClick={p.onMore}>
        ⋯
      </button>
    </header>
  )
}

export function Banner(p: { message: string; onRetry: () => void }): React.JSX.Element {
  return (
    <div className="zb-banner" role="alert">
      <span>{p.message}</span>
      <button type="button" className="zb-btn" onClick={p.onRetry}>
        Retry
      </button>
    </div>
  )
}
