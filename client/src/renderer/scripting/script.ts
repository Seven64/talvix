// Format der UI-Skripte: JSON mit fester Version und wenigen Schritten, kein Code.
// Geprüft wird streng beim Laden; Unbekanntes wird abgelehnt, nicht übergangen.
import type { ScreenField, ScreenModel } from '@shared/types'
import { UiError, type UiKey, type UiParams } from '../i18n'
import { SECRET_NAME } from '../stores/personalStore'

export const SCRIPT_VERSION = 1
export const MAX_SCRIPT_BYTES = 64 * 1024
export const MAX_STEPS = 200 // auch am Server geprüft (script.go)
export const MAX_VALUE = 1000
export const MAX_PAUSE_MS = 10_000

const EXPECTABLE = ['S', 'I', 'W', 'E'] as const
export type ExpectedMessage = (typeof EXPECTABLE)[number]

export type Step =
  | { do: 'start'; code: string }
  | { do: 'set'; field: string; value: string }
  | { do: 'cell'; table: string; row: number; column: string; value: string } // row zählt ab 1 wie in der Anzeige
  | { do: 'press'; code: string }
  | { do: 'expect'; screen?: string; message?: ExpectedMessage }
  | { do: 'read'; field: string }
  | { do: 'pause'; ms: number }

export interface Script { name: string; steps: Step[] }

const NAME = /^[A-Za-z0-9_.-]{1,60}$/
const CODE = /^[A-Z0-9][A-Z0-9_.-]{0,39}$/
// Benutzerpflege: vergibt Passwörter und Rechte, nur von Hand (auch am Server gesperrt)
const ADMIN_CODES = ['SU01', 'SY.BEN.010']
/** PICK hängt an der Reihenfolge der Treffer und könnte einen fremden Beleg öffnen. */
const UNSCRIPTABLE_FUNCTIONS = ['PICK', 'HELP']

export const isAdminCode = (code: string): boolean => ADMIN_CODES.includes(code.trim().toUpperCase())
export const isAdminScreen = (screen: Pick<ScreenModel, 'screen_id'>): boolean =>
  ADMIN_CODES.some((code) => screen.screen_id.startsWith(`${code}.`))
export const isSecretField = (field: Pick<ScreenField, 'name' | 'secret'>): boolean => !!field.secret || SECRET_NAME.test(field.name)

type Check = (value: unknown) => boolean
const matching = (pattern: RegExp): Check => (v) => typeof v === 'string' && pattern.test(v)
const integer = (min: number, max: number): Check => (v) => Number.isInteger(v) && (v as number) >= min && (v as number) <= max
const text: Check = (v) => typeof v === 'string' && v.length <= MAX_VALUE

const SHAPES: Record<Step['do'], Record<string, Check>> = {
  start: { code: matching(CODE) },
  set: { field: matching(NAME), value: text },
  cell: { table: matching(NAME), row: integer(1, 10_000), column: matching(NAME), value: text },
  press: { code: matching(CODE) },
  expect: { screen: matching(NAME), message: (v) => (EXPECTABLE as readonly unknown[]).includes(v) },
  read: { field: matching(NAME) },
  pause: { ms: integer(1, MAX_PAUSE_MS) },
}

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v)
const hasOnly = (v: Record<string, unknown>, keys: string[]) => Object.keys(v).every((key) => keys.includes(key))
const fail = (key: UiKey, params?: UiParams): never => { throw new UiError(key, params) }

function checkStep(raw: unknown, n: number): Step {
  if (!isRecord(raw) || typeof raw.do !== 'string' || !Object.hasOwn(SHAPES, raw.do)) return fail('scriptStepUnknown', { n })
  const shape = SHAPES[raw.do as Step['do']]
  const optional = raw.do === 'expect'
  const valid = hasOnly(raw, ['do', ...Object.keys(shape)])
    && Object.entries(shape).every(([key, check]) => (Object.hasOwn(raw, key) ? check(raw[key]) : optional))
    && (!optional || Object.keys(raw).length > 1)
  if (!valid) fail('scriptStepInvalid', { n })
  const step = raw as Step
  if (step.do === 'start' && isAdminCode(step.code)) fail('scriptStepAdmin', { n })
  if (step.do === 'press' && UNSCRIPTABLE_FUNCTIONS.includes(step.code)) fail('scriptStepFunction', { n, code: step.code })
  const name = 'field' in step ? step.field : 'column' in step ? step.column : ''
  if (SECRET_NAME.test(name)) fail('scriptStepSecret', { n })
  return step
}

/** Prüft den Text eines Skripts vollständig oder wirft einen UiError mit dem Grund. */
export function parseScript(source: string): Script {
  if (new TextEncoder().encode(source).length > MAX_SCRIPT_BYTES) fail('scriptTooLarge', { n: MAX_SCRIPT_BYTES / 1024 })
  let raw: unknown
  try { raw = JSON.parse(source) } catch { return fail('scriptNotJson') }
  if (!isRecord(raw)) return fail('scriptNotJson')
  if (raw.talvix_script !== SCRIPT_VERSION) fail('scriptVersion', { n: SCRIPT_VERSION })
  const { name, steps } = raw
  if (!hasOnly(raw, ['talvix_script', 'name', 'steps'])) fail('scriptExtra')
  if (typeof name !== 'string' || !/^[\p{L}\p{N}\p{P}\p{S} ]{1,80}$/u.test(name) || !name.trim()) return fail('scriptName')
  if (!Array.isArray(steps) || steps.length === 0 || steps.length > MAX_STEPS) return fail('scriptStepCount', { n: MAX_STEPS })
  return { name, steps: steps.map((step, i) => checkStep(step, i + 1)) }
}

/** Ein Schritt je Zeile, damit sich ein Skript von Hand lesen und ändern lässt. */
export const formatScript = ({ name, steps }: Script): string =>
  `{\n  "talvix_script": ${SCRIPT_VERSION},\n  "name": ${JSON.stringify(name)},\n  "steps": [\n${steps.map((s) => `    ${JSON.stringify(s)}`).join(',\n')}\n  ]\n}\n`

/** Was ein Lauf tun wird, für die Rückfrage vor dem Abspielen */
export function summarize({ steps }: Script) {
  const codes = (kind: 'start' | 'press') => [...new Set(steps.flatMap((s) => (s.do === kind ? [s.code] : [])))]
  return {
    steps: steps.length,
    transactions: codes('start'),
    functions: codes('press'),
    inputs: steps.filter((s) => s.do === 'set' || s.do === 'cell').length,
    reads: steps.filter((s) => s.do === 'read').length,
  }
}
