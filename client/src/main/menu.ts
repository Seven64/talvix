// Anwendungsmenü wie das Standardmenü von Electron, aber in der Sprache der Oberfläche.
import { Menu, type MenuItemConstructorOptions } from 'electron'
import { t } from './i18n.js'

export function applyMenu() {
  const separator: MenuItemConstructorOptions = { type: 'separator' }
  const template: MenuItemConstructorOptions[] = [
    ...(process.platform === 'darwin' ? [{ role: 'appMenu' } as const] : []),
    { label: t('file'), submenu: [process.platform === 'darwin' ? { role: 'close', label: t('close') } : { role: 'quit', label: t('quit') }] },
    {
      label: t('edit'),
      submenu: [
        { role: 'undo', label: t('undo') }, { role: 'redo', label: t('redo') }, separator,
        { role: 'cut', label: t('cut') }, { role: 'copy', label: t('copy') }, { role: 'paste', label: t('paste') },
        { role: 'delete', label: t('delete') }, separator, { role: 'selectAll', label: t('selectAll') },
      ],
    },
    {
      label: t('view'),
      submenu: [
        { role: 'reload', label: t('reload') }, { role: 'forceReload', label: t('forceReload') },
        { role: 'toggleDevTools', label: t('devTools') }, separator,
        { role: 'resetZoom', label: t('resetZoom') }, { role: 'zoomIn', label: t('zoomIn') }, { role: 'zoomOut', label: t('zoomOut') }, separator,
        { role: 'togglefullscreen', label: t('fullscreen') },
      ],
    },
    { label: t('window'), submenu: [{ role: 'minimize', label: t('minimize') }, { role: 'close', label: t('close') }] },
  ]
  Menu.setApplicationMenu(Menu.buildFromTemplate(template))
}
