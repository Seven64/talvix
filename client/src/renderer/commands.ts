// OK-Codes des Befehlsfelds: Text → Befehl. Ausgeführt wird in App.tsx.
import type { UiKey } from './i18n'

export type Command =
  | { kind: 'code'; code: string } // Funktion der Maske oder neue Transaktion
  | { kind: 'leave'; code?: string } // /n, /nCODE
  | { kind: 'open'; code: string } // /oCODE
  | { kind: 'modes' } // /o
  | { kind: 'closeMode' } // /i
  | { kind: 'logoff'; ask: boolean } // /nend, /nex
  | { kind: 'debug' } // /h
  | { kind: 'unknown' }

/** Für die Hilfe (F1), in der Reihenfolge der Anzeige. */
export const COMMAND_HELP: [string, UiKey][] = [
  ['CODE', 'cmdCode'], ['/nCODE', 'cmdLeaveStart'], ['/n', 'cmdLeave'], ['/oCODE', 'cmdOpen'], ['/o', 'cmdModes'],
  ['/i', 'cmdCloseMode'], ['/nend', 'cmdLogoffAsk'], ['/nex', 'cmdLogoff'],
]

const CODE = /^[A-Z0-9][A-Z0-9_.-]{0,39}$/

/** Leere Eingabe ergibt null. */
export function parseCommand(input: string): Command | null {
  const text = input.trim().toUpperCase()
  if (!text) return null
  if (!text.startsWith('/')) return CODE.test(text) ? { kind: 'code', code: text } : { kind: 'unknown' }
  if (text === '/NEX' || text === '/NEND') return { kind: 'logoff', ask: text === '/NEND' }
  if (text === '/I') return { kind: 'closeMode' }
  if (text === '/H') return { kind: 'debug' }
  const code = text.slice(2).trim()
  if (code && !CODE.test(code)) return { kind: 'unknown' }
  if (text.startsWith('/N')) return code ? { kind: 'leave', code } : { kind: 'leave' }
  if (text.startsWith('/O')) return code ? { kind: 'open', code } : { kind: 'modes' }
  return { kind: 'unknown' }
}
