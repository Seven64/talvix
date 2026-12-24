// UI-Einstellungen: Theme (Hell/Dunkel/System), Akzentfarbe, Sprache, Auto-Lock, Toasts.
import { create } from 'zustand'
import { persist } from 'zustand/middleware'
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

interface UiState {
  theme: ThemeMode
  accent: Accent
  language: UiLanguage
  autoLockMinutes: number // 0 = aus
  rememberPassword: boolean
  toasts: ToastItem[]
  setTheme: (t: ThemeMode) => void
  setAccent: (a: Accent) => void
  setLanguage: (l: UiLanguage) => void
  setAutoLockMinutes: (m: number) => void
  setRememberPassword: (v: boolean) => void
  toast: (text: UiText, type?: ToastItem['type']) => void
  dismissToast: (id: number) => void
}

let toastSeq = 0

export const useUiStore = create<UiState>()(
  persist(
    (set) => ({
      theme: 'system',
      accent: DEFAULT_ACCENT,
      language: 'de',
      autoLockMinutes: 0,
      rememberPassword: false,
      toasts: [],
      setTheme: (theme) => set({ theme }),
      setAccent: (accent) => set({ accent }),
      setLanguage: (language) => set({ language }),
      setAutoLockMinutes: (autoLockMinutes) => set({ autoLockMinutes }),
      setRememberPassword: (rememberPassword) => set({ rememberPassword }),
      toast: (text, type = 'I') => {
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
        const saved = old as Partial<UiState>
        return { ...saved, accent: saved.accent === 'orange' ? 'orange' : DEFAULT_ACCENT } as Omit<UiState, 'toasts'> & { toasts: [] }
      },
      partialize: (s) => ({
        theme: s.theme,
        accent: s.accent,
        language: s.language,
        autoLockMinutes: s.autoLockMinutes,
        rememberPassword: s.rememberPassword,
        toasts: [],
      }),
    },
  ),
)
