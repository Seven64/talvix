// Einzige Quelle der Tastenkürzel: Verhalten (matches), Tastenübersicht (F1) und Tooltips (keyText).
import type { UiKey, t as translate } from './i18n'

interface Shortcut {
  /** KeyboardEvent.key */
  key: string
  ctrl?: boolean
  shift?: boolean
  alt?: boolean
  text: UiKey
}

export const SHORTCUTS = {
  check: { key: 'Enter', text: 'keyCheck' },
  help: { key: 'F1', text: 'keyHelp' },
  back: { key: 'F3', text: 'keyBack' },
  exit: { key: 'F3', shift: true, text: 'keyExit' },
  valueHelp: { key: 'F4', text: 'keyValueHelp' },
  execute: { key: 'F8', text: 'keyExecute' },
  cancel: { key: 'F12', text: 'keyCancel' },
  save: { key: 's', ctrl: true, text: 'keySaveText' },
  palette: { key: 'k', ctrl: true, text: 'keyPaletteText' },
  // Browser behalten Strg+Tab für sich; dort bleibt Alt+Ziffer.
  nextMode: { key: 'Tab', ctrl: true, text: 'keyNextMode' },
  previousMode: { key: 'Tab', ctrl: true, shift: true, text: 'keyPreviousMode' },
} as const satisfies Record<string, Shortcut>

export type ShortcutId = keyof typeof SHORTCUTS

type KeyLike = Pick<KeyboardEvent, 'key' | 'ctrlKey' | 'metaKey' | 'shiftKey' | 'altKey'>

export function matches(id: ShortcutId, e: KeyLike): boolean {
  const s: Shortcut = SHORTCUTS[id]
  return e.key?.toLowerCase() === s.key.toLowerCase()
    && !!s.ctrl === (e.ctrlKey || e.metaKey) && !!s.shift === e.shiftKey && !!s.alt === e.altKey
}

export const shortcutOf = (e: KeyLike): ShortcutId | undefined =>
  (Object.keys(SHORTCUTS) as ShortcutId[]).find((id) => matches(id, e))

/** Alt+1 bis Alt+n wählt einen Modus. Nach e.code, denn mit Alt liefern manche Belegungen andere Zeichen. */
export function modeNumber(e: Pick<KeyboardEvent, 'code' | 'ctrlKey' | 'metaKey' | 'shiftKey' | 'altKey'>): number | null {
  const digit = /^Digit([1-9])$/.exec(e.code)
  return digit && e.altKey && !e.ctrlKey && !e.metaKey && !e.shiftKey ? Number(digit[1]) : null
}

export function keyText(id: ShortcutId, t: typeof translate): string {
  const s: Shortcut = SHORTCUTS[id]
  return [s.ctrl && t('ctrlKey'), s.alt && 'Alt', s.shift && 'Shift', s.key.length === 1 ? s.key.toUpperCase() : s.key].filter(Boolean).join('+')
}

/** „Sichern (Strg+S)“ */
export const withKey = (label: string, id: ShortcutId, t: typeof translate): string => `${label} (${keyText(id, t)})`

/** Funktionscodes, die eine Taste auslöst; der erste, den die Maske anbietet, gilt. */
export const EXECUTE_CODES = ['EXECUTE', 'SEARCH']
const FUNCTION_KEYS: Record<string, ShortcutId> = {
  BACK: 'back', EXIT: 'exit', CANCEL: 'cancel', SAVE: 'save', ENTER: 'check', HELP: 'help',
}

/** Taste zu einem Funktionscode der Maske, für Tooltips. */
export const functionKey = (code: string, offered: string[]): ShortcutId | undefined =>
  FUNCTION_KEYS[code] ?? (EXECUTE_CODES.find((c) => offered.includes(c)) === code ? 'execute' : undefined)
