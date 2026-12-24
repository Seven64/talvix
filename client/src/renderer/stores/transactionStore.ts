// Transaction store for managing active transaction state
import { create } from 'zustand'
import type { ScreenModel, Message, NavigateAction, TableControl, TablePick, ValueOption } from '@shared/types'
import { getWebSocketService } from '@/services/websocket'
import { getMockWebSocketService } from '@/services/websocket.mock'
import { ServerError } from '@/services/http'
import { UiError, errorText, tx, type UiKey, type UiText } from '../i18n'
import { useAuthStore } from './authStore'
import { rememberFields } from './personalStore'
import { useUiStore, type UiLanguage } from './uiStore'

type Rows = unknown[][]

/** So viele Modi (offene Transaktionen) sind gleichzeitig erlaubt. */
export const MAX_MODES = 6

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
  /** Stand laut Server (Zahl der ausgeführten Schritte) */
  step?: number
  /** Funktionscode, dessen Ergebnis wegen eines Abbruchs unbekannt ist; bis zur Klärung ist die Maske gesperrt */
  pending: string | null
  /** Der Server kennt die Transaktion nicht mehr; unknown: auch das Ergebnis der letzten Aktion nicht */
  lost: false | 'lost' | 'unknown'
  /** Je Maske der Stand des Servers vor den ungesicherten Eingaben */
  base: Record<string, ScreenModel>
  /** Ungesicherte Eingaben verlassener Masken */
  drafts: Record<string, Draft>
}

type Draft = Pick<TxnState, 'fieldValues' | 'tableControlData'>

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
  /** Lokale Meldung; code ist der Fehlercode des Servers, falls es einen gibt. */
  showMessage: (text: UiText, type?: Message['type'], code?: string) => void
  applyScreenDelta: (updates: Record<string, unknown>, messages?: Message[]) => void
  setScreen: (screen: ScreenModel) => void
  navigate: (action: NavigateAction) => void
  switchTab: (id: string) => void
  closeTab: (id: string) => void
  /** Nach dem Wiederverbinden: offene Transaktionen am Server fortsetzen. Wiederholt keine Aktion. */
  resumeTransactions: () => Promise<void>
  /** Verlorene Transaktion neu starten und die Eingaben übernehmen, ohne zu sichern. */
  reopenTransaction: (id: string) => Promise<void>
  endTransaction: (txnId: string) => void
  clearTransaction: () => void
  /** Sprache am Server umstellen und alle offenen Masken neu beschriften. */
  changeLanguage: (language: UiLanguage) => Promise<void>
  setError: (error: UiText | null) => void
}

const EMPTY: TxnState = {
  screen: null, fieldValues: {}, tableControlData: {}, messages: [], isLoading: false, error: null, dirtyScreens: [], answer: 0,
  pending: null, lost: false, base: {}, drafts: {},
}

/** Die Aktion wurde gesendet, aber es kam keine Antwort. */
const outcomeUnknown = (err: unknown) => err instanceof UiError && typeof err.text === 'object'
  && ['errTimeout', 'errConnectionLost', 'errConnectionClosed'].includes(err.text.key)

const localMessage = (text: UiText, type: Message['type'], id?: string): ScreenMessage => ({ type, text: tx(text), ui: text, id })

export const errorCode = (err: unknown): string | undefined => (err instanceof ServerError ? err.code : undefined)

/** Fehlercode oder Nummer einer Meldung */
export const messageCode = (m: Message): string | undefined => [m.id, m.number].filter(Boolean).join(' ') || undefined

const log = (messages: ScreenMessage[], txn: string | null) => {
  const { logMessage } = useUiStore.getState()
  for (const m of messages) logMessage({ type: m.type, text: m.ui ?? m.text, code: messageCode(m), txn: txn ?? undefined })
}

// Eigene Fehlermeldungen gelten nur bis zur nächsten Aktion.
const withoutLocalErrors = (messages: ScreenMessage[]) => messages.filter((m) => !(m.ui && m.type === 'E'))

const RESUME_RETRY_MS = 5000

export const service = () => (useAuthStore.getState().demoMode ? getMockWebSocketService() : getWebSocketService())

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

// Antwort auf eine Aktion übernehmen und merken, was für ein Neuöffnen nötig wäre.
function answered(cur: TxnState, okCode: string, { screen, step }: { screen: ScreenModel; step?: number }): Partial<TxnState> {
  const dirtyScreens = dirtyAfter(cur, okCode, screen)
  const drafts = Object.fromEntries(Object.entries(cur.drafts).filter(([id]) => dirtyScreens.includes(id)))
  const left = cur.screen?.screen_id
  if (left && left !== screen.screen_id && dirtyScreens.includes(left)) {
    drafts[left] = { fieldValues: withoutSecrets(cur.screen, cur.fieldValues), tableControlData: cur.tableControlData }
  }
  const id = screen.screen_id
  const base = { ...cur.base, [id]: (dirtyScreens.includes(id) && cur.base[id]) || screen }
  return { ...fromScreen(screen), step, pending: null, error: null, dirtyScreens, base, drafts }
}

const serverValues = (s: ScreenModel) =>
  JSON.stringify([s.fields.map((f) => [f.name, f.value ?? '']), s.table_controls.map((c) => [c.name, c.rows])])

// Eingaben auf eine frische Maske legen; schreibgeschützte und geheime Felder bleiben beim Server.
function overlay(cur: TxnState, screen: ScreenModel, draft: Draft): Partial<TxnState> {
  const fieldValues = { ...cur.fieldValues }
  for (const f of screen.fields) if (!f.readonly && !f.secret && f.name in draft.fieldValues) fieldValues[f.name] = draft.fieldValues[f.name]
  const tableControlData = { ...cur.tableControlData }
  for (const c of screen.table_controls) if (isEditableTable(c) && draft.tableControlData[c.name]) tableControlData[c.name] = draft.tableControlData[c.name]
  return { fieldValues, tableControlData, dirtyScreens: [screen.screen_id] }
}

const snapshot = (s: TransactionState): TxnTab | null => (s.txnId && s.screen ? {
  id: s.txnId, code: s.actionCode ?? '', screen: s.screen,
  fieldValues: withoutSecrets(s.screen, s.fieldValues), tableControlData: s.tableControlData,
  messages: s.messages, isLoading: s.isLoading, error: s.error, dirtyScreens: s.dirtyScreens, answer: s.answer,
  step: s.step, pending: s.pending, lost: s.lost, base: s.base, drafts: s.drafts,
} : null)

/** Alle Modi in der Reihenfolge der Tabs, der aktive mit seinem aktuellen Stand. */
export const tabsWithCurrent = (s: TransactionState): TxnTab[] => {
  const cur = snapshot(s)
  if (!cur) return s.tabs
  return s.tabs.some((t) => t.id === cur.id) ? s.tabs.map((t) => (t.id === cur.id ? cur : t)) : [...s.tabs, cur]
}

// Wird bei jeder Abmeldung erhöht: Antworten aus der alten Sitzung verfallen.
let session = 0

// Ohne Verbindung geschlossene Tabs: ihr Ende erfährt der Server nach dem Wiederverbinden.
let unsentEnds: string[] = []

export const useTransactionStore = create<TransactionState>((set, get) => {
  // Ändert eine Transaktion dort, wo sie gerade liegt: aktiv oder als Snapshot.
  const patchTxn = (txnId: string, patch: (cur: TxnState) => Partial<TxnState>) =>
    set((s) => (s.txnId === txnId ? patch(s) : { tabs: s.tabs.map((t) => (t.id === txnId ? { ...t, ...patch(t) } : t)) }))

  /** Nimmt einen Modus heraus. War es der sichtbare, rückt sein Nachbar nach. */
  const removeTxn = (txnId: string | null) =>
    set((s) => {
      const tabs = s.tabs.filter((t) => t.id !== txnId)
      if (s.txnId !== txnId) return { tabs }
      const next = tabs[Math.min(Math.max(0, s.tabs.findIndex((t) => t.id === txnId)), tabs.length - 1)]
      if (!next) return { ...EMPTY, tabs, txnId: null, actionCode: null }
      const { id, code, ...state } = next
      return { ...state, tabs, txnId: id, actionCode: code }
    })

  return {
    ...EMPTY,
    txnId: null,
    actionCode: null,
    isStarting: false,
    tabs: [],

    startTransaction: async (actionCode, params) => {
      if (get().isStarting) return
      // Verlorene zählen nicht: Der Server hält sie nicht mehr, und Neuöffnen braucht den Platz.
      if (tabsWithCurrent(get()).filter((tab) => !tab.lost).length >= MAX_MODES) throw new UiError('errMaxModes', { n: MAX_MODES })
      const startedIn = session
      set((s) => ({ isStarting: true, error: null, messages: withoutLocalErrors(s.messages) }))
      try {
        const response = await service().request('txn.start', { action_code: actionCode, params })
        if (session !== startedIn) return
        const tab: TxnTab = { ...EMPTY, ...fromScreen(response.screen), id: response.txn_id, code: actionCode,
          step: response.step, base: { [response.screen.screen_id]: response.screen } }
        const { id, code, ...state } = tab
        // Erst jetzt sichern: Der Benutzer kann inzwischen weitergearbeitet oder den Tab gewechselt haben.
        set((s) => ({ ...state, tabs: [...tabsWithCurrent(s), tab], txnId: id, actionCode: code, isStarting: false }))
        log(response.screen.messages, code)
      } catch (error) {
        if (session !== startedIn) return
        set({ isStarting: false, error: errorText(error, 'errStart', { code: actionCode }) })
        throw error
      }
    },

    sendInput: async (okCode, pick) => {
      const { txnId, actionCode, screen, fieldValues, tableControlData, isLoading, isStarting, step, pending, lost } = get()
      if (!txnId) throw new UiError('errNoTransaction')
      if (isLoading || isStarting) return
      if (lost) throw new UiError('errTxnLost')
      if (pending !== null) throw new UiError('errOutcomePending')

      set((s) => ({ isLoading: true, error: null, messages: withoutLocalErrors(s.messages) }))
      try {
        const response = await service().request('screen.input', {
          txn_id: txnId, ok_code: okCode, field_values: fieldValues, table_control_data: tableControlData, pick, step,
        })
        const action = response.navigate?.action
        const failed = response.screen.messages.some((m) => 'EAX'.includes(m.type))
        if (screen && okCode !== 'BACK' && !failed) rememberFields(screen, fieldValues)
        if (response.navigate && (action === 'back' || action === 'close' || action === 'new_txn')) {
          if (get().txnId === txnId) {
            set({ isLoading: false })
            get().navigate(response.navigate)
          } else {
            removeTxn(txnId)
          }
          return
        }
        patchTxn(txnId, (cur) => answered(cur, okCode, response))
        log(response.screen.messages, actionCode)
      } catch (cause) {
        const code = cause instanceof ServerError ? cause.code : ''
        const gone = code === 'TXN_NOT_ACTIVE'
        const outOfSync = code === 'TXN_OUT_OF_SYNC'
        const error = gone ? new UiError('errTxnLost') : cause
        patchTxn(txnId, (cur) => ({
          isLoading: false,
          error: errorText(error, 'errRequest'),
          fieldValues: withoutSecrets(cur.screen, cur.fieldValues),
          lost: gone ? 'lost' : cur.lost,
          pending: outOfSync || outcomeUnknown(cause) ? okCode : null,
        }))
        if (outOfSync) void get().resumeTransactions()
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
      set((s) => (s.isLoading || s.pending !== null ? {} : { fieldValues: { ...s.fieldValues, [name]: value }, dirtyScreens: markDirty(s) }))
    },

    updateTable: (name, update) => {
      set((s) => {
        const rows = s.tableControlData[name] ?? s.screen?.table_controls.find((t) => t.name === name)?.rows
        if (s.isLoading || s.pending !== null || !rows) return {}
        return { tableControlData: { ...s.tableControlData, [name]: update(rows) }, dirtyScreens: markDirty(s) }
      })
    },

    // Lokale Statusmeldung anzeigen (z. B. Hinweise zu Befehlen, Aktionsfehler)
    showMessage: (text, type = 'I', code) => {
      const message = localMessage(text, type, code)
      // Die neue Meldung löst eine frühere eigene Fehlermeldung ab.
      set((state) => ({ error: null, messages: [...withoutLocalErrors(state.messages), message] }))
      log([message], get().actionCode)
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
        if (service().notify('txn.end', { txn_id: txnId }) === false) unsentEnds.push(txnId)
      } catch {
        // Kein Dienst: Es gibt auch keine Transaktion am Server.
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

    resumeTransactions: async () => {
      const startedIn = session
      const ends = unsentEnds
      unsentEnds = []
      ends.forEach((id) => get().endTransaction(id))
      const ids = tabsWithCurrent(get()).filter((tab) => !tab.lost).map((tab) => tab.id)
      if (ids.length === 0) return
      let answer
      try {
        answer = await service().request('txn.resume', { txn_ids: ids })
      } catch (err) {
        // Erneuter Abbruch: Das nächste Verbinden versucht es wieder. Nur eine Ablehnung braucht einen eigenen Versuch.
        if (err instanceof ServerError) setTimeout(() => { if (session === startedIn) void get().resumeTransactions() }, RESUME_RETRY_MS)
        return
      }
      if (session !== startedIn) return
      for (const id of answer.missing) {
        patchTxn(id, (cur) => ({
          lost: cur.pending !== null ? 'unknown' : 'lost', pending: null, isLoading: false, error: null, messages: withoutLocalErrors(cur.messages),
        }))
      }
      for (const txn of answer.txns) {
        const before = tabsWithCurrent(get()).find((tab) => tab.id === txn.txn_id)
        if (before && !before.isLoading && before.step !== txn.step) log(txn.screen.messages, before.code)
        patchTxn(txn.txn_id, (cur) => {
          if (cur.isLoading) return {} // Eine neuere Aktion läuft bereits auf dieser Verbindung.
          const note = (key: UiKey, type: Message['type']) => localMessage({ key }, type)
          if (cur.step !== txn.step) {
            const next = answered(cur, cur.pending ?? '', txn)
            return { ...next, messages: [...txn.screen.messages, note('resumeServerState', 'I')] }
          }
          const kept = withoutLocalErrors(cur.messages)
          const messages = cur.pending !== null ? [...kept, note('resumeNotDone', 'W')] : kept
          // Die Sprache kann ohne Verbindung gewechselt haben; Eingaben bleiben stehen.
          const relabeled = cur.screen?.title === txn.screen.title ? {} : relabel({ ...cur, messages }, txn.screen)
          return { messages, ...relabeled, pending: null, error: null }
        })
      }
    },

    reopenTransaction: async (id) => {
      const old = tabsWithCurrent(get()).find((tab) => tab.id === id)
      if (!old?.screen || !old.lost || get().isStarting) return
      const startedIn = session
      await get().startTransaction(old.code)
      const newId = get().txnId
      if (session !== startedIn || !newId || newId === id) return

      const target = old.screen
      const active = () => session === startedIn && get().txnId === newId
      let existing = false
      if (get().screen?.screen_id !== target.screen_id) {
        // Einstiegsmaske: denselben Beleg öffnen. Das liest und sperrt nur.
        const key = get().screen?.fields.find((f) => !f.readonly && !f.secret && target.fields.some((o) => o.name === f.name && o.readonly && o.value))
        if (key) {
          existing = true
          get().setFieldValue(key.name, target.fields.find((o) => o.name === key.name)!.value)
          await get().sendInput('ENTER')
          if (!active()) return
        }
      }
      const fresh = get().screen!
      const same = fresh.screen_id === target.screen_id
      const draft = same ? old : old.drafts[fresh.screen_id]
      const base = old.base[fresh.screen_id]
      // Inzwischen geänderter Beleg: Alte Eingaben dürfen fremde Änderungen nicht still überschreiben.
      const changed = existing && (!base || serverValues(base) !== serverValues(fresh))
      if (draft && !changed) patchTxn(newId, (cur) => overlay(cur, fresh, draft))
      if (same && !changed) {
        removeTxn(id)
        get().showMessage({ key: 'reopened' }, 'W')
      } else {
        get().showMessage({ key: changed ? 'reopenChanged' : 'reopenManual' }, 'W')
      }
    },

    clearTransaction: () => {
      session++
      unsentEnds = []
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
