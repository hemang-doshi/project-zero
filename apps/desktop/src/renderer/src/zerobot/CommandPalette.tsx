import { useEffect, useRef, useState } from 'react'

export type PaletteItem = { id: string; label: string; run: () => void }

// Mounted only while open, so its query and highlight reset on every open.
export function CommandPalette(p: {
  open: boolean
  items: PaletteItem[]
  onClose: () => void
}): React.JSX.Element | null {
  return p.open ? <PaletteBody items={p.items} onClose={p.onClose} /> : null
}

function PaletteBody(p: { items: PaletteItem[]; onClose: () => void }): React.JSX.Element {
  const [query, setQuery] = useState('')
  const [active, setActive] = useState(0)
  const input = useRef<HTMLInputElement>(null)
  useEffect(() => input.current?.focus(), [])
  const shown = p.items.filter((i) => i.label.toLowerCase().includes(query.toLowerCase()))
  const run = (item?: PaletteItem): void => {
    if (!item) return
    p.onClose()
    item.run()
  }
  return (
    <div className="zb-scrim" onMouseDown={p.onClose}>
      <div
        className="zb-palette"
        role="dialog"
        aria-label="Command palette"
        onMouseDown={(e) => e.stopPropagation()}
        onKeyDown={(e) => {
          if (e.key === 'Escape') {
            e.preventDefault()
            p.onClose()
          } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
            e.preventDefault()
            if (shown.length > 0)
              setActive((i) => (i + (e.key === 'ArrowDown' ? 1 : shown.length - 1)) % shown.length)
          } else if (e.key === 'Enter') {
            e.preventDefault()
            run(shown[Math.min(active, shown.length - 1)])
          }
        }}
      >
        <input
          ref={input}
          className="zb-input"
          aria-label="Search commands"
          placeholder="Search commands"
          value={query}
          onChange={(e) => {
            setQuery(e.target.value)
            setActive(0)
          }}
        />
        <div role="listbox" aria-label="Commands">
          {shown.map((item, i) => (
            <button
              key={item.id}
              type="button"
              role="option"
              aria-selected={i === active}
              className="zb-menu-item"
              onClick={() => run(item)}
            >
              {item.label}
            </button>
          ))}
        </div>
      </div>
    </div>
  )
}
