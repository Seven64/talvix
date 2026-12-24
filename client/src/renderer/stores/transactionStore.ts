// Transaction store for managing active transaction state
import { create } from 'zustand'
import type { ScreenModel, Message, NavigateAction, TableControl, TablePick, ValueOption } from '@shared/types'
import { getWebSocketService } from '@/services/websocket'
import { getMockWebSocketService } from '@/services/websocket.mock'
import { UiError, errorText, tx, type UiText } from '../i18n'
import { useAuthStore } from './authStore'
import { useUiStore, type UiLanguage } from './uiStore'

type Rows = unknown[][]

/** Meldung in der Maske; eigene (nicht vom Server) tragen ihren Text übersetzbar in ui. */
export type ScreenMessage = Message & { ui?: UiText }

// Veränderlicher Stand einer Transaktion. Der aktive Tab liegt direkt im Store,
// alle übrigen als Snapshot in tabs.
interface TxnState {
  screen: ScreenModel | null
  fieldValues: Record<string, unknown>
  tableControlData: Record<string, Rows>
  messages: ScreenMessage[]
  isLoading: boolean
  error: UiText | null
  /** Masken (screen_id) mit ungesicherten Eingaben */
  dirtyScreens: string[]
  /** Zählt Antworten des Servers; die Sprachumschaltung zählt nicht (sie darf den Fokus nicht versetzen). */
  answer: number
}

export interface TxnTab extends TxnState {
  id: string
  code: string
}

interface TransactionState extends TxnState {
  txnId: string | null
  actionCode: string | null
  isStarting: boolean
  tabs: TxnTab[]

  startTransaction: (actionCode: string, params?: Record<string, unknown>) => Promise<void>
  sendInput: (okCode: string, pick?: TablePick) => Promise<void>
  queryValues: (name: string, query: string) => Promise<ValueOption[]>
  setFieldValue: (name: string, value: unknown) => void
  updateTable: (name: string, update: (rows: Rows) => Rows) => void
  showMessage: (text: UiText, type?: Message['type']) => void
  applyScreenDelta: (updates: Record<string, unknown>, messages?: Message[]) => void
  setScreen: (screen: ScreenModel) => void
  navigate: (action: NavigateAction) => void
  switchTab: (id: string) => void
  closeTab: (id: string) => void
  endTransaction: (txnId: string) => void
  clearTransaction: () => void
  /** Sprache am Server umstellen und alle offenen Masken neu beschriften. */
  changeLanguage: (language: UiLanguage) => Promise<void>
  setError: (error: UiText | null) => void
}

const EMPTY: TxnState = {
  screen: null, fieldValues: {}, tableControlData: {}, messages: [], isLoading: false, error: null, dirtyScreens: [], answer: 0,
}

const service = () => (useAuthStore.getState().demoMode ? getMockWebSocketService() : getWebSocketService())

export const isEditableTable = (t: TableControl) => !!t.editable || t.columns.some((c) => c.editable)

export const offersFunction = (screen: ScreenModel | null, code: string) =>
  !!screen?.gui_status?.functions.some((f) => f.code === code && f.enabled)

const withoutSecrets = (screen: ScreenModel | null, values: Record<string, unknown>) => {
  const secret = new Set(screen?.fields.filter((f) => f.secret).map((f) => f.name))
  return secret.size === 0 ? values : Object.fromEntries(Object.entries(values).filter(([name]) => !secret.has(name)))
}

let answers = 0

// Eine neue Maske bringt alle Werte mit; Eingaben der alten gelten nicht weiter.
const fromScreen = (screen: ScreenModel) => ({
  screen,
  fieldValues: Object.fromEntries(screen.fields.map((f) => [f.name, f.secret ? '' : f.value ?? ''])),
  tableControlData: Object.fromEntries(screen.table_controls.filter(isEditableTable).map((t) => [t.name, t.rows])),
  messages: screen.messages,
  isLoading: false,
  answer: ++answers,
})

// Dieselbe Maske in anderer Sprache: nur Texte übernehmen, Eingaben bleiben stehen.
function relabel(cur: TxnState, next: ScreenModel): Partial<TxnState> {
  const old = cur.screen
  if (!old || old.screen_id !== next.screen_id) return {}
  const fieldValues = { ...cur.fieldValues }
  for (const f of next.fields) if (f.readonly) fieldValues[f.name] = f.value ?? ''
  const tableControlData = { ...cur.tableControlData }
  for (const table of next.table_controls) {
    const rows = tableControlData[table.name]
    const before = old.table_controls.find((o) => o.name === table.name)?.rows
    if (!rows || !before) continue
    // Hinzugefügte und entfernte Zeilen verschieben den Index: dann zählt der alte Zellentext.
    const texts = table.columns.map((c, col) => (c.editable ? null : new Map(before.map((row, i) => [row[col], table.rows[i]?.[col]]))))
    tableControlData[table.name] = rows.map((row, i) => row.map((cell, col) =>
      (before[i]?.[col] === cell && texts[col] ? table.rows[i]?.[col] : texts[col]?.get(cell)) ?? cell))
  }
  return { screen: next, fieldValues, tableControlData, messages: [...next.messages, ...cur.messages.filter((m) => m.ui)] }
}

// Welche Masken nach einer Antwort noch ungesicherte Eingaben haben.
function dirtyAfter(old: TxnState, okCode: string, next: ScreenModel): string[] {
  const has = (types: string) => next.messages.some((m) => types.includes(m.type))
  const id = old.screen?.screen_id
  if (has('EAX')) return old.dirtyScreens
  const canSave = offersFunction(old.screen, 'SAVE')
  // Bestätigungsmaske (z. B. Storno) ausgeführt: frühere Eingaben sind hinfällig
  if (!canSave && okCode !== 'ENTER' && has('S')) return []
  // Der Server kann „Sichern" mit einer Rückfrage beantworten: gesichert ist erst mit Erfolgsmeldung
  const done = !canSave || okCode === 'BACK' || (okCode === 'SAVE' && has('S'))
  return done ? old.dirtyScreens.filter((s) => s !== id) : old.dirtyScreens
}

const snapshot = (s: TransactionState): TxnTab | null => (s.txnId && s.screen ? {
  id: s.txnId, code: s.actionCode ?? '', screen: s.screen,
  fieldValues: withoutSecrets(s.screen, s.fieldValues), tableControlData: s.tableControlData,
  messages: s.messages, isLoading: s.isLoading, error: s.error, dirtyScreens: s.dirtyScreens, answer: s.answer,
} : null)

const tabsWithCurrent = (s: TransactionState): TxnTab[] => {
  const cur = snapshot(s)
  if (!cur) return s.tabs
  return s.tabs.some((t) => t.id === cur.id) ? s.tabs.map((t) => (t.id === cur.id ? cur : t)) : [...s.tabs, cur]
}

// Wird bei jeder Abmeldung erhöht: Antworten aus der alten Sitzung verfallen.
let session = 0

export const useTransactionStore = create<TransactionState>((set, get) => {
  // Ändert eine Transaktion dort, wo sie gerade liegt: aktiv oder als Snapshot.
  const patchTxn = (txnId: string, patch: (cur: TxnState) => Partial<TxnState>) =>
    set((s) => (s.txnId === txnId ? patch(s) : { tabs: s.tabs.map((t) => (t.id === txnId ? { ...t, ...patch(t) } : t)) }))

  const removeTxn = (txnId: string | null) =>
    set((s) => ({
      tabs: s.tabs.filter((t) => t.id !== txnId),
      ...(s.txnId === txnId ? { ...EMPTY, txnId: null, actionCode: null } : {}),
    }))

  return {
    ...EMPTY,
    txnId: null,
    actionCode: null,
    isStarting: false,
    tabs: [],

    startTransaction: async (actionCode, params) => {
      if (get().isStarting) return
      const startedIn = session
      set({ isStarting: true, error: null })
      try {
        const response = await service().request('txn.start', { action_code: actionCode, params })
        if (session !== startedIn) return
        const tab: TxnTab = { ...EMPTY, ...fromScreen(response.screen), id: response.txn_id, code: actionCode }
        const { id, code, ...state } = tab
        // Erst jetzt sichern: Der Benutzer kann inzwischen weitergearbeitet oder den Tab gewechselt haben.
        set((s) => ({ ...state, tabs: [...tabsWithCurrent(s), tab], txnId: id, actionCode: code, isStarting: false }))
      } catch (error) {
        if (session !== startedIn) return
        set({ isStarting: false, error: errorText(error, 'errStart', { code: actionCode }) })
        throw error
      }
    },

    sendInput: async (okCode, pick) => {
      const { txnId, fieldValues, tableControlData, isLoading, isStarting } = get()
      if (!txnId) throw new UiError('errNoTransaction')
      if (isLoading || isStarting) return

      set({ isLoading: true, error: null })
      try {
        const response = await service().request('screen.input', {
          txn_id: txnId, ok_code: okCode, field_values: fieldValues, table_control_data: tableControlData, pick,
        })
        const action = response.navigate?.action
        if (response.navigate && (action === 'back' || action === 'close' || action === 'new_txn')) {
          if (get().txnId === txnId) {
            set({ isLoading: false })
            get().navigate(response.navigate)
          } else {
            removeTxn(txnId)
          }
          return
        }
        patchTxn(txnId, (cur) => ({ ...fromScreen(response.screen), dirtyScreens: dirtyAfter(cur, okCode, response.screen) }))
      } catch (error) {
        patchTxn(txnId, (cur) => ({
          isLoading: false,
          error: errorText(error, 'errRequest'),
          fieldValues: withoutSecrets(cur.screen, cur.fieldValues),
        }))
        throw error
      }
    },

    queryValues: async (name, query) => {
      const { txnId } = get()
      if (!txnId) throw new UiError('errNoTransaction')
      return (await service().request('valuehelp.query', { txn_id: txnId, name, query })).values ?? []
    },

    // Während einer Anfrage nicht änderbar: Die Antwort würde die Eingabe überschreiben.
    setFieldValue: (name, value) => {
      set((s) => (s.isLoading ? {} : { fieldValues: { ...s.fieldValues, [name]: value }, dirtyScreens: markDirty(s) }))
    },

    updateTable: (name, update) => {
      set((s) => {
        const rows = s.tableControlData[name] ?? s.screen?.table_controls.find((t) => t.name === name)?.rows
        if (s.isLoading || !rows) return {}
        return { tableControlData: { ...s.tableControlData, [name]: update(rows) }, dirtyScreens: markDirty(s) }
      })
    },

    // Lokale Statusmeldung anzeigen (z. B. Hilfe, /H-/O-/I-Befehle, Aktionsfehler)
    showMessage: (text, type = 'I') => {
      set((state) => ({ messages: [...state.messages, { type, text: tx(text), ui: text, id: 'USER' }] }))
    },

    applyScreenDelta: (updates, messages) => {
      set((state) => ({
        answer: ++answers,
        fieldValues: { ...state.fieldValues, ...updates },
        screen: state.screen ? {
          ...state.screen,
          fields: state.screen.fields.map(f => ({
            ...f,
            value: updates[f.name] !== undefined
              ? (updates[f.name] as string | number | boolean | null | undefined)
              : f.value,
          })),
          messages: messages ? [...state.screen.messages, ...messages] : state.screen.messages,
        } : null,
      }))
    },

    setScreen: (screen) => set({ screen, messages: screen.messages }),

    // Transaktion am Server beenden, damit deren Sperren sofort frei werden.
    endTransaction: (txnId) => {
      try {
        service().notify('txn.end', { txn_id: txnId })
      } catch {
        // Keine Verbindung: der Server räumt beim Verbindungsende selbst auf.
      }
    },

    navigate: (action) => {
      const { txnId } = get()
      switch (action.action) {
        case 'back': // vom Server ausgelöst, dort bereits beendet
        case 'close':
          if (action.action === 'close' && txnId) get().endTransaction(txnId)
          removeTxn(txnId)
          break
        case 'new_txn':
          if (action.target) {
            // Fehler steht bereits im Store (error)
            get().startTransaction(action.target).catch(() => {})
          }
          break
      }
    },

    switchTab: (id) => {
      set((s) => {
        const tab = s.tabs.find((t) => t.id === id)
        if (!tab || id === s.txnId) return {}
        const { id: txnId, code, ...state } = tab
        return { ...state, tabs: tabsWithCurrent(s), txnId, actionCode: code }
      })
    },

    closeTab: (id) => {
      get().endTransaction(id)
      removeTxn(id)
    },

    clearTransaction: () => {
      session++
      set({ ...EMPTY, txnId: null, actionCode: null, isStarting: false, tabs: [] })
    },

    changeLanguage: async (language) => {
      const startedIn = session
      const current = () => session === startedIn && useUiStore.getState().language === language
      try {
        await service().request('session.language', { language })
      } catch {
        return // Keine Verbindung: Die nächste Anmeldung am WebSocket überträgt die Sprache.
      }
      // Erst jetzt sammeln: Der Server antwortet der Reihe nach, vorher gestartete Transaktionen sind da.
      if (!current()) return
      await Promise.all(tabsWithCurrent(get()).map(async ({ id }) => {
        try {
          const screen = await service().request('screen.render', { txn_id: id })
          if (current()) patchTxn(id, (cur) => relabel(cur, screen))
        } catch {
          // Transaktion inzwischen beendet: Die Maske behält ihren Stand.
        }
      }))
    },

    setError: (error) => set({ error }),
  }
})

function markDirty(s: TxnState): string[] {
  const id = s.screen?.screen_id
  return !id || s.dirtyScreens.includes(id) ? s.dirtyScreens : [...s.dirtyScreens, id]
}
