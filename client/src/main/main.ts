import { app, BrowserWindow, dialog, ipcMain, safeStorage, session, shell } from 'electron'
import { existsSync, readFileSync, writeFileSync } from 'fs'
import { join } from 'path'
import { registerDiagnostics } from './diagnostics.js'
import { setLanguage, t } from './i18n.js'
import { applyMenu } from './menu.js'
import { isDev } from './utils.js'

let mainWindow: BrowserWindow | null = null

// Nur http(s)-Links dürfen extern geöffnet werden — keine file:-/Protokoll-
// Handler-/Script-URLs aus gerenderten Inhalten.
function isExternalHttpUrl(url: string): boolean {
  try {
    const u = new URL(url)
    return u.protocol === 'http:' || u.protocol === 'https:'
  } catch {
    return false
  }
}

function createWindow() {
  mainWindow = new BrowserWindow({
    width: 1400,
    height: 900,
    minWidth: 1024,
    minHeight: 768,
    webPreferences: {
      preload: join(__dirname, 'preload.js'),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
    },
    titleBarStyle: 'hiddenInset',
    trafficLightPosition: { x: 16, y: 16 },
    show: false,
  })

  if (isDev) {
    mainWindow.loadURL('http://localhost:5173')
    mainWindow.webContents.openDevTools()
  } else {
    mainWindow.loadFile(join(__dirname, '../renderer/index.html'))
  }

  mainWindow.once('ready-to-show', () => {
    mainWindow?.show()
  })

  mainWindow.on('closed', () => {
    mainWindow = null
  })

  // Navigation nur auf die eigene App (Dev-Server bzw. lokale Datei) erlauben.
  mainWindow.webContents.on('will-navigate', (event, url) => {
    const allowed = isDev
      ? url.startsWith('http://localhost:5173') || url.startsWith('http://127.0.0.1:5173')
      : url.startsWith('file://')
    if (!allowed) {
      event.preventDefault()
    }
  })

  // Nicht gesicherte Eingaben (beforeunload in App.tsx): Electron fragt von sich aus nicht nach.
  mainWindow.webContents.on('will-prevent-unload', (event) => {
    const options = { type: 'warning' as const, title: t('unsavedTitle'), message: t('unsavedText'), buttons: [t('stay'), t('discard')], defaultId: 0, cancelId: 0 }
    const choice = mainWindow ? dialog.showMessageBoxSync(mainWindow, options) : 1
    if (choice === 1) event.preventDefault() // verlassen
  })

  mainWindow.webContents.on('will-attach-webview', (event) => {
    event.preventDefault()
  })

  // Externe Links: nur http(s), alles andere ablehnen.
  mainWindow.webContents.setWindowOpenHandler(({ url }) => {
    if (isExternalHttpUrl(url)) {
      void shell.openExternal(url)
    }
    return { action: 'deny' }
  })
}

app.whenReady().then(() => {
  // Keine Web-Permissions (Kamera, Mikrofon, Notifications …) für den Renderer.
  session.defaultSession.setPermissionRequestHandler((_wc, _permission, callback) => {
    callback(false)
  })

  // Sicherer Credential-Speicher (Windows DPAPI über safeStorage).
  // Nur verschlüsselte Werte landen in userData/credentials.json.
  const credFile = join(app.getPath('userData'), 'credentials.json')
  const readCreds = (): Record<string, string> => {
    try {
      if (!existsSync(credFile)) return {}
      return JSON.parse(readFileSync(credFile, 'utf8')) as Record<string, string>
    } catch {
      return {}
    }
  }
  const writeCreds = (data: Record<string, string>) => {
    writeFileSync(credFile, JSON.stringify(data), { mode: 0o600 })
  }
  ipcMain.handle('secrets:isAvailable', () => safeStorage.isAsyncEncryptionAvailable())
  ipcMain.handle('secrets:save', async (_e, key: string, plain: string) => {
    if (!(await safeStorage.isAsyncEncryptionAvailable())) throw new Error(t('noEncryption'))
    const encrypted = await safeStorage.encryptStringAsync(plain)
    // Erst nach dem await lesen, sonst überschreiben sich parallele Aufrufe.
    const all = readCreds()
    all[key] = encrypted.toString('base64')
    writeCreds(all)
    return true
  })
  ipcMain.handle('secrets:load', async (_e, key: string): Promise<string | null> => {
    if (!(await safeStorage.isAsyncEncryptionAvailable())) return null
    const enc = readCreds()[key]
    if (!enc) return null
    try {
      return (await safeStorage.decryptStringAsync(Buffer.from(enc, 'base64'))).result
    } catch {
      return null
    }
  })
  ipcMain.handle('secrets:remove', (_e, key: string) => {
    const all = readCreds()
    delete all[key]
    writeCreds(all)
    return true
  })

  registerDiagnostics(() => mainWindow)

  // Auto-Update (nur im paketierten Build; Update-URL per TALVIX_UPDATE_URL
  // in electron-builder.json — ohne Update-Server wird still ignoriert)
  if (app.isPackaged) {
    void import('electron-updater')
      .then(({ autoUpdater }) => {
        autoUpdater.autoDownload = true
        return autoUpdater.checkForUpdatesAndNotify({ title: t('updateTitle'), body: t('updateBody') })
      })
      .catch(() => { /* Update-Server nicht erreichbar — still weiter */ })
  }

  applyMenu()
  createWindow()

  app.on('activate', () => {
    if (BrowserWindow.getAllWindows().length === 0) createWindow()
  })
})

app.on('window-all-closed', () => {
  if (process.platform !== 'darwin') app.quit()
})

// IPC handlers
ipcMain.handle('app:getVersion', () => app.getVersion())
ipcMain.handle('app:getPlatform', () => process.platform)
ipcMain.handle('app:setLanguage', (_e, language: unknown) => {
  if (setLanguage(language)) applyMenu()
})
