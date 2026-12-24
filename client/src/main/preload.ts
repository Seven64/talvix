import { contextBridge, ipcRenderer } from 'electron'

contextBridge.exposeInMainWorld('electronAPI', {
  getVersion: () => ipcRenderer.invoke('app:getVersion'),
  getPlatform: () => ipcRenderer.invoke('app:getPlatform'),
  setLanguage: (language: string) => ipcRenderer.invoke('app:setLanguage', language) as Promise<void>,
})

// Sicherer Credential-Speicher (DPAPI) — nur in der Electron-App verfügbar.
contextBridge.exposeInMainWorld('talvixSecrets', {
  isAvailable: () => ipcRenderer.invoke('secrets:isAvailable') as Promise<boolean>,
  save: (key: string, plain: string) => ipcRenderer.invoke('secrets:save', key, plain) as Promise<boolean>,
  load: (key: string) => ipcRenderer.invoke('secrets:load', key) as Promise<string | null>,
  remove: (key: string) => ipcRenderer.invoke('secrets:remove', key) as Promise<boolean>,
})

declare global {
  interface Window {
    electronAPI?: {
      getVersion: () => Promise<string>
      getPlatform: () => Promise<string>
      setLanguage: (language: 'de' | 'en') => Promise<void>
    }
    talvixSecrets?: {
      isAvailable: () => Promise<boolean>
      save: (key: string, plain: string) => Promise<boolean>
      load: (key: string) => Promise<string | null>
      remove: (key: string) => Promise<boolean>
    }
  }
}