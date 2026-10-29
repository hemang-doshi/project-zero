import { join } from 'node:path'
import type { BrowserWindowConstructorOptions } from 'electron'

export const DEFAULT_WINDOW = { width: 1280, height: 820 }
export const MIN_WINDOW = { width: 900, height: 600 }

// The Zero Bot window: traffic lights sit over the sidebar, which carries
// vibrancy where macOS provides it (the renderer falls back to its token fill).
export function mainWindowOptions(
  saved?: { width: number; height: number },
  platform: string = process.platform,
  preloadDir: string = __dirname
): BrowserWindowConstructorOptions {
  const size = saved ?? DEFAULT_WINDOW
  return {
    width: Math.max(size.width, MIN_WINDOW.width),
    height: Math.max(size.height, MIN_WINDOW.height),
    minWidth: MIN_WINDOW.width,
    minHeight: MIN_WINDOW.height,
    show: false,
    titleBarStyle: 'hiddenInset',
    trafficLightPosition: { x: 16, y: 16 },
    ...(platform === 'darwin'
      ? { vibrancy: 'sidebar' as const, visualEffectState: 'active' as const }
      : {}),
    webPreferences: {
      preload: join(preloadDir, '../preload/index.js'),
      sandbox: true
    }
  }
}
