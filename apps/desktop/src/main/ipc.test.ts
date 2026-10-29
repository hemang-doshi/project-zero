import { describe, expect, it, vi } from 'vitest'
import * as fs from 'node:fs'
import { EventEmitter } from 'node:events'
import * as os from 'node:os'
import * as path from 'node:path'
import { attachAgentsPush, createDispatch, type SocketDeps } from './ipc'
import { AgentWatches, type AgentEvent, type AgentStreamFns } from './agents-client'
import { defaultPrefs, type Prefs } from './prefs'
import { PrefsStore } from './prefs'
import type { DevicesListResult, TelemetrySample } from '../shared/ipc'

const TELEMETRY_SAMPLE: TelemetrySample = {
  cpu: null,
  memory: null,
  io: null,
  net: null,
  gpu: null
}

const deps = (): SocketDeps => ({
  socketPath: '/tmp/no-such-test.sock',
  fetchSnapshot: vi.fn(() => Promise.resolve({})),
  postCommand: vi.fn(() => Promise.resolve({})),
  store: new PrefsStore(fs.mkdtempSync(path.join(os.tmpdir(), 'zero-ipc-prefs-'))),
  pickImage: vi.fn(() => Promise.resolve(null)),
  sampleTelemetry: vi.fn(() => Promise.resolve(TELEMETRY_SAMPLE)),
  listDevices: vi.fn((): Promise<DevicesListResult> =>
    Promise.resolve({ devices: [], note: 'No local USB or Bluetooth devices seen.' })
  ),
  discoverSkills: vi.fn(() => Promise.resolve({ ok: true, groups: [], selfLearnt: [], note: null }))
})

describe('projects.list', () => {
  it('reads only the registered-project endpoint and returns bounded active fields', async () => {
    const d = deps()
    d.fetchSnapshot = vi.fn(async () => ({
      projects: [
        { id: 'p1', name: 'Zero', path: '/code/zero', aliases: ['secret'] },
        { id: 'p2', name: 'Old', path: '/code/old', removed: true }
      ]
    }))
    const invoke = createDispatch(d)
    await expect(invoke('projects.list')).resolves.toEqual([
      { id: 'p1', name: 'Zero', path: '/code/zero' }
    ])
    expect(d.fetchSnapshot).toHaveBeenCalledWith(d.socketPath, { path: '/v0.1/projects' })
  })

  it('rejects malformed responses rather than inventing an empty list', async () => {
    const d = deps()
    d.fetchSnapshot = vi.fn(async () => ({ projects: [{ id: 'p1', name: 'Zero' }] }))
    await expect(createDispatch(d)('projects.list')).rejects.toThrow('Malformed project row')
  })

  it('accepts a daemon nil slice as an empty registered-project list', async () => {
    const d = deps()
    d.fetchSnapshot = vi.fn(async () => ({ projects: null }))
    await expect(createDispatch(d)('projects.list')).resolves.toEqual([])
  })
})

describe('skills.search', () => {
  it('uses a bounded, read-only catalog query and rejects extra payload fields', async () => {
    const d = deps()
    const candidate = {
      id: 'owner/repo@skill',
      source: 'owner/repo',
      skill: 'skill',
      url: 'https://skills.sh/owner/repo/skill',
      installs: '10'
    }
    d.searchSkills = vi.fn(async () => [candidate])
    const invoke = createDispatch(d)
    await expect(invoke('skills.search', { query: '  react  ' })).resolves.toEqual([candidate])
    expect(d.searchSkills).toHaveBeenCalledWith('react')
    await expect(invoke('skills.search', { query: 'react', shell: true })).rejects.toThrow(
      'Malformed catalog query'
    )
    await expect(invoke('skills.search', { query: 'x' })).rejects.toThrow('Malformed catalog query')
    expect(d.searchSkills).toHaveBeenCalledTimes(1)
  })
})

describe('removed provider ops', () => {
  it.each([
    'codex.connect',
    'codex.send',
    'codex.thread.get',
    'ocp.connect',
    'ocp.thread.prepare',
    'prompt.submit',
    'prompt.decide',
    'conversation.new',
    'provider.permission.decide'
  ])('%s is no longer an op', async (op) => {
    await expect(createDispatch(deps())(op, {})).rejects.toThrow('Unknown op')
  })
})

describe('prefs ops', () => {
  it('returns the stored prefs on prefs.get without daemon contact', async () => {
    const d = deps()
    d.store.save({ ...defaultPrefs(), wallpaper: { kind: 'cream', mode: 'cover' } })
    const invoke = createDispatch(d)
    const p = (await invoke('prefs.get')) as Prefs
    expect(p.version).toBe(1)
    expect(p.theme).toBe('light')
    expect(p.wallpaper).toEqual({ kind: 'cream', mode: 'cover' })
    expect(d.fetchSnapshot).not.toHaveBeenCalled()
  })
  it('persists a patch so a later get reflects it', async () => {
    const d = deps()
    const invoke = createDispatch(d)
    await invoke('prefs.set', {
      theme: 'dark',
      icons: { 'icon-desk': { x: 40, y: 44 } },
      windows: { network: { x: 0, y: 0, w: 560, h: 480 } }
    })
    const p = (await invoke('prefs.get')) as Prefs
    expect(p.theme).toBe('dark')
    expect(p.icons['icon-desk']).toEqual({ x: 40, y: 44 })
    expect(p.windows.network).toEqual({ x: 0, y: 0, w: 560, h: 480 })
    expect(p.windows.desk).toEqual(defaultPrefs().windows.desk)
  })
  it('rejects a wholly malformed set payload and leaves prefs.json intact', async () => {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'zero-ipc-prefs-'))
    const store = new PrefsStore(dir)
    store.save(defaultPrefs())
    const d: SocketDeps = {
      socketPath: '/tmp/no-such-test.sock',
      fetchSnapshot: vi.fn(() => Promise.resolve({})),
      postCommand: vi.fn(() => Promise.resolve({})),
      store,
      pickImage: vi.fn(() => Promise.resolve(null)),
      sampleTelemetry: vi.fn(() => Promise.resolve(TELEMETRY_SAMPLE)),
      listDevices: vi.fn(() => Promise.resolve({ devices: [], note: null })),
      discoverSkills: vi.fn(() =>
        Promise.resolve({ ok: true, groups: [], selfLearnt: [], note: null })
      )
    }
    const invoke = createDispatch(d)
    await expect(invoke('prefs.set', 'nonsense')).rejects.toThrow('Malformed prefs payload')
    expect(fs.readFileSync(path.join(dir, 'prefs.json'), 'utf8')).toContain('"version": 1')
  })
  it('drops malformed individual fields but keeps valid ones (fail-soft)', async () => {
    const d = deps()
    const invoke = createDispatch(d)
    await invoke('prefs.set', {
      wallpaper: { kind: 'nope' },
      icons: { 'icon-desk': { x: 8, y: 9 } }
    })
    const p = (await invoke('prefs.get')) as Prefs
    expect(p.wallpaper.kind).toBe('dotted-green')
    expect(p.icons['icon-desk']).toEqual({ x: 8, y: 9 })
  })
})

describe('wallpaper.pick', () => {
  it('returns the picked image path from the injected dialog and touches no socket', async () => {
    const d = deps()
    d.pickImage = vi.fn(() => Promise.resolve('/Users/x/w.png'))
    const invoke = createDispatch(d)
    await expect(invoke('wallpaper.pick')).resolves.toBe('/Users/x/w.png')
    expect(d.pickImage).toHaveBeenCalledOnce()
    expect(d.fetchSnapshot).not.toHaveBeenCalled()
  })
  it('returns null when the dialog is canceled', async () => {
    const d = deps()
    d.pickImage = vi.fn(() => Promise.resolve(null))
    const invoke = createDispatch(d)
    await expect(invoke('wallpaper.pick')).resolves.toBeNull()
  })
})

describe('telemetry.sample', () => {
  it('answers with the injected local sampler payload without daemon contact', async () => {
    const d = deps()
    const invoke = createDispatch(d)
    await expect(invoke('telemetry.sample')).resolves.toBe(TELEMETRY_SAMPLE)
    expect(d.sampleTelemetry).toHaveBeenCalledOnce()
    expect(d.fetchSnapshot).not.toHaveBeenCalled()
  })
})

describe('devices.list', () => {
  it('answers with the injected lister payload without daemon contact', async () => {
    const d = deps()
    const payload: DevicesListResult = {
      devices: [
        {
          id: 'usb-1-2-3',
          name: 'Gaming Keyboard',
          transport: 'usb',
          kind: 'keyboard',
          vendor: 'BY Tech'
        }
      ],
      note: null
    }
    d.listDevices = vi.fn(() => Promise.resolve(payload))
    const invoke = createDispatch(d)
    await expect(invoke('devices.list')).resolves.toBe(payload)
    expect(d.listDevices).toHaveBeenCalledWith(false)
    expect(d.fetchSnapshot).not.toHaveBeenCalled()
  })

  it('passes an explicit Bluetooth refresh through, defaults to cached', async () => {
    const d = deps()
    d.listDevices = vi.fn(() => Promise.resolve({ devices: [], note: null }))
    const invoke = createDispatch(d)
    await invoke('devices.list', { refreshBt: true })
    await invoke('devices.list', {})
    await invoke('devices.list', { refreshBt: 'yes' })
    expect(d.listDevices).toHaveBeenNthCalledWith(1, true)
    expect(d.listDevices).toHaveBeenNthCalledWith(2, false)
    expect(d.listDevices).toHaveBeenNthCalledWith(3, false)
  })
})

const ARTWORK_BYTES = Buffer.alloc(2048)
ARTWORK_BYTES[0] = 0xff
ARTWORK_BYTES[1] = 0xff

describe('artwork.fetch', () => {
  it('fetches the daemon asset route and converts RGB565 to a PNG data URL', async () => {
    const d = deps()
    d.fetchSnapshot = vi.fn(() =>
      Promise.resolve({
        version: '0.2',
        id: 'a'.repeat(64),
        artwork: { rgb565: ARTWORK_BYTES.toString('base64') }
      })
    )
    const invoke = createDispatch(d)
    const result = (await invoke('artwork.fetch', { id: 'a'.repeat(64) })) as {
      dataUrl: string | null
    }
    expect(d.fetchSnapshot).toHaveBeenCalledWith('/tmp/no-such-test.sock', {
      path: '/v0.1/artwork/' + 'a'.repeat(64)
    })
    expect(result.dataUrl?.startsWith('data:image/png;base64,iVBOR')).toBe(true)
  })

  it('fails soft to a null data URL when the daemon rejects the digest', async () => {
    const d = deps()
    d.fetchSnapshot = vi.fn(() => Promise.reject(new Error('Cockpit snapshot rejected (400)')))
    const invoke = createDispatch(d)
    await expect(invoke('artwork.fetch', { id: 'a'.repeat(64) })).resolves.toEqual({
      dataUrl: null
    })
  })

  it('returns a null data URL when the asset lacks valid RGB565 bytes', async () => {
    const d = deps()
    d.fetchSnapshot = vi.fn(() => Promise.resolve({ version: '0.2', artwork: { rgb565: 'AAAA' } }))
    const invoke = createDispatch(d)
    await expect(invoke('artwork.fetch', { id: 'a'.repeat(64) })).resolves.toEqual({
      dataUrl: null
    })
  })

  it('rejects malformed ids without contacting the daemon', async () => {
    const d = deps()
    const invoke = createDispatch(d)
    await expect(invoke('artwork.fetch', { id: 'not hex!' })).rejects.toThrow(
      'Malformed artwork payload'
    )
    await expect(invoke('artwork.fetch', {})).rejects.toThrow('Malformed artwork payload')
    expect(d.fetchSnapshot).not.toHaveBeenCalled()
  })
})

describe('skills.discover', () => {
  const payload = {
    ok: true,
    groups: [
      {
        id: 'gstack',
        name: 'Gstack',
        color: '#10B981',
        glyph: 'flask' as const,
        skills: [{ id: 'browse', name: 'Browse', source: 'installed' as const, pluginId: 'gstack' }]
      }
    ],
    selfLearnt: [],
    note: null
  }
  const withDiscoverer = (
    discoverSkills: (refresh: boolean) => Promise<typeof payload>
  ): SocketDeps => {
    const d = deps()
    d.discoverSkills = discoverSkills
    return d
  }
  it('answers with the injected discoverer payload without daemon contact', async () => {
    const discoverSkills = vi.fn(() => Promise.resolve(payload))
    const d = withDiscoverer(discoverSkills)
    const invoke = createDispatch(d)
    await expect(invoke('skills.discover')).resolves.toBe(payload)
    expect(discoverSkills).toHaveBeenCalledWith(false)
    expect(d.fetchSnapshot).not.toHaveBeenCalled()
  })
  it('passes an explicit refresh through, defaults to cached', async () => {
    const discoverSkills = vi.fn(() => Promise.resolve(payload))
    const invoke = createDispatch(withDiscoverer(discoverSkills))
    await invoke('skills.discover', { refresh: true })
    await invoke('skills.discover', {})
    await invoke('skills.discover', { refresh: 'yes' })
    expect(discoverSkills).toHaveBeenNthCalledWith(1, true)
    expect(discoverSkills).toHaveBeenNthCalledWith(2, false)
    expect(discoverSkills).toHaveBeenNthCalledWith(3, false)
  })
  it('fail-softs to honest empty when the discoverer rejects, never throws', async () => {
    const invoke = createDispatch(withDiscoverer(() => Promise.reject(new Error('disk gone'))))
    const result = (await invoke('skills.discover')) as {
      ok: boolean
      groups: unknown[]
      selfLearnt: unknown[]
      note: unknown
    }
    expect(result.ok).toBe(false)
    expect(result.groups).toEqual([])
    expect(result.selfLearnt).toEqual([])
    expect(typeof result.note).toBe('string')
  })
})

describe('agents ops', () => {
  const event: AgentEvent = {
    session: 's1',
    seq: 1,
    kind: 'unknown',
    time: 't',
    data: { type: 'x' }
  }
  function fakeFns(): {
    fns: AgentStreamFns
    emits: Array<(e: AgentEvent) => void>
    stops: number[]
  } {
    const emits: Array<(e: AgentEvent) => void> = []
    const stops: number[] = []
    const fns = {
      streamSession: (_s: string, _id: string, _a: number, cb: (e: AgentEvent) => void) => {
        emits.push(cb)
        return () => stops.push(emits.length)
      },
      streamSessionList: () => () => stops.push(-1)
    } as unknown as AgentStreamFns
    return { fns, emits, stops }
  }

  it('agents.command rejects ops outside allowlist', async () => {
    const d = deps()
    const invoke = createDispatch(d)
    await expect(invoke('agents.command', { op: 'cockpit.reset' })).rejects.toThrow(
      'Unknown agent op'
    )
    await expect(invoke('agents.command', { op: 'agent.prompt\n' })).rejects.toThrow(
      'Unknown agent op'
    )
    await expect(invoke('agents.command', {})).rejects.toThrow('Unknown agent op')
    expect(d.postCommand).not.toHaveBeenCalled()
  })

  it('agents.watch pushes zero:agents events', async () => {
    const { fns, emits, stops } = fakeFns()
    const watches = new AgentWatches('/tmp/none.sock', fns)
    const send = vi.fn()
    let onClosed = (): void => {}
    const wc = new EventEmitter() as EventEmitter & { send: typeof send }
    wc.send = send
    const win = {
      isDestroyed: () => false,
      webContents: wc,
      once: (_n: string, cb: () => void) => (onClosed = cb)
    }
    attachAgentsPush(win as never, watches)
    const d = deps()
    d.agentWatches = watches
    const invoke = createDispatch(d)
    const { watch } = (await invoke('agents.watch', { session: 's1', after: 0 })) as {
      watch: string
    }
    emits[0](event)
    expect(send).toHaveBeenCalledWith('zero:agents', { type: 'event', watch, event })
    await expect(invoke('agents.unwatch', { watch })).resolves.toEqual({ stopped: true })
    expect(stops).toEqual([1])
    const second = (await invoke('agents.watch', { session: 's1' })) as { watch: string }
    onClosed() // window closes -> all watches stop
    expect(stops).toEqual([1, 2])
    await expect(invoke('agents.unwatch', second)).resolves.toEqual({ stopped: false })
  })

  it('reload, navigation and renderer crash reap watches', async () => {
    const { fns, stops } = fakeFns()
    const watches = new AgentWatches('/tmp/none.sock', fns)
    const wc = new EventEmitter() as EventEmitter & { send: () => void }
    wc.send = () => {}
    attachAgentsPush(
      { isDestroyed: () => false, webContents: wc, once: () => {} } as never,
      watches
    )
    const d = deps()
    d.agentWatches = watches
    const invoke = createDispatch(d)
    await invoke('agents.watch', { session: 's1' })
    wc.emit('did-start-navigation', { isMainFrame: false })
    wc.emit('did-start-navigation', { isMainFrame: true, isSameDocument: true })
    expect(stops).toEqual([])
    wc.emit('did-start-navigation', { isMainFrame: true, isSameDocument: false })
    expect(stops).toEqual([1])
    await invoke('agents.watch', { session: 's1' })
    wc.emit('render-process-gone', {}, { reason: 'crashed' })
    expect(stops).toEqual([1, 2])
  })

  it('agents.events validates the session id', async () => {
    await expect(createDispatch(deps())('agents.events', { after: 1 })).rejects.toThrow(
      'Malformed agents payload'
    )
  })
})
