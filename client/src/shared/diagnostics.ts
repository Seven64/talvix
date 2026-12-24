// Diagnosepaket: Diese Datei legt fest, was hinein darf (Erlaubtliste). Jeder Wert wird auf eine bekannte
// Form geprüft und neu aufgebaut; alles andere fällt weg. Oberfläche und Hauptprozess nutzen dieselbe Prüfung.

export const DIAGNOSTICS_FILE = 'talvix-diagnose.json'

const MAX_ERRORS = 20
const OTHER = 'OTHER'

const PLATFORMS = ['win32', 'darwin', 'linux', 'browser']
const ARCHS = ['x64', 'arm64', 'ia32']
const CONNECTIONS = ['connected', 'disconnected', 'demo']

/** Fehlercodes des Servers und Textschlüssel der Oberfläche; Unbekanntes erscheint als OTHER. */
const CODES = new Set([
  'AUTHN_INVALID_CREDENTIALS', 'AUTHN_INVALID_TOKEN', 'AUTHN_LDAP_FAILED', 'AUTHN_MFA_CHALLENGE', 'AUTHN_MFA_INVALID_CODE',
  'AUTHN_MISSING_TOKEN', 'AUTHN_UNKNOWN_TENANT', 'AUTHZ_API_KEY_SCOPE', 'AUTHZ_DENIED', 'AUTHZ_EXTERNAL_USER', 'AUTHZ_SESSION_REQUIRED',
  'AUTHZ_USER_UNKNOWN', 'AUTH_ALREADY_AUTHENTICATED', 'AUTH_REQUIRED', 'CONFLICT_DUPLICATE', 'CONFLICT_USER_DELETED', 'DB_UNAVAILABLE',
  'INTERNAL', 'LOCK_CONFLICT', 'NOT_FOUND', 'PROTOCOL_INVALID_CHANNEL', 'PROTOCOL_INVALID_JSON', 'PROTOCOL_UNKNOWN_OP', 'RATE_LIMITED',
  'SCRIPT_DISABLED', 'SCRIPT_FORBIDDEN', 'SCRIPT_RUNNING', 'TXN_LIMIT', 'TXN_NOT_ACTIVE', 'TXN_OUT_OF_SYNC', 'TXN_REJECTED', 'TXN_UNKNOWN_CODE',
  'VALIDATION_INVALID_ID', 'VALIDATION_INVALID_JSON', 'VALIDATION_INVALID_VALUE', 'VALIDATION_PASSWORD_POLICY', 'VALIDATION_REQUIRED',
  'errAuthClosed', 'errAuthTimeout', 'errConnectionClosed', 'errConnectionLost', 'errLoad', 'errMaxModes', 'errNotConnected',
  'errOutcomePending', 'errRequest', 'errServerUnreachable', 'errStart', 'errTimeout', 'errTxnLost', 'errUnknown', 'reconnectFailed', 'sessionExpired',
])

export interface Diagnostics {
  format: 'talvix-diagnostics'
  version: 1
  created: string | null
  app: { version: string | null; electron: string | null; platform: string | null; osVersion: string | null; arch: string | null }
  server: { address: string | null; connection: string | null; scriptingAllowed: boolean | null; healthStatus: number | null; healthMs: number[] }
  settings: {
    theme: string | null; accent: string | null; language: string | null; textSize: string | null; startView: string | null
    fieldHistory: boolean | null; autoLockMinutes: number | null; scripting: boolean | null
  }
  errors: { time: string; type: string; code: string }[]
}

type Raw = Record<string, unknown>
const record = (v: unknown): Raw => (typeof v === 'object' && v !== null && !Array.isArray(v) ? v as Raw : {})
const oneOf = (v: unknown, allowed: string[]): string | null => (typeof v === 'string' && allowed.includes(v) ? v : null)
const flag = (v: unknown): boolean | null => (typeof v === 'boolean' ? v : null)
const integer = (v: unknown, max: number): number | null => (typeof v === 'number' && Number.isInteger(v) && v >= 0 && v <= max ? v : null)
const version = (v: unknown): string | null => (typeof v === 'string' && /^\d{1,4}(\.\d{1,5}){1,3}$/.test(v) ? v : null)
const time = (v: unknown): string | null => (typeof v === 'string' && /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}Z$/.test(v) ? v : null)

/** Nur Protokoll, Rechner und Port: ohne Zugangsdaten, Pfad, Query und Fragment. */
export function serverAddress(url: unknown): string | null {
  if (typeof url !== 'string') return null
  try {
    const { protocol, origin } = new URL(url)
    return protocol === 'http:' || protocol === 'https:' ? origin : null
  } catch {
    return null
  }
}

/** Baut das Paket aus beliebigen Daten neu auf. Das Ergebnis enthält nur geprüfte Werte. */
export function cleanDiagnostics(raw: unknown): Diagnostics {
  const top = record(raw)
  const app = record(top.app)
  const server = record(top.server)
  const settings = record(top.settings)
  return {
    format: 'talvix-diagnostics',
    version: 1,
    created: time(top.created),
    app: {
      version: version(app.version),
      electron: version(app.electron),
      platform: oneOf(app.platform, PLATFORMS),
      osVersion: version(app.osVersion),
      arch: oneOf(app.arch, ARCHS),
    },
    server: {
      address: serverAddress(server.address),
      connection: oneOf(server.connection, CONNECTIONS),
      scriptingAllowed: flag(server.scriptingAllowed),
      healthStatus: integer(server.healthStatus, 599),
      healthMs: (Array.isArray(server.healthMs) ? server.healthMs : []).slice(0, 3).flatMap((ms) => integer(ms, 60_000) ?? []),
    },
    settings: {
      theme: oneOf(settings.theme, ['system', 'light', 'dark']),
      accent: oneOf(settings.accent, ['teal', 'blue', 'orange', 'graphite']),
      language: oneOf(settings.language, ['de', 'en']),
      textSize: oneOf(settings.textSize, ['small', 'normal', 'large', 'xlarge']),
      startView: oneOf(settings.startView, ['home', 'plain', 'admin']),
      fieldHistory: flag(settings.fieldHistory),
      autoLockMinutes: integer(settings.autoLockMinutes, 60),
      scripting: flag(settings.scripting),
    },
    errors: (Array.isArray(top.errors) ? top.errors : []).slice(0, MAX_ERRORS).flatMap((entry) => {
      const e = record(entry)
      const at = time(e.time)
      const type = oneOf(e.type, ['E', 'W', 'A', 'X'])
      return at && type ? [{ time: at, type, code: typeof e.code === 'string' && CODES.has(e.code) ? e.code : OTHER }] : []
    }),
  }
}

export const formatDiagnostics = (d: Diagnostics): string => `${JSON.stringify(d, null, 2)}\n`
