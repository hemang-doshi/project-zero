import type { MenuItemConstructorOptions } from 'electron'

export type MenuCommand =
  'view:zerobot' | 'view:desktop' | 'new-thread' | 'toggle-inspector' | 'toggle-sidebar' | 'palette'

// Accelerators are shown but not registered (`registerAccelerator: false`):
// the renderer handles the keys itself, so a focused text field can claim
// them, and the menu click sends the same command.
export function buildAppMenuTemplate(
  send: (command: MenuCommand) => void,
  development = false
): MenuItemConstructorOptions[] {
  const item = (
    label: string,
    accelerator: string,
    command: MenuCommand
  ): MenuItemConstructorOptions => ({
    label,
    accelerator,
    registerAccelerator: false,
    click: () => send(command)
  })
  return [
    { role: 'appMenu' },
    {
      label: 'File',
      submenu: [
        item('New Thread', 'CmdOrCtrl+N', 'new-thread'),
        { type: 'separator' },
        { role: 'close' }
      ]
    },
    { role: 'editMenu' },
    {
      label: 'View',
      submenu: [
        item('Zero Bot', 'CmdOrCtrl+1', 'view:zerobot'),
        item('Desktop', 'CmdOrCtrl+2', 'view:desktop'),
        { type: 'separator' },
        item('Command Palette', 'CmdOrCtrl+K', 'palette'),
        item('Toggle Inspector', 'CmdOrCtrl+I', 'toggle-inspector'),
        item('Toggle Sidebar', 'CmdOrCtrl+Alt+S', 'toggle-sidebar'),
        { type: 'separator' },
        { role: 'togglefullscreen' },
        ...(development ? [{ role: 'toggleDevTools' as const }] : [])
      ]
    },
    { role: 'windowMenu' }
  ]
}
