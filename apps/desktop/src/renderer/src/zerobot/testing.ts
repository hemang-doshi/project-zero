import { act, createElement, type ReactElement } from 'react'
import { createRoot, type Root } from 'react-dom/client'

;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true

export type Mounted = { container: HTMLElement; root: Root; unmount: () => void }
const mounted: Mounted[] = []

export function mount(el: ReactElement): Mounted {
  const container = document.createElement('div')
  document.body.appendChild(container)
  const root = createRoot(container)
  act(() => root.render(el))
  const m = {
    container,
    root,
    unmount: () => {
      act(() => root.unmount())
      container.remove()
    }
  }
  mounted.push(m)
  return m
}
export const cleanup = (): void => {
  mounted.splice(0).forEach((m) => m.unmount())
}
export const rerender = (m: Mounted, el: ReactElement): void => act(() => m.root.render(el))

/** Accessible-name lookup by role, as the spec asks (no inline-style assertions). */
export function byRole(container: ParentNode, role: string, name?: string | RegExp): HTMLElement[] {
  const implicit: Record<string, string> = {
    button: 'button, [role=button]',
    textbox: 'textarea, input:not([type]), input[type=text], [role=textbox]'
  }
  return [...container.querySelectorAll<HTMLElement>(implicit[role] ?? `[role=${role}]`)].filter(
    (el) => {
      if (name === undefined) return true
      const label = el.getAttribute('aria-label') ?? el.textContent ?? ''
      return typeof name === 'string' ? label.trim() === name : name.test(label)
    }
  )
}
export const click = (el: HTMLElement): void => {
  act(() => {
    el.dispatchEvent(new MouseEvent('click', { bubbles: true }))
  })
}
export const key = (target: EventTarget, k: string, init: KeyboardEventInit = {}): void => {
  act(() => {
    target.dispatchEvent(
      new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true, ...init })
    )
  })
}
export { act, createElement }
