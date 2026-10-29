import { createStore, type StoreApi } from 'zustand/vanilla'
import { useStore } from 'zustand'
import type { ProjectListItem } from '../../../shared/ipc'
import type { AdapterState, SessionRecord } from '../../../shared/agent-events'
import { createDaemonApi, type DaemonApi } from './daemon'
import { EMPTY_TRANSCRIPT, applyAcpUpdate, type TranscriptState } from './acp.reducer'

export type SendAttachment = {
  type: 'image' | 'resource_link'
  uri?: string
  mimeType?: string
  name?: string
  data?: string // base64
}
export type SessionView = { transcript: TranscriptState; loading: boolean }
export type PendingSend = {
  text: string
  attachments: SendAttachment[]
  hold?: string
  categories?: string[]
}
export type ZeroBotState = {
  daemon: 'connecting' | 'ok' | 'unreachable'
  adapters: AdapterState[]
  sessions: SessionRecord[]
  projects: ProjectListItem[]
  selected: string | null
  views: Record<string, SessionView>
  pending: Record<string, PendingSend | undefined>
  /** One specific reason per session ('' = not tied to a session). */
  notice: Record<string, string | undefined>
  unread: Record<string, boolean>
}
export type ZeroBotActions = {
  start(): () => void
  /** Retry the daemon connection now instead of waiting for the backoff timer. */
  reconnect(): void
  select(id: string | null): Promise<void>
  newThread(project?: string): Promise<void>
  send(text: string, attachments?: SendAttachment[]): Promise<void>
  stop(): Promise<void>
  answerPermission(request: string, option: string, remember?: 'project'): Promise<void>
  answerHold(hold: string, decision: 'send_once' | 'cancel'): Promise<void>
  setConfig(option: string, value: string): Promise<void>
  retryAdapter(name: string): Promise<void>
  login(name: string): Promise<void>
  rename(id: string, title: string): Promise<void>
  remove(id: string): Promise<void>
}

type Schedule = (fn: () => void, ms: number) => () => void
const PAGE = 1000
const MAX_PAGES = 50
const RETRY_MIN_MS = 1_000
const RETRY_MAX_MS = 30_000

const defaultSchedule: Schedule = (fn, ms) => {
  const t = setTimeout(fn, ms)
  return () => clearTimeout(t)
}

// The daemon prefixes errors with a class ("VALIDATION: ..."); Electron wraps
// them again. Users see only the specific reason.
export function reasonOf(e: unknown): string {
  const raw = e instanceof Error ? e.message : String(e)
  const m =
    /(?:VALIDATION|CONFLICT|AUTHORIZATION|UNAVAILABLE|NOT_FOUND|INTERNAL):\s*([\s\S]*)$/.exec(raw)
  return (m?.[1] ?? raw).trim() || 'Request failed'
}

const label = (name: string): string => name.charAt(0).toUpperCase() + name.slice(1)

function sortSessions(list: SessionRecord[]): SessionRecord[] {
  return list.slice().sort((a, b) => (a.updated < b.updated ? 1 : a.updated > b.updated ? -1 : 0))
}

export function createZeroBotStore(
  api: DaemonApi,
  opts: { schedule?: Schedule } = {}
): { store: StoreApi<ZeroBotState>; actions: ZeroBotActions } {
  const schedule = opts.schedule ?? defaultSchedule
  const store = createStore<ZeroBotState>(() => ({
    daemon: 'connecting',
    adapters: [],
    sessions: [],
    projects: [],
    selected: null,
    views: {},
    pending: {},
    notice: {},
    unread: {}
  }))
  const { getState: get, setState: set } = store
  const patch = <K extends 'pending' | 'notice' | 'unread'>(
    key: K,
    id: string,
    value: ZeroBotState[K][string]
  ): void => {
    set((s) => ({ [key]: { ...s[key], [id]: value } }) as Partial<ZeroBotState>)
  }
  let stopSession: (() => void) | null = null
  let reload: (() => void) | null = null
  let selectToken = 0

  const refreshAdapters = async (): Promise<void> => {
    try {
      set({ adapters: await api.agents() })
    } catch {
      // The list stream's retry loop reports an unreachable daemon.
    }
  }

  const upsert = (rec: SessionRecord): void => {
    set((s) => {
      const prev = s.sessions.find((x) => x.id === rec.id)
      const changed = prev !== undefined && prev.updated !== rec.updated
      return {
        sessions: sortSessions([...s.sessions.filter((x) => x.id !== rec.id), rec]),
        unread: changed && s.selected !== rec.id ? { ...s.unread, [rec.id]: true } : s.unread
      }
    })
  }

  const start = (): (() => void) => {
    let stopped = false
    let stopList: (() => void) | null = null
    let cancelRetry: (() => void) | null = null
    let delay = RETRY_MIN_MS
    const retry = (): void => {
      if (stopped) return
      set({ daemon: 'unreachable' })
      cancelRetry?.()
      cancelRetry = schedule(() => void load(), delay)
      delay = Math.min(delay * 2, RETRY_MAX_MS)
    }
    const load = async (): Promise<void> => {
      try {
        const [adapters, list, projects] = await Promise.all([
          api.agents(),
          api.sessions({ limit: 200 }),
          api.projects().catch(() => [] as ProjectListItem[])
        ])
        if (stopped) return
        set({ daemon: 'ok', adapters, sessions: sortSessions(list.sessions), projects })
        delay = RETRY_MIN_MS
        stopList?.()
        stopList = await api.watchList(upsert, retry)
        if (stopped) stopList()
      } catch {
        retry()
      }
    }
    reload = () => {
      delay = RETRY_MIN_MS
      cancelRetry?.()
      void load()
    }
    void load()
    return () => {
      stopped = true
      reload = null
      cancelRetry?.()
      stopList?.()
      stopSession?.()
      stopSession = null
    }
  }

  const apply = (id: string, mutate: (t: TranscriptState) => TranscriptState): void => {
    set((s) => {
      const view = s.views[id] ?? { transcript: EMPTY_TRANSCRIPT, loading: false }
      return { views: { ...s.views, [id]: { ...view, transcript: mutate(view.transcript) } } }
    })
  }

  const select = async (id: string | null): Promise<void> => {
    const token = (selectToken += 1)
    stopSession?.()
    stopSession = null
    set((s) => ({
      selected: id,
      unread: id ? { ...s.unread, [id]: false } : s.unread
    }))
    if (id === null) return
    set((s) => ({
      views: {
        ...s.views,
        [id]: { transcript: s.views[id]?.transcript ?? EMPTY_TRANSCRIPT, loading: true }
      }
    }))
    try {
      for (let page = 0; page < MAX_PAGES; page += 1) {
        const after = get().views[id]?.transcript.lastSeq ?? 0
        const events = await api.events(id, after, PAGE)
        if (token !== selectToken) return
        events.forEach((e) => apply(id, (t) => applyAcpUpdate(t, e)))
        if (events.length < PAGE) break
      }
      const stop = await api.watchSession(
        id,
        get().views[id]?.transcript.lastSeq ?? 0,
        (e) => apply(id, (t) => applyAcpUpdate(t, e)),
        () => patch('notice', id, 'This thread is no longer available')
      )
      if (token !== selectToken) stop()
      else stopSession = stop
    } catch (e) {
      if (token === selectToken) patch('notice', id, reasonOf(e))
    } finally {
      if (token === selectToken) {
        set((s) => ({ views: { ...s.views, [id]: { ...s.views[id], loading: false } } }))
      }
    }
  }

  const newThread = async (project?: string): Promise<void> => {
    const s = get()
    const chosen =
      project ?? s.sessions.find((x) => x.id === s.selected)?.project ?? s.projects[0]?.id
    if (!chosen) {
      patch('notice', '', 'Register a project in Zero to start a thread')
      return
    }
    try {
      const r = (await api.command('agent.session.new', { project: chosen })) as { session: string }
      patch('notice', '', undefined)
      const list = await api.sessions({ limit: 200 })
      set({ sessions: sortSessions(list.sessions) })
      await select(r.session)
    } catch (e) {
      patch('notice', '', reasonOf(e))
    }
  }

  // The adapter a session runs on, as a specific reason when it cannot take a prompt.
  const blockedReason = (id: string): string | null => {
    const s = get()
    const rec = s.sessions.find((x) => x.id === id)
    const ad = s.adapters.find((a) => a.name === rec?.adapter)
    if (!ad) return null
    if (ad.status === 'failed')
      return `${label(ad.name)} is unavailable — ${ad.reason || 'failed to start'}`
    if (ad.status === 'auth_required') return `Sign in to ${label(ad.name)} to continue`
    return null
  }

  const send = async (text: string, attachments: SendAttachment[] = []): Promise<void> => {
    let id = get().selected
    if (id === null) {
      await newThread()
      id = get().selected
      if (id === null) return
    }
    const blocked = blockedReason(id)
    if (blocked) {
      patch('notice', id, blocked)
      return
    }
    patch('notice', id, undefined)
    // Attachments are sent only when present, identically on the hold answer:
    // the daemon digests them, so [] versus absent would not match.
    const body: Record<string, unknown> = { session: id, text }
    if (attachments.length > 0) body.attachments = attachments
    try {
      const r = (await api.command('agent.prompt', body)) as {
        state: string
        hold?: string
        categories?: string[]
      }
      if (r.state === 'held')
        patch('pending', id, { text, attachments, hold: r.hold, categories: r.categories })
    } catch (e) {
      patch('notice', id, reasonOf(e))
    }
  }

  const answerHold = async (hold: string, decision: 'send_once' | 'cancel'): Promise<void> => {
    const id = get().selected
    if (id === null) return
    const p = get().pending[id]
    if (decision === 'send_once' && (p === undefined || p.hold !== hold)) {
      patch('notice', id, 'The held message is no longer available — edit it and send again')
      return
    }
    const body: Record<string, unknown> = {
      session: id,
      hold,
      decision,
      text: p?.hold === hold ? p.text : ''
    }
    if (p?.hold === hold && p.attachments.length > 0) body.attachments = p.attachments
    try {
      await api.command('agent.hold.answer', body)
      patch('pending', id, undefined)
    } catch (e) {
      const reason = reasonOf(e)
      if (/expired/i.test(reason)) patch('pending', id, undefined)
      patch(
        'notice',
        id,
        /expired/i.test(reason) ? 'The hold expired — send the message again' : reason
      )
    }
  }

  const command = async (
    op: Parameters<DaemonApi['command']>[0],
    body: Record<string, unknown>
  ): Promise<void> => {
    const id = get().selected ?? ''
    try {
      await api.command(op, body)
    } catch (e) {
      patch('notice', id, reasonOf(e))
    }
  }

  const actions: ZeroBotActions = {
    start,
    reconnect: () => reload?.(),
    select,
    newThread,
    send,
    answerHold,
    stop: async () => {
      const id = get().selected
      if (id) await command('agent.cancel', { session: id })
    },
    answerPermission: async (request, option, remember) => {
      const id = get().selected
      if (!id) return
      await command('agent.permission.answer', {
        session: id,
        request,
        option,
        ...(remember ? { remember } : {})
      })
    },
    setConfig: async (option, value) => {
      const id = get().selected
      if (id) await command('agent.config.set', { session: id, option, value })
    },
    retryAdapter: async (name) => {
      await command('agent.adapter.retry', { adapter: name })
      await refreshAdapters()
    },
    login: async (name) => {
      await command('agent.login', { adapter: name })
      await refreshAdapters()
    },
    rename: async (id, title) => {
      await command('agent.session.rename', { session: id, title })
    },
    remove: async (id) => {
      await command('agent.session.delete', { session: id })
      if (get().selected === id) await select(null)
      set((s) => ({ sessions: s.sessions.filter((x) => x.id !== id) }))
    }
  }
  return { store, actions }
}

export type ZeroBotController = ReturnType<typeof createZeroBotStore>

let instance: ZeroBotController | null = null
/** The app-lifetime controller, bound to the preload bridge on first use. */
export const sharedController = (): ZeroBotController =>
  (instance ??= createZeroBotStore(createDaemonApi()))

export function useZeroBot<T>(
  selector: (s: ZeroBotState) => T,
  c: ZeroBotController = sharedController()
): T {
  return useStore(c.store, selector)
}
