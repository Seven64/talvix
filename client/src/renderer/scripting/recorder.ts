// Zeichnet Eingaben auf: umhüllt für die Dauer der Aufzeichnung die Aktionen des transactionStore.
// Festgehalten wird beim Auslösen einer Funktion, was sich gegenüber der Maske des Servers geändert
// hat, nicht jeder Tastendruck. Geheime Felder und die Benutzerpflege werden nie aufgezeichnet.
import type { ScreenModel } from '@shared/types'
import type { UiKey } from '../i18n'
import { isEditableTable, useTransactionStore } from '../stores/transactionStore'
import { LEAVE_CODES, serverMessage } from './runner'
import { MAX_STEPS, isAdminCode, isAdminScreen, isSecretField, type Step } from './script'

type Store = ReturnType<typeof useTransactionStore.getState>
type Entered = Pick<Store, 'fieldValues' | 'tableControlData'>

const asText = (v: unknown) => String(v ?? '')

/** Änderungen gegenüber der gelieferten Maske; null, wenn sie sich nicht als Schritte ausdrücken lassen. */
export function inputSteps(screen: ScreenModel, { fieldValues, tableControlData }: Entered): { steps: Step[]; secrets: boolean } | null {
  const steps: Step[] = []
  let secrets = false
  for (const field of screen.fields) {
    const value = asText(fieldValues[field.name] ?? field.value)
    if (field.readonly || value === asText(field.value)) continue
    if (isSecretField(field)) secrets = true
    else steps.push({ do: 'set', field: field.name, value })
  }
  for (const control of screen.table_controls.filter(isEditableTable)) {
    const rows = tableControlData[control.name] ?? control.rows
    if (rows.length < control.rows.length) return null // gelöschte Zeile
    rows.forEach((row, r) => control.columns.forEach((column, c) => {
      const value = asText(row[c])
      if (!column.editable || value === asText(control.rows[r]?.[c])) return
      if (isSecretField({ name: column.field })) secrets = true
      else steps.push({ do: 'cell', table: control.name, row: r + 1, column: column.field, value })
    }))
  }
  return { steps, secrets }
}

/** Erwartung aus der Antwort des Servers; nach dem Schließen gibt es keine. */
function expectation({ screen, messages }: Pick<Store, 'screen' | 'messages'>): Step[] {
  if (!screen) return []
  const message = serverMessage(messages)
  return [{ do: 'expect', screen: screen.screen_id, ...(message && { message }) }]
}

export interface Recording {
  /** Beendet die Aufzeichnung und stellt die Aktionen wieder her. */
  stop: () => { steps: Step[]; secrets: boolean }
}

/** onEnd meldet, warum die Aufzeichnung von selbst nicht weitergehen kann. */
export function startRecording(onChange: (count: number) => void, onEnd: (reason: UiKey) => void): Recording {
  const { startTransaction, sendInput, switchTab, closeTab } = useTransactionStore.getState()
  const state = () => useTransactionStore.getState()
  const steps: Step[] = []
  let secrets = false
  let active = true

  const end = (reason: UiKey) => { if (active) onEnd(reason) }
  const add = (...next: Step[]) => {
    if (!active) return
    if (steps.length + next.length > MAX_STEPS) { end('scriptEndFull'); return }
    steps.push(...next)
    onChange(steps.length)
  }

  const opened = state().screen
  if (opened) steps.push(...expectation(state()))

  useTransactionStore.setState({
    startTransaction: async (code, params) => {
      if (isAdminCode(code)) end('scriptEndAdmin')
      const before = state().txnId
      await startTransaction(code, params)
      const st = state()
      if (st.txnId !== before && st.screen) add({ do: 'start', code: code.trim().toUpperCase() }, ...expectation(st))
    },

    sendInput: async (okCode, pick) => {
      const before = state()
      if (pick) end('scriptEndPick')
      if (before.screen && isAdminScreen(before.screen)) end('scriptEndAdmin')
      const input = before.screen && inputSteps(before.screen, before)
      if (before.screen && !input) end('scriptEndRows')
      try {
        await sendInput(okCode, pick)
      } catch (err) {
        end('scriptEndError') // Ob die Aktion ausgeführt wurde, ist offen.
        throw err
      }
      const st = state()
      const sent = !before.isLoading && !before.isStarting && (st.txnId !== before.txnId || st.answer !== before.answer)
      if (!input || !sent) return
      secrets ||= input.secrets
      add(...input.steps, { do: 'press', code: okCode }, ...(st.txnId === before.txnId ? expectation(st) : []))
    },

    switchTab: (id) => {
      if (id !== state().txnId) end('scriptEndTab')
      switchTab(id)
    },

    closeTab: (id) => {
      if (id === state().txnId) add({ do: 'press', code: LEAVE_CODES[0] })
      closeTab(id)
    },
  })

  return {
    stop: () => {
      if (active) useTransactionStore.setState({ startTransaction, sendInput, switchTab, closeTab })
      active = false
      return { steps, secrets }
    },
  }
}
