/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_API_BASE: string
  readonly VITE_WS_BASE: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}

interface Window {
  talvixSecrets?: {
    isAvailable: () => Promise<boolean>
    save: (key: string, plain: string) => Promise<boolean>
    load: (key: string) => Promise<string | null>
    remove: (key: string) => Promise<boolean>
  }
  talvixDiagnostics?: {
    system: () => Promise<unknown>
    save: (content: unknown) => Promise<'saved' | 'canceled' | 'failed'>
  }
}