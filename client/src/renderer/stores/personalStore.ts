// Persönliche Daten je Mandant und Benutzer auf diesem Gerät (localStorage): Befehlsverlauf,
// Favoriten, Eingabehistorie der Felder. Geheimes gelangt nie hierher (siehe rememberFields).
// Der Speicher kann alt oder beschädigt sein: Gelesen wird nur, was die erwartete Form hat.
import { create } from 'zustand'
import type { ScreenModel } from '@shared/types'
import { useAuthStore } from './authStore'
import { useUiStore } from './uiStore'

const STORAGE_KEY = 'talvix-personal'
const MAX_COMMANDS = 30
const MAX_VALUES = 10
const MAX_FIELDS = 200
const MAX_LENGTH = 100

export interface Personal {
  /** Neueste zuerst */
  commands: string[]
  /** Eigene Codes in der Reihenfolge des Benutzers; null = noch nichts geändert */
  favorites: string[] | null
  /** Feldname → frühere Eingaben, neueste zuerst */
  values: Record<string, string[]>
}
type All = Record<string, Personal>

const EMPTY: Personal = { commands: [], favorites: null, values: {} }

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v)
const strings = (v: unknown): string[] => (Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : [])

function readAll(): All {
  try {
    const raw: unknown = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? '{}')
    if (!isRecord(raw)) return {}
    return Object.fromEntries(Object.entries(raw).filter(([, v]) => isRecord(v)).map(([key, v]) => {
      const { commands, favorites, values } = v as Record<string, unknown>
      return [key, {
        commands: strings(commands),
        favorites: Array.isArray(favorites) ? strings(favorites) : null,
        values: isRecord(values) ? Object.fromEntries(Object.entries(values).map(([name, list]) => [name, strings(list)])) : {},
      }]
    }))
  } catch {
    return {}
  }
}

type Owner = Pick<ReturnType<typeof useAuthStore.getState>, 'tenantId' | 'tenantName' | 'userId' | 'username'>
const keyOf = (s: Owner): string => JSON.stringify([s.tenantId ?? s.tenantName, s.userId ?? s.username])
const personalOf = (all: All, key: string): Personal => (Object.hasOwn(all, key) ? all[key] : EMPTY)

const usePersonalStore = create<{ all: All }>(() => ({ all: readAll() }))

function change(update: (cur: Personal) => Partial<Personal>) {
  const key = keyOf(useAuthStore.getState())
  const all = readAll() // ein anderes Fenster kann inzwischen gespeichert haben
  const cur = personalOf(all, key)
  const next = { ...all, [key]: { ...cur, ...update(cur) } }
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(next))
  } catch {
    // Speicher voll oder gesperrt: Es gilt bis zum Neuladen.
  }
  usePersonalStore.setState({ all: next })
}

/** Daten der angemeldeten Person */
export function usePersonal(): Personal {
  const key = useAuthStore(keyOf)
  return usePersonalStore((s) => personalOf(s.all, key))
}

const newestFirst = (list: string[], entry: string, max: number) => [entry, ...list.filter((x) => x !== entry)].slice(0, max)

/** Nur für ausgeführte Befehle aufrufen: Ein versehentlich getipptes Passwort ist keiner. */
export const rememberCommand = (text: string) =>
  change((cur) => ({ commands: newestFirst(cur.commands, text.trim().toUpperCase(), MAX_COMMANDS) }))

export const setFavorites = (favorites: string[]) => change(() => ({ favorites }))

export const SECRET_NAME = /pass|kennwort|secret|geheim|token|(^|_)pin($|_)/i
const WITHOUT_HISTORY = ['SELECT', 'DATS', 'LCHR', 'RAW', 'XSTRING', 'FILE']

/** Felder, deren Eingaben gemerkt und vorgeschlagen werden dürfen. */
export const hasHistory = (f: ScreenModel['fields'][number]): boolean =>
  !f.readonly && !f.secret && f.scan !== 'series' && !f.options?.length && !WITHOUT_HISTORY.includes(f.type) && !SECRET_NAME.test(f.name)

/** Merkt nach einer erfolgreichen Aktion, was der Benutzer in der Maske geändert hat. */
export function rememberFields(screen: ScreenModel, sent: Record<string, unknown>) {
  if (!useUiStore.getState().fieldHistory) return
  const entered = screen.fields.filter(hasHistory).flatMap((f): [string, string][] => {
    const text = String(sent[f.name] ?? '').trim()
    return text && text.length <= MAX_LENGTH && text !== String(f.value ?? '').trim() ? [[f.name, text]] : []
  })
  if (entered.length === 0) return
  change((cur) => {
    const values = { ...cur.values }
    for (const [name, text] of entered) {
      const list = newestFirst(values[name] ?? [], text, MAX_VALUES)
      delete values[name] // ans Ende: Bei zu vielen Feldern fallen die am längsten ungenutzten weg
      values[name] = list
    }
    return { values: Object.fromEntries(Object.entries(values).slice(-MAX_FIELDS)) }
  })
}

/** Löscht Eingabehistorie und Befehlsverlauf, die Favoriten bleiben. */
export const clearHistory = () => change(() => ({ commands: [], values: {} }))

window.addEventListener('storage', (e) => {
  if (e.key === STORAGE_KEY || e.key === null) usePersonalStore.setState({ all: readAll() })
})

// Der frühere Verlauf galt für alle Benutzer des Geräts und nahm jede Eingabe auf.
try { localStorage.removeItem('talvix-command-history') } catch { /* Speicher gesperrt */ }
