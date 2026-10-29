import { describe, expect, it, vi } from 'vitest'
import { buildAppMenuTemplate } from './app-menu'
import { applyPrefsPatch, defaultPrefs } from './prefs'
import { mainWindowOptions } from './window-options'

describe('mainWindowOptions', () => {
  it('opens at 1280x820 with an inset title bar over the sidebar', () => {
    const o = mainWindowOptions(undefined, 'darwin', '/app/out/main')
    expect(o).toMatchObject({
      width: 1280,
      height: 820,
      minWidth: 900,
      minHeight: 600,
      titleBarStyle: 'hiddenInset',
      vibrancy: 'sidebar'
    })
    expect(o.autoHideMenuBar).toBeUndefined()
    expect(o.webPreferences).toMatchObject({ sandbox: true, preload: '/app/out/preload/index.js' })
  })
  it('restores a saved size but never below the minimum, and skips vibrancy off macOS', () => {
    expect(mainWindowOptions({ width: 1600, height: 900 }, 'linux')).toMatchObject({
      width: 1600,
      height: 900
    })
    expect(mainWindowOptions({ width: 700, height: 500 }, 'linux')).toMatchObject({
      width: 900,
      height: 600
    })
    expect(mainWindowOptions(undefined, 'linux').vibrancy).toBeUndefined()
  })
})

describe('buildAppMenuTemplate', () => {
  it('has the real menus and displays (without registering) the shortcuts', () => {
    const send = vi.fn()
    const t = buildAppMenuTemplate(send)
    const labels = t.map((m) => m.label ?? m.role)
    expect(labels).toEqual(['appMenu', 'File', 'editMenu', 'View', 'windowMenu'])
    const items = t.flatMap((m) => (Array.isArray(m.submenu) ? m.submenu : []))
    const byLabel = Object.fromEntries(items.map((i) => [i.label, i]))
    expect(byLabel['New Thread'].accelerator).toBe('CmdOrCtrl+N')
    expect(byLabel['Zero Bot'].accelerator).toBe('CmdOrCtrl+1')
    expect(byLabel['Desktop'].accelerator).toBe('CmdOrCtrl+2')
    expect(byLabel['Toggle Inspector'].accelerator).toBe('CmdOrCtrl+I')
    expect(byLabel['Command Palette'].accelerator).toBe('CmdOrCtrl+K')
    expect(byLabel['Toggle Sidebar'].accelerator).toBe('CmdOrCtrl+Alt+S')
    expect(items.filter((i) => i.accelerator).every((i) => i.registerAccelerator === false)).toBe(
      true
    )
    ;(byLabel['Desktop'].click as () => void)()
    expect(send).toHaveBeenCalledWith('view:desktop')
  })
})

describe('prefs: view and window size', () => {
  it('accepts a valid view and size and rejects the rest', () => {
    const p = applyPrefsPatch(defaultPrefs(), {
      view: 'desktop',
      windowBounds: { width: 1400, height: 900 }
    })
    expect(p.view).toBe('desktop')
    expect(p.windowBounds).toEqual({ width: 1400, height: 900 })
    const bad = applyPrefsPatch(p, { view: 'other', windowBounds: { width: 5, height: 900 } })
    expect(bad.view).toBe('desktop')
    expect(bad.windowBounds).toEqual({ width: 1400, height: 900 })
  })
})
