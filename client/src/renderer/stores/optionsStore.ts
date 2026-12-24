// Weitere Client-Optionen: Schriftgröße, Startansicht, Scripting. Design, Akzent, Sprache,
// Auto-Lock und Eingabehistorie stehen in uiStore. Beschädigte Werte fallen auf den Standard zurück.
import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import type { UiKey } from '../i18n'
import { UI_DEFAULTS, useUiStore } from './uiStore'

/** Schriftstufen; die Größen stehen in styles/theme.css unter [data-text]. */
export const TEXT_SIZES = { small: 'textSmall', normal: 'textNormal', large: 'textLarge', xlarge: 'textXlarge' } as const satisfies Record<string, UiKey>
export type TextSize = keyof typeof TEXT_SIZES

/** Ansicht nach der Anmeldung */
export const START_VIEWS = { home: 'startHome', plain: 'startPlain', admin: 'administration' } as const satisfies Record<string, UiKey>
export type StartView = keyof typeof START_VIEWS

interface Options {
  textSize: TextSize
  startView: StartView
  /** Schalter des Benutzers; wirkt nur zusammen mit scriptingAllowed */
  scripting: boolean
}

interface OptionsState extends Options {
  /** Schalter des Servers, bei jeder Anmeldung am WebSocket neu gemeldet und nie gespeichert */
  scriptingAllowed: boolean
  setOption: <K extends keyof Options>(name: K, value: Options[K]) => void
  setScriptingAllowed: (allowed: boolean) => void
}

const DEFAULTS: Options = { textSize: 'normal', startView: 'home', scripting: false }

const oneOf = <T extends string>(options: Record<T, unknown>, value: unknown, fallback: T): T =>
  typeof value === 'string' && Object.hasOwn(options, value) ? value as T : fallback

/** Liest nur bekannte Werte. Scripting gilt allein bei einem echten true. */
export function cleanOptions(saved: unknown): Options {
  const s = (typeof saved === 'object' && saved !== null ? saved : {}) as Record<string, unknown>
  return {
    textSize: oneOf(TEXT_SIZES, s.textSize, DEFAULTS.textSize),
    startView: oneOf(START_VIEWS, s.startView, DEFAULTS.startView),
    scripting: s.scripting === true,
  }
}

export const useOptionsStore = create<OptionsState>()(
  persist(
    (set) => ({
      ...DEFAULTS,
      scriptingAllowed: false,
      setOption: (name, value) => set({ [name]: value } as Partial<OptionsState>),
      setScriptingAllowed: (scriptingAllowed) => set({ scriptingAllowed }),
    }),
    {
      name: 'talvix-options',
      version: 1,
      migrate: (saved) => cleanOptions(saved),
      merge: (saved, current) => ({ ...current, ...cleanOptions(saved) }),
      partialize: ({ textSize, startView, scripting }): Options => ({ textSize, startView, scripting }),
    },
  ),
)

/** Beide Schalter an: Server und Benutzer */
export const scriptingOn = (s: Pick<OptionsState, 'scripting' | 'scriptingAllowed'> = useOptionsStore.getState()): boolean =>
  s.scripting && s.scriptingAllowed

/** Alles auf Standard; Sprache, Historie und gespeichertes Passwort bleiben. */
export function resetOptions() {
  const { theme, accent, autoLockMinutes, fieldHistory, treeWidth } = UI_DEFAULTS
  useUiStore.setState({ theme, accent, autoLockMinutes, fieldHistory, treeWidth })
  useOptionsStore.setState(DEFAULTS)
}
