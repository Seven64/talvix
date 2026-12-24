// Spielt ein geprüftes Skript ab: über dieselben Aktionen des transactionStore wie die Oberfläche,
// also mit denselben Rechten, Sperren und Prüfungen. Jeder Schritt läuft höchstens einmal; bei
// unerwarteter Maske, Fehlermeldung oder Verbindungsabbruch endet der Lauf.
import type { ScreenField, ScreenModel } from '@shared/types'
import { UiError, errorText, type UiKey, type UiParams, type UiText } from '../i18n'
import { setCell } from '../components/TableControl'
import { useAuthStore } from '../stores/authStore'
import { scriptingOn } from '../stores/optionsStore'
import { offersFunction, service, useTransactionStore } from '../stores/transactionStore'
import { isAdminScreen, isSecretField, type ExpectedMessage, type Script, type Step } from './script'

export interface RunResult {
  result: 'done' | 'stopped' | 'failed'
  /** vollständig ausgeführte Schritte */
  done: number
  error?: UiText
  /** Ergebnis der Schritte „read“ */
  values: { field: string; value: string }[]
}

/** Funktionen, die der Client selbst ausführt: den Modus schließen */
export const LEAVE_CODES = ['CANCEL', 'EXIT', 'F12']

const LOCK_KEY = 'talvix-locked'
const fail = (key: UiKey, params?: UiParams): never => { throw new UiError(key, params) }
const state = () => useTransactionStore.getState()

/** Schwerste Meldung des Servers in der Maske; eigene Hinweise der Oberfläche zählen nicht. */
export function serverMessage(messages: ReturnType<typeof state>['messages']): ExpectedMessage | undefined {
  const own = messages.filter((m) => !m.ui).map((m) => ('AX'.includes(m.type) ? 'E' : m.type))
  return (['E', 'W', 'S', 'I'] as const).find((type) => own.includes(type))
}

const wait = (ms: number, signal: AbortSignal) => new Promise<void>((resolve) => {
  if (signal.aborted) return resolve()
  const end = () => { clearTimeout(timer); signal.removeEventListener('abort', end); resolve() }
  const timer = setTimeout(end, ms)
  signal.addEventListener('abort', end)
})

function fieldOf(screen: ScreenModel, name: string): ScreenField {
  const field = screen.fields.find((f) => f.name === name)
  if (!field) return fail('scriptNoField', { name })
  if (isSecretField(field)) fail('scriptSecret', { name })
  return field
}

function checkValue(target: { readonly?: boolean; length?: number; options?: { value: string }[] }, name: string, value: string) {
  if (target.readonly) fail('scriptReadonly', { name })
  if (target.length && value.length > target.length) fail('scriptTooLong', { name, n: target.length })
  if (value && target.options?.length && !target.options.some((o) => o.value === value)) fail('scriptNoOption', { name })
}

function setTableCell(screen: ScreenModel, step: Extract<Step, { do: 'cell' }>) {
  const control = screen.table_controls.find((c) => c.name === step.table)
  if (!control) return fail('scriptNoTable', { name: step.table })
  const col = control.columns.findIndex((c) => c.field === step.column)
  const column = control.columns[col]
  if (!column) return fail('scriptNoField', { name: step.column })
  if (isSecretField({ name: column.field })) fail('scriptSecret', { name: step.column })
  checkValue({ ...column, readonly: !column.editable }, step.column, step.value)
  const count = (state().tableControlData[control.name] ?? control.rows).length
  const append = step.row === count + 1 && !!control.editable
  if (step.row > count && !append) fail('scriptNoRow', { n: step.row })
  const width = control.columns.length
  state().updateTable(control.name, (rows) => setCell(append ? [...rows, Array<string>(width).fill('')] : rows, step.row - 1, col, width, step.value))
}

/** Führt die Schritte aus. Wirft beim ersten Problem; progress erhält die Zahl der fertigen Schritte. */
async function execute(steps: Step[], values: RunResult['values'], signal: AbortSignal, stepDelay: number, progress: (done: number) => void) {
  let txnId = state().txnId
  // Die Antwort auf den letzten Schritt verlangt „expect“, bevor es weitergeht.
  let changed = false
  let failed = false

  const guard = () => {
    const st = state()
    if (!useAuthStore.getState().isAuthenticated || localStorage.getItem(LOCK_KEY) === '1') fail('scriptSession')
    if (!scriptingOn()) fail('scriptOff')
    if (st.txnId !== txnId || st.isLoading || st.isStarting) fail('scriptInterfered')
    if (st.lost || st.pending !== null) fail('errOutcomePending')
    if (st.screen && isAdminScreen(st.screen)) fail('scriptAdmin')
  }
  const answered = (before: string | undefined) => {
    const st = state()
    txnId = st.txnId
    changed = st.screen !== null && st.screen.screen_id !== before
    failed = serverMessage(st.messages) === 'E'
  }

  for (const [i, step] of steps.entries()) {
    if (signal.aborted) return
    guard()
    if (step.do !== 'expect' && step.do !== 'pause') {
      if (failed) fail('scriptMessageE')
      if (changed) fail('scriptScreen', { found: state().screen?.screen_id ?? '–' })
    }
    const { screen } = state()
    if (!screen && !['start', 'pause', 'expect'].includes(step.do)) fail('scriptNoScreen')
    const current = screen as ScreenModel

    switch (step.do) {
      case 'start':
        await state().startTransaction(step.code)
        answered(undefined)
        break
      case 'set':
        checkValue(fieldOf(current, step.field), step.field, step.value)
        state().setFieldValue(step.field, step.value)
        break
      case 'cell':
        setTableCell(current, step)
        break
      case 'press':
        if (LEAVE_CODES.includes(step.code)) {
          state().closeTab(txnId!)
          answered(current.screen_id)
          break
        }
        if (step.code !== 'ENTER' && !offersFunction(current, step.code)) fail('scriptNoFunction', { code: step.code })
        await state().sendInput(step.code)
        answered(current.screen_id)
        break
      case 'expect': {
        const type = serverMessage(state().messages)
        if (step.screen && step.screen !== screen?.screen_id) fail('scriptScreen', { found: screen?.screen_id ?? '–' })
        if (step.message && step.message !== type) fail(type === 'E' ? 'scriptMessageE' : 'scriptMessage', { type: step.message })
        if (step.screen) changed = false
        if (step.message) failed = false
        break
      }
      case 'read': {
        const field = fieldOf(current, step.field)
        values.push({ field: step.field, value: String(state().fieldValues[step.field] ?? field.value ?? '') })
        break
      }
      case 'pause':
        await wait(step.ms, signal)
        if (signal.aborted) return
    }
    progress(i + 1)
    if (stepDelay > 0) await wait(stepDelay, signal)
  }
  if (failed) fail('scriptMessageE')
}

/** Spielt das Skript ab. Beginn und Ende stehen im Audit-Log des Servers. */
export async function runScript(script: Script, signal: AbortSignal, onProgress: (done: number) => void, stepDelay = 120): Promise<RunResult> {
  const values: RunResult['values'] = []
  let done = 0
  let runId: string
  try {
    if (!scriptingOn()) fail('scriptOff')
    runId = (await service().request('script.start', { name: script.name, steps: script.steps.length })).run_id
  } catch (err) {
    return { result: 'failed', done, values, error: errorText(err, 'errRequest') }
  }
  let outcome: RunResult
  try {
    await execute(script.steps, values, signal, stepDelay, (n) => { done = n; onProgress(n) })
    outcome = { result: done === script.steps.length ? 'done' : 'stopped', done, values }
  } catch (err) {
    outcome = { result: 'failed', done, values, error: errorText(err, 'errRequest') }
  }
  // Ohne Verbindung protokolliert der Server das Ende selbst.
  await service().request('script.end', { run_id: runId, result: outcome.result, steps_done: done }).catch(() => {})
  return outcome
}
