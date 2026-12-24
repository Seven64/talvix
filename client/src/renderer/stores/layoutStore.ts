// Gespeicherte Tabellenlayouts je Mandant, Benutzer, Transaktion, Maske und Tabelle (localStorage).
// Der Speicher kann alt oder beschädigt sein: Gelesen wird nur, was die erwartete Form hat.
import { create } from 'zustand'
import { clampWidth, type Filter, type Layout, type SortKey } from '../components/grid/gridModel'

const STORAGE_KEY = 'talvix-layouts'
export const MAX_LAYOUT_NAME = 40

export interface SavedLayout { name: string; layout: Layout }
export interface TableLayouts { standard: string | null; items: SavedLayout[] }
type All = Record<string, TableLayouts>

export interface LayoutScope {
  tenant: string | null
  user: string | null
  transaction: string | null
  screen: string | null
  table: string
}
export const layoutKey = (s: LayoutScope): string => JSON.stringify([s.tenant, s.user, s.transaction, s.screen, s.table])

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v)
const strings = (v: unknown): string[] => (Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : [])
const entries = (v: unknown): [string, unknown][] => (isRecord(v) ? Object.entries(v) : [])

function readFilter(v: unknown): Filter | null {
  if (!isRecord(v)) return null
  if (v.kind === 'text' && typeof v.text === 'string') return { kind: 'text', text: v.text }
  if (v.kind === 'range' && typeof v.from === 'string' && typeof v.to === 'string') return { kind: 'range', from: v.from, to: v.to }
  if (v.kind === 'list' && Array.isArray(v.values)) return { kind: 'list', values: strings(v.values) }
  return null
}

export function readLayout(v: unknown): Layout | null {
  if (!isRecord(v)) return null
  return {
    order: strings(v.order),
    hidden: strings(v.hidden),
    fixed: strings(v.fixed),
    sums: strings(v.sums),
    group: typeof v.group === 'string' ? v.group : null,
    widths: Object.fromEntries(entries(v.widths).flatMap(([f, w]): [string, number][] =>
      (typeof w === 'number' && Number.isFinite(w) ? [[f, clampWidth(w)]] : []))),
    sort: (Array.isArray(v.sort) ? v.sort : []).flatMap((s: unknown): SortKey[] =>
      (isRecord(s) && typeof s.field === 'string' && (s.dir === 'asc' || s.dir === 'desc') ? [{ field: s.field, dir: s.dir }] : [])),
    filters: Object.fromEntries(entries(v.filters).flatMap(([f, raw]): [string, Filter][] => {
      const filter = readFilter(raw)
      return filter ? [[f, filter]] : []
    })),
  }
}

function readTable(v: unknown): TableLayouts | null {
  if (!isRecord(v) || !Array.isArray(v.items)) return null
  const items = v.items.flatMap((item: unknown): SavedLayout[] => {
    if (!isRecord(item) || typeof item.name !== 'string' || item.name === '') return []
    const layout = readLayout(item.layout)
    return layout ? [{ name: item.name, layout }] : []
  })
  return { items, standard: items.find((i) => i.name === v.standard)?.name ?? null }
}

function readAll(): All {
  try {
    return Object.fromEntries(entries(JSON.parse(localStorage.getItem(STORAGE_KEY) ?? '{}')).flatMap(([key, value]): [string, TableLayouts][] => {
      const table = readTable(value)
      return table ? [[key, table]] : []
    }))
  } catch {
    return {}
  }
}

interface LayoutState {
  all: All
  /** Die ändernden Aktionen melden, ob gespeichert werden konnte. */
  save: (key: string, name: string, layout: Layout) => boolean
  remove: (key: string, name: string) => boolean
  setStandard: (key: string, name: string | null) => boolean
  reload: () => void
}

const EMPTY: TableLayouts = { standard: null, items: [] }

export const layoutsOf = (all: All, key: string): TableLayouts => (Object.hasOwn(all, key) ? all[key] : EMPTY)

export const useLayoutStore = create<LayoutState>((set) => {
  const change = (key: string, update: (cur: TableLayouts) => TableLayouts): boolean => {
    const all = readAll() // ein anderes Fenster kann inzwischen gespeichert haben
    const next = { ...all, [key]: update(layoutsOf(all, key)) }
    if (next[key].items.length === 0) delete next[key]
    try {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(next))
    } catch {
      return false // Speicher voll oder gesperrt
    }
    set({ all: next })
    return true
  }
  return {
    all: readAll(),
    save: (key, name, layout) => change(key, (cur) => ({
      ...cur, items: [...cur.items.filter((i) => i.name !== name), { name, layout }].sort((a, b) => a.name.localeCompare(b.name)),
    })),
    remove: (key, name) => change(key, (cur) => ({
      standard: cur.standard === name ? null : cur.standard, items: cur.items.filter((i) => i.name !== name),
    })),
    setStandard: (key, name) => change(key, (cur) => ({ ...cur, standard: name })),
    reload: () => set({ all: readAll() }),
  }
})

export function standardLayout(key: string): Layout | null {
  const { standard, items } = layoutsOf(readAll(), key)
  return items.find((i) => i.name === standard)?.layout ?? null
}

window.addEventListener('storage', (e) => {
  if (e.key === STORAGE_KEY || e.key === null) useLayoutStore.getState().reload()
})
