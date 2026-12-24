// Diagnosepaket speichern: zwei feste Kanäle. Der Renderer liefert nur Inhalt, nie einen Pfad;
// der Inhalt wird hier erneut geprüft, die Angaben zu App und System stammen vom Hauptprozess.
import { app, dialog, ipcMain, type BrowserWindow, type IpcMainInvokeEvent } from 'electron'
import { writeFile } from 'fs/promises'
import { DIAGNOSTICS_FILE, cleanDiagnostics, formatDiagnostics } from '../shared/diagnostics.js'

const systemInfo = () => ({
  version: app.getVersion(),
  electron: process.versions.electron,
  platform: process.platform as string,
  osVersion: /^\d+(\.\d+)*/.exec(process.getSystemVersion())?.[0], // unter Linux folgt ein Zusatz
  arch: process.arch as string,
})

export function registerDiagnostics(getWindow: () => BrowserWindow | null) {
  const fromApp = (e: IpcMainInvokeEvent) => {
    const main = getWindow()?.webContents.mainFrame
    return !!main && e.senderFrame === main
  }
  let saving = false

  ipcMain.handle('diagnostics:system', (e) => (fromApp(e) ? systemInfo() : null))

  ipcMain.handle('diagnostics:save', async (e, content: unknown): Promise<'saved' | 'canceled' | 'failed'> => {
    const window = getWindow()
    if (!window || !fromApp(e) || saving) return 'failed'
    saving = true
    try {
      const data = cleanDiagnostics(typeof content === 'object' && content !== null ? { ...content, app: systemInfo() } : null)
      const { canceled, filePath } = await dialog.showSaveDialog(window, {
        defaultPath: DIAGNOSTICS_FILE,
        filters: [{ name: 'JSON', extensions: ['json'] }],
      })
      if (canceled || !filePath) return 'canceled'
      await writeFile(filePath, formatDiagnostics(data), 'utf8')
      return 'saved'
    } catch {
      return 'failed' // Der Fehlertext enthielte den Pfad.
    } finally {
      saving = false
    }
  })
}
