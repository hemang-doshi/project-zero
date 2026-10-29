import { ipcMain, type BrowserWindow } from 'electron'
import { randomUUID } from 'node:crypto'
import {
  validateOp,
  type ArtworkPayload,
  type CommandPayload,
  type DevicesListPayload,
  type DevicesListResult,
  type ProjectPayload,
  type ProjectListItem,
  type SkillsDiscoverPayload,
  type SkillsDiscoverResult,
  type TelemetrySample
} from '../shared/ipc'
import { applyPrefsPatch, type Prefs } from './prefs'
import { artworkDataUrl } from './artwork-image'
import { searchSkillsCatalog, type CatalogSkill } from './skills-catalog'
import type { CockpitModel, ModelUpdate } from './cockpit-model'
import {
  AgentWatches,
  agentCommand,
  isAgentCommandOp,
  listAgents,
  listSessions,
  sessionEvents
} from './agents-client'

export type PrefsStoreLike = {
  load(): Prefs
  save(prefs: Prefs): void
}

export type SocketDeps = {
  socketPath: string
  fetchSnapshot: (socketPath: string, opts?: { path?: string }) => Promise<unknown>
  postCommand: (socketPath: string, body: unknown) => Promise<unknown>
  store: PrefsStoreLike
  pickImage: () => Promise<string | null>
  sampleTelemetry: () => Promise<TelemetrySample>
  listDevices: (refreshBt: boolean) => Promise<DevicesListResult>
  discoverSkills: (refresh: boolean) => Promise<SkillsDiscoverResult>
  searchSkills?: (query: string) => Promise<CatalogSkill[]>
  agentWatches?: AgentWatches
}

let activeWatches: AgentWatches | null = null

export function registerIpcHandlers(deps: SocketDeps): void {
  activeWatches = deps.agentWatches ?? new AgentWatches(deps.socketPath)
  const invoke = createDispatch({ ...deps, agentWatches: activeWatches })
  ipcMain.handle('zero:invoke', (_event, op: unknown, payload: unknown) => invoke(op, payload))
}

export function attachCockpitPush(model: CockpitModel, win: BrowserWindow): void {
  model.subscribe((u: ModelUpdate) => {
    if (!win.isDestroyed()) win.webContents.send('zero:cockpit', u)
  })
}

// Streams started by agents.watch push on zero:agents; closing the window
// stops every watch (and thereby every daemon connection).
export function attachAgentsPush(
  win: BrowserWindow,
  watches: AgentWatches | null = activeWatches
): void {
  if (!watches) return
  watches.setSink((m) => {
    if (!win.isDestroyed()) win.webContents.send('zero:agents', m)
  })
  win.once('closed', () => {
    watches.setSink(null)
    watches.closeAll()
  })
  // A reload or navigation discards the renderer's watch ids: reap them.
  win.webContents.on(
    'did-start-navigation',
    (details: { isMainFrame?: boolean; isSameDocument?: boolean }) => {
      if (details.isMainFrame === true && details.isSameDocument !== true) watches.closeAll()
    }
  )
  win.webContents.on('render-process-gone', () => watches.closeAll())
}

function projectPath(id: string): string {
  return `/v0.1/projects/${encodeURIComponent(id)}`
}

function projectList(value: unknown): ProjectListItem[] {
  if (typeof value !== 'object' || value === null) {
    throw new Error('Malformed projects response')
  }
  const raw = (value as { projects?: unknown }).projects
  if (raw === null) return [] // Go encodes a nil slice as null for a valid empty registry.
  if (!Array.isArray(raw)) throw new Error('Malformed projects response')
  const projects = raw
  if (projects.length > 500) throw new Error('Projects response too large')
  return projects.flatMap((project) => {
    if (typeof project !== 'object' || project === null) throw new Error('Malformed project row')
    const row = project as Record<string, unknown>
    if (
      typeof row.id !== 'string' ||
      !row.id ||
      typeof row.name !== 'string' ||
      typeof row.path !== 'string'
    ) {
      throw new Error('Malformed project row')
    }
    return row.removed === true ? [] : [{ id: row.id, name: row.name, path: row.path }]
  })
}

function buildCommand(
  op: string,
  body?: Record<string, unknown>
): { id: string; op: string; body: Record<string, unknown> } {
  return { id: randomUUID(), op, body: body ?? {} }
}

export function createDispatch(
  deps: SocketDeps
): (op: unknown, payload?: unknown) => Promise<unknown> {
  // The daemon caches artwork by content digest (entities kind='artwork'); the
  // cockpit display projection deliberately omits the blob, so this op reads
  // the evidence route and converts RGB565 to a PNG data URL. Any daemon error
  // or malformed asset fails soft to dataUrl null (honest no-cover render).
  const artworkFetch = async (payload: unknown): Promise<unknown> => {
    const { id } = (payload ?? {}) as Partial<ArtworkPayload>
    if (typeof id !== 'string' || !/^[0-9a-f]{8,64}$/i.test(id)) {
      throw new Error('Malformed artwork payload')
    }
    try {
      const asset = await deps.fetchSnapshot(deps.socketPath, { path: `/v0.1/artwork/${id}` })
      const root =
        typeof asset === 'object' && asset !== null ? (asset as Record<string, unknown>) : {}
      const artwork =
        typeof root['artwork'] === 'object' && root['artwork'] !== null
          ? (root['artwork'] as Record<string, unknown>)
          : {}
      const rgb565 = typeof artwork['rgb565'] === 'string' ? artwork['rgb565'] : null
      return { dataUrl: rgb565 !== null ? artworkDataUrl(rgb565) : null }
    } catch {
      return { dataUrl: null }
    }
  }
  const watches = deps.agentWatches ?? new AgentWatches(deps.socketPath)
  const record = (payload: unknown): Record<string, unknown> => {
    if (payload === undefined || payload === null) return {}
    if (typeof payload !== 'object' || Array.isArray(payload))
      throw new Error('Malformed agents payload')
    return payload as Record<string, unknown>
  }
  const nonNegInt = (v: unknown, max = Number.MAX_SAFE_INTEGER): number | undefined => {
    if (v === undefined) return undefined
    if (typeof v !== 'number' || !Number.isInteger(v) || v < 0 || v > max)
      throw new Error('Malformed agents payload')
    return v
  }
  const sessionId = (v: unknown): string => {
    if (typeof v !== 'string' || v === '' || v.length > 200)
      throw new Error('Malformed agents payload')
    return v
  }
  const agentsOp = async (op: string, payload: unknown): Promise<unknown> => {
    const p = record(payload)
    switch (op) {
      case 'agents.list':
        return { agents: await listAgents(deps.socketPath) }
      case 'agents.sessions': {
        const { project, cursor } = p
        if (
          (project !== undefined && typeof project !== 'string') ||
          (cursor !== undefined && typeof cursor !== 'string')
        )
          throw new Error('Malformed agents payload')
        return listSessions(deps.socketPath, {
          project: project as string | undefined,
          cursor: cursor as string | undefined,
          limit: nonNegInt(p.limit, 500)
        })
      }
      case 'agents.events':
        return {
          events: await sessionEvents(
            deps.socketPath,
            sessionId(p.session),
            nonNegInt(p.after) ?? 0,
            nonNegInt(p.limit, 1000)
          )
        }
      case 'agents.command': {
        if (!isAgentCommandOp(p.op)) throw new Error('Unknown agent op')
        const body = p.body === undefined ? {} : p.body
        if (typeof body !== 'object' || body === null || Array.isArray(body))
          throw new Error('Malformed agents payload')
        if (p.id !== undefined && (typeof p.id !== 'string' || p.id === '' || p.id.length > 128))
          throw new Error('Malformed agents payload')
        return agentCommand(
          deps.socketPath,
          p.op,
          body as Record<string, unknown>,
          p.id as string | undefined
        )
      }
      case 'agents.watch': {
        const session = p.session === undefined ? undefined : sessionId(p.session)
        return { watch: watches.watch(session, nonNegInt(p.after) ?? 0) }
      }
      case 'agents.unwatch': {
        if (typeof p.watch !== 'string') throw new Error('Malformed agents payload')
        return { stopped: watches.unwatch(p.watch) }
      }
      default:
        throw new Error('Unknown op')
    }
  }
  return async (op: unknown, payload?: unknown): Promise<unknown> => {
    if (typeof op !== 'string' || !validateOp(op)) throw new Error('Unknown op')
    switch (op) {
      case 'agents.list':
      case 'agents.sessions':
      case 'agents.events':
      case 'agents.command':
      case 'agents.watch':
      case 'agents.unwatch':
        return agentsOp(op, payload)
      case 'prefs.get':
        return deps.store.load()
      case 'prefs.set': {
        const next = applyPrefsPatch(deps.store.load(), payload)
        deps.store.save(next)
        return next
      }
      case 'wallpaper.pick':
        return deps.pickImage()
      case 'snapshot.fetch':
        return deps.fetchSnapshot(deps.socketPath)
      case 'command.send': {
        const { op: commandOp, body } = (payload ?? {}) as Partial<CommandPayload>
        if (typeof commandOp !== 'string') throw new Error('Malformed command payload')
        return deps.postCommand(deps.socketPath, buildCommand(commandOp, body))
      }
      case 'project.get': {
        const { id } = (payload ?? {}) as Partial<ProjectPayload>
        if (typeof id !== 'string') throw new Error('Malformed project payload')
        return deps.fetchSnapshot(deps.socketPath, { path: projectPath(id) })
      }
      case 'projects.list':
        return projectList(await deps.fetchSnapshot(deps.socketPath, { path: '/v0.1/projects' }))
      case 'telemetry.sample':
        return deps.sampleTelemetry()
      case 'devices.list': {
        const { refreshBt } = (payload ?? {}) as Partial<DevicesListPayload>
        return deps.listDevices(refreshBt === true)
      }
      case 'artwork.fetch':
        return artworkFetch(payload)
      case 'skills.discover': {
        // Live skill grid: a local filesystem scan, never the daemon. The
        // discoverer itself fail-softs, but the IPC boundary double-guards so
        // a throwing injection can never surface as an IPC rejection.
        const { refresh } = (payload ?? {}) as Partial<SkillsDiscoverPayload>
        try {
          return await deps.discoverSkills(refresh === true)
        } catch {
          return {
            ok: false,
            groups: [],
            selfLearnt: [],
            note: 'Skill discovery failed; the vial grid is honestly empty.'
          } satisfies SkillsDiscoverResult
        }
      }
      case 'skills.search': {
        if (
          typeof payload !== 'object' ||
          payload === null ||
          Array.isArray(payload) ||
          Object.keys(payload).length !== 1
        )
          throw new Error('Malformed catalog query')
        const query = (payload as { query?: unknown }).query
        if (typeof query !== 'string' || query.trim().length < 2 || query.length > 80) {
          throw new Error('Malformed catalog query')
        }
        return (deps.searchSkills ?? searchSkillsCatalog)(query.trim())
      }
    }
  }
}
