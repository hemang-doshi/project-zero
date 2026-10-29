import { app, shell, BrowserWindow, Menu, protocol, net, dialog } from 'electron'
import { mkdirSync } from 'node:fs'
import { join } from 'path'
import { is } from '@electron-toolkit/utils'
import { CockpitModel } from './cockpit-model'
import { fetchSnapshot, openStream, postCommand } from './socket'
import {
  registerIpcHandlers,
  attachCockpitPush,
  attachBridgePush,
  attachAgentsPush,
  bridgePair
} from './ipc'
import { PrefsStore, startupMigrate } from './prefs'
import { buildAppMenuTemplate, type MenuCommand } from './app-menu'
import { mainWindowOptions } from './window-options'
import { createWallpaperImageHandler, IMAGE_EXTENSIONS } from './wallpaper-image'
import { createSkillDiscoverer } from './skills'
import { createDeviceLister } from './devices'
import { createTelemetrySampler } from './telemetry'
import { createTray } from './tray'
import { desktopRuntimePaths } from './runtime-paths'

const development = is.dev || process.env.ZERO_DESKTOP_DEV_PROFILE === '1'
const runtimePaths = desktopRuntimePaths(process.env.HOME ?? '', development)
if (development) {
  mkdirSync(runtimePaths.userDataDir, { recursive: true })
  mkdirSync(runtimePaths.sessionDataDir, { recursive: true })
  app.setPath('userData', runtimePaths.userDataDir)
  app.setPath('sessionData', runtimePaths.sessionDataDir)
}
const { socketPath, prefsStoreDir } = runtimePaths

protocol.registerSchemesAsPrivileged([
  { scheme: 'zero-img', privileges: { standard: true, secure: true, supportFetchAPI: true } }
])

const pickImage = async (): Promise<string | null> => {
  const res = await dialog.showOpenDialog({
    filters: [{ name: 'Images', extensions: IMAGE_EXTENSIONS }],
    properties: ['openFile']
  })
  return res.canceled ? null : (res.filePaths[0] ?? null)
}

const serveWallpaperImage = createWallpaperImageHandler((fileUrl) => net.fetch(fileUrl))

function createWindow(model: CockpitModel, store: PrefsStore): void {
  const mainWindow = new BrowserWindow(mainWindowOptions(store.load().windowBounds))

  // Remember the size (debounced); the view itself persists through prefs.set.
  let resizeTimer: ReturnType<typeof setTimeout> | undefined
  mainWindow.on('resize', () => {
    clearTimeout(resizeTimer)
    resizeTimer = setTimeout(() => {
      if (mainWindow.isDestroyed() || mainWindow.isFullScreen()) return
      const [width, height] = mainWindow.getContentSize()
      store.save({ ...store.load(), windowBounds: { width, height } })
    }, 500)
  })
  mainWindow.on('closed', () => clearTimeout(resizeTimer))

  // One app-lifetime model: windows attach pushes, the tray subscribes.
  attachCockpitPush(model, mainWindow)
  attachBridgePush(bridgePair(), mainWindow)
  attachAgentsPush(mainWindow)

  mainWindow.on('ready-to-show', () => {
    mainWindow.show()
  })

  mainWindow.webContents.setWindowOpenHandler((details) => {
    shell.openExternal(details.url)
    return { action: 'deny' }
  })

  if (is.dev && process.env['ELECTRON_RENDERER_URL']) {
    mainWindow.loadURL(process.env['ELECTRON_RENDERER_URL'])
  } else {
    mainWindow.loadFile(join(__dirname, '../renderer/index.html'))
  }
}

app.whenReady().then(() => {
  protocol.handle('zero-img', serveWallpaperImage)
  const store = new PrefsStore(prefsStoreDir)
  store.save(startupMigrate(store.load()))
  // Lazy on-demand machine telemetry: the sampler only reads counters when
  // the renderer asks (at most 1 Hz), no background loop (Task 18 preserved).
  const telemetry = createTelemetrySampler()
  // Local devices: USB via fast ioreg on every list call; Bluetooth names
  // via the slow system_profiler path once per launch + explicit refresh
  // (cached inside the lister).
  const deviceLister = createDeviceLister()
  // Skill grid: one app-lifetime discoverer over the real skill roots, cached
  // per launch; the route rescans explicitly via { refresh: true }.
  const skillDiscoverer = createSkillDiscoverer()
  registerIpcHandlers({
    socketPath,
    fetchSnapshot,
    postCommand,
    store,
    pickImage,
    sampleTelemetry: () => telemetry.sample(),
    listDevices: (refreshBt: boolean) => deviceLister.list(refreshBt),
    discoverSkills: (refresh: boolean) => Promise.resolve(skillDiscoverer.discover(refresh))
  })

  // One app-lifetime CockpitModel shared by window pushes and the tray
  // companion — no second model, no second stream.
  const model = new CockpitModel(socketPath, fetchSnapshot, openStream, {
    reconnectDelayMs: 1_000,
    maxSnapshotAgeMs: 5_000,
    schedule: (fn, ms) => {
      const id = setTimeout(fn, ms)
      return () => clearTimeout(id)
    }
  })
  model.start()

  const sendMenu = (command: MenuCommand): void => {
    BrowserWindow.getFocusedWindow()?.webContents.send('zero:menu', command)
  }
  Menu.setApplicationMenu(Menu.buildFromTemplate(buildAppMenuTemplate(sendMenu, development)))

  const openDesktop = (): void => {
    const win = BrowserWindow.getAllWindows()[0]
    if (win === undefined) {
      createWindow(model, store)
      return
    }
    if (win.isMinimized()) win.restore()
    win.show()
    win.focus()
  }
  createTray(model, { openDesktop, quit: () => app.quit() })
  createWindow(model, store)

  app.on('activate', function () {
    if (BrowserWindow.getAllWindows().length === 0) createWindow(model, store)
  })
})

app.on('window-all-closed', () => {
  if (process.platform !== 'darwin') {
    app.quit()
  }
})
