import { create } from 'zustand'

export type View = 'zerobot' | 'desktop'

type ViewState = { view: View; loaded: boolean; setView: (view: View) => void }

// Which top-level view the main window shows. Zero Bot is the default; the
// last choice persists in the existing prefs store.
export const useView = create<ViewState>((set) => ({
  view: 'zerobot',
  loaded: false,
  setView: (view) => {
    set({ view, loaded: true })
    void window.zero.invoke('prefs.set', { view }).catch(() => undefined)
  }
}))

export async function hydrateView(): Promise<void> {
  try {
    const prefs = (await window.zero.invoke('prefs.get')) as { view?: unknown } | null
    useView.setState({ view: prefs?.view === 'desktop' ? 'desktop' : 'zerobot', loaded: true })
  } catch {
    useView.setState({ loaded: true })
  }
}
