// UI-Einstellungen: Theme (Hell/Dunkel/System), Akzentfarbe, Sprache, Auto-Lock, Toasts.
import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import type { MessageTypeEnum } from '@shared/types'
import type { UiKey, UiText } from '../i18n'

export type ThemeMode = 'light' | 'dark' | 'system'
export const THEMES: Record<ThemeMode, UiKey> = { system: 'themeSystem', light: 'themeLight', dark: 'themeDark' }

/** System-Akzente; die Farbwerte stehen in styles/theme.css unter [data-accent]. */
export const ACCENTS = { teal: 'accentTeal', blue: 'accentBlue', orange: 'accentOrange', graphite: 'accentGraphite' } as const satisfies Record<string, UiKey>
export type Accent = keyof typeof ACCENTS
const DEFAULT_ACCENT: Accent = 'teal'

/** Nächster Eintrag einer Auswahl, am Ende wieder von vorn. */
export function nextOf<T extends string>(options: Record<T, string>, current: T): T {
  const keys = Object.keys(options) as T[]
  return keys[(keys.indexOf(current) + 1) % keys.length]
}

export type UiLanguage = 'de' | 'en'

export interface ToastItem {
  id: number
  text: UiText
  type: 'E' | 'W' | 'I' | 'S'
}

/** Eintrag der letzten Meldungen; sie gelten nur für die laufende Sitzung. */
export interface LogEntry {
  id: number
  time: string
  type: MessageTypeEnum
  text: UiText
  code?: string
  /** Transaktion, aus der die Meldung stammt */
  txn?: string
}
const MAX_LOG = 50
const SAME_MS = 1000

interface UiState {
  theme: ThemeMode
  accent: Accent
  language: UiLanguage
  autoLockMinutes: number // 0 = aus
  rememberPassword: boolean
  /** Eingaben in Feldern merken und vorschlagen */
  fieldHistory: boolean
  /** Breite von Easy Access in px; null = Standard */
  treeWidth: number | null
  toasts: ToastItem[]
  /** Neueste zuerst */
  log: LogEntry[]
  setTheme: (t: ThemeMode) => void
  setAccent: (a: Accent) => void
  setLanguage: (l: UiLanguage) => void
  setAutoLockMinutes: (m: number) => void
  setRememberPassword: (v: boolean) => void
  setFieldHistory: (v: boolean) => void
  setTreeWidth: (px: number | null) => void
  logMessage: (entry: Omit<LogEntry, 'id' | 'time'>) => void
  clearLog: () => void
  toast: (text: UiText, type?: ToastItem['type']) => void
  dismissToast: (id: number) => void
}

/** Auswahl für Auto-Lock; 0 = aus */
export const AUTO_LOCK_MINUTES = [0, 1, 5, 15]

/** Grenzen für die Breite von Easy Access */
export const TREE_WIDTH = { min: 180, max: 600 }

export const UI_DEFAULTS = {
  theme: 'system' as ThemeMode, accent: DEFAULT_ACCENT, language: 'de' as UiLanguage,
  autoLockMinutes: 0, rememberPassword: false, fieldHistory: true, treeWidth: null as number | null,
}

/** Gespeichertes kann alt oder beschädigt sein: Übernommen wird nur, was gültig ist. */
function cleanSettings(saved: unknown): typeof UI_DEFAULTS {
  const s = (typeof saved === 'object' && saved !== null ? saved : {}) as Record<string, unknown>
  const pick = <K extends keyof typeof UI_DEFAULTS>(name: K, valid: (v: unknown) => boolean) =>
    (valid(s[name]) ? s[name] : UI_DEFAULTS[name]) as (typeof UI_DEFAULTS)[K]
  const isFlag = (v: unknown) => typeof v === 'boolean'
  return {
    theme: pick('theme', (v) => typeof v === 'string' && Object.hasOwn(THEMES, v)),
    accent: pick('accent', (v) => typeof v === 'string' && Object.hasOwn(ACCENTS, v)),
    language: pick('language', (v) => v === 'de' || v === 'en'),
    autoLockMinutes: pick('autoLockMinutes', (v) => AUTO_LOCK_MINUTES.includes(v as number)),
    rememberPassword: pick('rememberPassword', isFlag),
    fieldHistory: pick('fieldHistory', isFlag),
    treeWidth: pick('treeWidth', (v) => typeof v === 'number' && v >= TREE_WIDTH.min && v <= TREE_WIDTH.max),
  }
}

let toastSeq = 0
let logSeq = 0

export const useUiStore = create<UiState>()(
  persist(
    (set, get) => ({
      ...UI_DEFAULTS,
      toasts: [],
      log: [],
      setTheme: (theme) => set({ theme }),
      setAccent: (accent) => set({ accent }),
      setLanguage: (language) => set({ language }),
      setAutoLockMinutes: (autoLockMinutes) => set({ autoLockMinutes }),
      setRememberPassword: (rememberPassword) => set({ rememberPassword }),
      setFieldHistory: (fieldHistory) => set({ fieldHistory }),
      setTreeWidth: (px) => set({ treeWidth: px === null ? null : Math.round(Math.min(TREE_WIDTH.max, Math.max(TREE_WIDTH.min, px))) }),
      logMessage: (entry) => set((s) => {
        // Derselbe Fehler kann über zwei Wege gemeldet werden; einmal reicht.
        const last = s.log[0]
        const same = last && last.type === entry.type && JSON.stringify(last.text) === JSON.stringify(entry.text)
        if (same && Date.now() - Date.parse(last.time) < SAME_MS) return {}
        return { log: [{ ...entry, id: ++logSeq, time: new Date().toISOString() }, ...s.log].slice(0, MAX_LOG) }
      }),
      clearLog: () => set({ log: [] }),
      toast: (text, type = 'I') => {
        get().logMessage({ type, text })
        const id = ++toastSeq
        set((s) => ({ toasts: [...s.toasts.slice(-3), { id, text, type }] }))
        setTimeout(() => {
          set((s) => ({ toasts: s.toasts.filter((t) => t.id !== id) }))
        }, 5000)
      },
      dismissToast: (id) =>
        set((s) => ({ toasts: s.toasts.filter((t) => t.id !== id) })),
    }),
    {
      name: 'talvix-ui',
      version: 1,
      // Version 0: 'blue' hieß der Teal-Ton, 'violet' gibt es nicht mehr. Nur Orange blieb gleich.
      migrate: (old) => {
        const saved = (old ?? {}) as Partial<UiState>
        return { ...saved, accent: saved.accent === 'orange' ? 'orange' : DEFAULT_ACCENT } as Omit<UiState, 'toasts'> & { toasts: [] }
      },
      merge: (saved, current) => ({ ...current, ...cleanSettings(saved) }),
      partialize: (s) => ({
        theme: s.theme,
        accent: s.accent,
        language: s.language,
        autoLockMinutes: s.autoLockMinutes,
        rememberPassword: s.rememberPassword,
        fieldHistory: s.fieldHistory,
        treeWidth: s.treeWidth,
        toasts: [],
      }),
    },
  ),
)
