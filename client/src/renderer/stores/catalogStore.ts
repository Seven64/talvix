// Transaktionen, die der Benutzer starten darf (txn.catalog): Quelle für Menü, Easy Access, Favoriten und Palette.
import { create } from 'zustand'
import type { CatalogItem } from '@shared/types'
import { errorText, UiError, type UiText } from '../i18n'
import { usePersonal, setFavorites } from './personalStore'
import { service } from './transactionStore'

interface CatalogState {
  items: CatalogItem[]
  status: 'loading' | 'ready' | 'error'
  error: UiText
  load: () => Promise<void>
  /** Meldet einen Fehler, sofern noch nichts zu zeigen ist. */
  fail: (error: UiText) => void
  clear: () => void
}

let requested = 0

const isOffline = (err: unknown) => err instanceof UiError && typeof err.text === 'object'
  && ['errNotConnected', 'errConnectionLost', 'errConnectionClosed'].includes(err.text.key)

export const useCatalogStore = create<CatalogState>((set, get) => ({
  items: [],
  status: 'loading',
  error: '',

  load: async () => {
    const own = ++requested
    if (get().items.length === 0) set({ status: 'loading' })
    try {
      const { items } = await service().request('txn.catalog', {})
      if (!Array.isArray(items)) throw new UiError('errLoad')
      if (own === requested) set({ items, status: 'ready', error: '' })
    } catch (err) {
      // Ohne Verbindung lädt das nächste Verbinden neu (App.tsx).
      if (own === requested && !isOffline(err)) get().fail(errorText(err, 'errLoad'))
    }
  },

  fail: (error) => set((s) => (s.items.length > 0 ? {} : { status: 'error', error })),

  clear: () => {
    requested++
    set({ items: [], status: 'loading', error: '' })
  },
}))

/** Eigener Code: bleibt gleich, ob der Server vertraute Kürzel anzeigt oder nicht. */
export const stableCode = (item: CatalogItem): string => item.alias || item.code

export const isCode = (item: CatalogItem, code: string | null): boolean => !!code && (item.code === code || item.alias === code)

/** Gruppen in der Reihenfolge des Servers */
export function groupItems(items: CatalogItem[]): [string, CatalogItem[]][] {
  const groups = new Map<string, CatalogItem[]>()
  for (const item of items) groups.set(item.group, [...(groups.get(item.group) ?? []), item])
  return [...groups]
}

// Bestellung anlegen und ändern, Kundenauftrag, Material, Benutzer
const DEFAULT_FAVORITES = ['MM.PUR.010', 'MM.PUR.020', 'SD.AUF.010', 'MM.MAT.010', 'MM.BEW.030', 'SY.BEN.010']

export function useFavorites() {
  const items = useCatalogStore((s) => s.items)
  const codes = usePersonal().favorites ?? DEFAULT_FAVORITES
  return {
    favorites: codes.flatMap((code) => items.find((item) => stableCode(item) === code) ?? []),
    toggle: (item: CatalogItem) => {
      const code = stableCode(item)
      setFavorites(codes.includes(code) ? codes.filter((c) => c !== code) : [...codes, code])
    },
  }
}
