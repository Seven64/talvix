// UI-Scripting: strenge Prüfung beim Laden, Ablauf, Abbruch, Aufzeichnung, geheime Felder.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ScreenModel } from '@shared/types'
import { UiError } from '../i18n'
import { ServerError } from '../services/http'
import { useAuthStore } from '../stores/authStore'
import { useOptionsStore } from '../stores/optionsStore'
import { useTransactionStore } from '../stores/transactionStore'
import { startRecording } from './recorder'
import { runScript } from './runner'
import { MAX_SCRIPT_BYTES, MAX_STEPS, formatScript, parseScript, summarize, type Step } from './script'
import { useScriptStore } from './scriptStore'

const request = vi.hoisted(() => vi.fn())
const notify = vi.hoisted(() => vi.fn())
vi.mock('@/services/websocket', () => ({ getWebSocketService: vi.fn(() => ({ request, notify, disconnect: () => {} })) }))

const fn = (code: string) => ({ code, text: code, icon: '', enabled: true })
const entry = (over: Partial<ScreenModel> = {}): ScreenModel => ({
  screen_id: 'MM01.1', title: 'Material',
  fields: [
    { name: 'number', label: 'Nummer', type: 'CHAR', value: '', length: 5 },
    { name: 'unit', label: 'Einheit', type: 'SELECT', value: 'ST', options: [{ value: 'ST', text: 'Stück' }, { value: 'KG', text: 'kg' }] },
    { name: 'total', label: 'Summe', type: 'DEC', value: '7', readonly: true },
    { name: 'code_word', label: 'Kennung', type: 'CHAR', value: '', secret: true },
  ],
  table_controls: [{
    name: 'items', editable: true, rows: [['10', '']],
    columns: [{ field: 'pos', header: 'Pos', type: 'NUMC' }, { field: 'material', header: 'Material', type: 'CHAR', editable: true }],
  }],
  gui_status: { functions: [fn('SAVE'), fn('BACK')] },
  messages: [],
  ...over,
})
const saved = entry({ messages: [{ type: 'S', text: 'Material 4711 ist angelegt.' }] })

let replies: Record<string, (payload: Record<string, unknown>) => unknown>
const store = () => useTransactionStore.getState()
const sent = (op: string) => request.mock.calls.filter(([name]) => name === op).map(([, payload]) => payload)
const source = (steps: unknown[], extra = {}) => JSON.stringify({ talvix_script: 1, name: 'Test', steps, ...extra })
const run = (steps: Step[], signal = new AbortController().signal, progress: (n: number) => void = () => {}) =>
  runScript({ name: 'Test', steps }, signal, progress, 0)
const reason = (error: unknown) => (typeof error === 'object' && error !== null && 'key' in error ? error.key : error)
const rejects = (text: string) => {
  try { parseScript(text) } catch (err) { return reason((err as UiError).text) }
  return 'angenommen'
}

const START: Step[] = [{ do: 'start', code: 'MM01' }, { do: 'expect', screen: 'MM01.1' }]

beforeEach(() => {
  request.mockReset()
  notify.mockReset()
  localStorage.clear()
  replies = {
    'script.start': () => ({ run_id: 'run-1' }),
    'script.end': () => ({}),
    'txn.start': () => ({ txn_id: 't1', screen: entry(), step: 0 }),
    'screen.input': () => ({ screen: saved, step: 1 }),
  }
  request.mockImplementation(async (op: string, payload: Record<string, unknown>) => replies[op](payload))
  store().clearTransaction()
  useAuthStore.setState({ isAuthenticated: true, demoMode: false })
  useOptionsStore.setState({ scripting: true, scriptingAllowed: true })
})
afterEach(() => useAuthStore.setState({ isAuthenticated: false }))

describe('Prüfung beim Laden', () => {
  const pause = { do: 'pause', ms: 1 }

  it('nimmt ein gültiges Skript an und schreibt es unverändert zurück', () => {
    const steps: Step[] = [...START, { do: 'set', field: 'number', value: '4711' }, { do: 'cell', table: 'items', row: 1, column: 'material', value: 'M' },
      { do: 'press', code: 'SAVE' }, { do: 'expect', message: 'S' }, { do: 'read', field: 'number' }, { do: 'pause', ms: 10 }]
    const script = parseScript(source(steps))
    expect(script).toEqual({ name: 'Test', steps })
    expect(parseScript(formatScript(script))).toEqual(script)
    expect(summarize(script)).toEqual({ steps: 8, transactions: ['MM01'], functions: ['SAVE'], inputs: 2, reads: 1 })
  })

  it.each([
    ['kein JSON', 'alert(1)', 'scriptNotJson'],
    ['Liste', '[]', 'scriptNotJson'],
    ['ohne Version', JSON.stringify({ name: 'x', steps: [pause] }), 'scriptVersion'],
    ['andere Version', source([pause], { talvix_script: 2 }), 'scriptVersion'],
    ['zusätzliche Angabe', source([pause], { onload: 'x' }), 'scriptExtra'],
    ['leerer Name', source([pause], { name: ' ' }), 'scriptName'],
    ['Steuerzeichen im Namen', source([pause], { name: 'a\nb' }), 'scriptName'],
    ['ohne Schritte', source([]), 'scriptStepCount'],
    ['zu viele Schritte', source(Array(MAX_STEPS + 1).fill(pause)), 'scriptStepCount'],
    ['zu groß', source([pause], { name: 'x'.repeat(MAX_SCRIPT_BYTES) }), 'scriptTooLarge'],
    ['unbekannter Schritt', source([{ do: 'eval', code: '1' }]), 'scriptStepUnknown'],
    ['geerbter Name', source([{ do: 'constructor' }]), 'scriptStepUnknown'],
    ['unbekanntes Feld im Schritt', source([{ ...pause, then: 'x' }]), 'scriptStepInvalid'],
    ['fehlende Angabe', source([{ do: 'set', field: 'a' }]), 'scriptStepInvalid'],
    ['falscher Typ', source([{ do: 'set', field: 'a', value: 1 }]), 'scriptStepInvalid'],
    ['leere Erwartung', source([{ do: 'expect' }]), 'scriptStepInvalid'],
    ['zu lange Pause', source([{ do: 'pause', ms: 1e9 }]), 'scriptStepInvalid'],
    ['Zeile 0', source([{ do: 'cell', table: 'a', row: 0, column: 'b', value: '' }]), 'scriptStepInvalid'],
    ['Benutzerpflege', source([{ do: 'start', code: 'SU01' }]), 'scriptStepAdmin'],
    ['Benutzerpflege, eigener Code', source([{ do: 'start', code: 'SY.BEN.010' }]), 'scriptStepAdmin'],
    ['Listenzeile öffnen', source([{ do: 'press', code: 'PICK' }]), 'scriptStepFunction'],
    ['Passwortfeld setzen', source([{ do: 'set', field: 'password', value: 'x' }]), 'scriptStepSecret'],
    ['Passwortfeld lesen', source([{ do: 'read', field: 'KENNWORT' }]), 'scriptStepSecret'],
  ])('lehnt ab: %s', (_name, text, key) => {
    expect(rejects(text)).toBe(key)
  })
})

describe('Ablauf', () => {
  it('nutzt dieselben Anfragen wie die Oberfläche und protokolliert ohne Werte', async () => {
    const progress = vi.fn()
    const result = await run([...START,
      { do: 'set', field: 'number', value: '4711' }, { do: 'set', field: 'unit', value: 'KG' },
      { do: 'cell', table: 'items', row: 1, column: 'material', value: 'M1' }, { do: 'cell', table: 'items', row: 2, column: 'material', value: 'M2' },
      { do: 'press', code: 'SAVE' }, { do: 'expect', screen: 'MM01.1', message: 'S' }, { do: 'read', field: 'total' }], undefined, progress)
    expect(result).toEqual({ result: 'done', done: 9, values: [{ field: 'total', value: '7' }] })
    expect(progress).toHaveBeenLastCalledWith(9)
    expect(sent('screen.input')).toEqual([expect.objectContaining({
      txn_id: 't1', ok_code: 'SAVE', step: 0,
      field_values: { number: '4711', unit: 'KG', total: '7', code_word: '' }, table_control_data: { items: [['10', 'M1'], ['', 'M2']] },
    })])
    expect(sent('script.start')).toEqual([{ name: 'Test', steps: 9 }])
    expect(sent('script.end')).toEqual([{ run_id: 'run-1', result: 'done', steps_done: 9 }])
  })

  it.each([['Benutzer', { scripting: false }], ['Server', { scriptingAllowed: false }]])('läuft nicht, wenn der Schalter aus ist: %s', async (_who, off) => {
    useOptionsStore.setState(off)
    expect(await run(START)).toMatchObject({ result: 'failed', error: { key: 'scriptOff' } })
    expect(request).not.toHaveBeenCalled()
  })

  it('führt nichts aus, wenn der Server den Lauf ablehnt', async () => {
    replies['script.start'] = () => { throw new ServerError('SCRIPT_DISABLED', 'aus') }
    expect(await run(START)).toMatchObject({ result: 'failed', done: 0, error: 'aus' })
    expect(sent('txn.start')).toEqual([])
  })

  const press: Step = { do: 'press', code: 'SAVE' }
  it.each<[string, Step[], string, number]>([
    ['andere Maske als erwartet', [{ do: 'start', code: 'MM01' }, { do: 'expect', screen: 'MM02.1' }, press], 'scriptScreen', 0],
    ['neue Maske ohne Erwartung', [{ do: 'start', code: 'MM01' }, press], 'scriptScreen', 0],
    ['Feld fehlt', [...START, { do: 'set', field: 'gibtsnicht', value: '' }, press], 'scriptNoField', 0],
    ['Feld schreibgeschützt', [...START, { do: 'set', field: 'total', value: '1' }, press], 'scriptReadonly', 0],
    ['Feld laut Maske geheim', [...START, { do: 'set', field: 'code_word', value: 'x' }, press], 'scriptSecret', 0],
    ['geheimes Feld lesen', [...START, { do: 'read', field: 'code_word' }, press], 'scriptSecret', 0],
    ['Wert zu lang', [...START, { do: 'set', field: 'number', value: '123456' }, press], 'scriptTooLong', 0],
    ['Wert nicht zur Auswahl', [...START, { do: 'set', field: 'unit', value: 'XX' }, press], 'scriptNoOption', 0],
    ['Spalte schreibgeschützt', [...START, { do: 'cell', table: 'items', row: 1, column: 'pos', value: '1' }, press], 'scriptReadonly', 0],
    ['Zeile fehlt', [...START, { do: 'cell', table: 'items', row: 3, column: 'material', value: '1' }, press], 'scriptNoRow', 0],
    ['Funktion nicht angeboten', [...START, { do: 'press', code: 'DELETE' }], 'scriptNoFunction', 0],
    ['erwartete Meldung fehlt', [...START, press, { do: 'expect', message: 'W' }, press], 'scriptMessage', 1],
    ['keine Transaktion offen', [press], 'scriptNoScreen', 0],
  ])('bricht ab: %s', async (_name, steps, key, inputs) => {
    const result = await run(steps)
    expect([result.result, reason(result.error)]).toEqual(['failed', key])
    expect(sent('screen.input')).toHaveLength(inputs)
    expect(sent('script.end')).toEqual([{ run_id: 'run-1', result: 'failed', steps_done: result.done }])
  })

  it('bricht bei einer Fehlermeldung ab, auch nach dem letzten Schritt; erwartete Fehler sind erlaubt', async () => {
    replies['screen.input'] = () => ({ screen: entry({ messages: [{ type: 'E', text: 'Nummer ist Pflicht' }] }), step: 1 })
    expect(await run([...START, press])).toMatchObject({ result: 'failed', error: { key: 'scriptMessageE' } })
    expect(await run([...START, press, { do: 'pause', ms: 1 }, press])).toMatchObject({ result: 'failed' })
    expect(sent('screen.input')).toHaveLength(2)
    expect(await run([...START, press, { do: 'expect', message: 'E' }])).toMatchObject({ result: 'done' })
  })

  it('wiederholt eine Buchung mit unbekanntem Ausgang nie', async () => {
    replies['screen.input'] = () => { throw new UiError('errTimeout') }
    expect(await run([...START, press, press])).toMatchObject({ result: 'failed', done: 2, error: { key: 'errTimeout' } })
    expect(sent('screen.input')).toHaveLength(1)
    expect(store().pending).toBe('SAVE')
  })

  it('hält nach dem laufenden Schritt an', async () => {
    const abort = new AbortController()
    replies['screen.input'] = () => { abort.abort(); return { screen: saved, step: 1 } }
    expect(await run([...START, press, press], abort.signal)).toMatchObject({ result: 'stopped', done: 3 })
    expect(sent('screen.input')).toHaveLength(1)
    expect(sent('script.end')).toEqual([{ run_id: 'run-1', result: 'stopped', steps_done: 3 }])
  })

  it('beendet eine Pause sofort', async () => {
    const abort = new AbortController()
    setTimeout(() => abort.abort(), 10)
    expect(await run([{ do: 'pause', ms: 10_000 }], abort.signal)).toMatchObject({ result: 'stopped', done: 0 })
  })

  it.each<[string, () => void, string]>([
    ['Bildschirmsperre', () => localStorage.setItem('talvix-locked', '1'), 'scriptSession'],
    ['Abmeldung', () => useAuthStore.setState({ isAuthenticated: false }), 'scriptSession'],
    ['Schalter aus', () => useOptionsStore.setState({ scripting: false }), 'scriptOff'],
    ['anderer Modus', () => useTransactionStore.setState({ txnId: 'fremd' }), 'scriptInterfered'],
  ])('bricht ab bei: %s', async (_name, disturb, key) => {
    const result = await run([...START, press], undefined, (n) => { if (n === 2) disturb() })
    expect(reason(result.error)).toBe(key)
    expect(sent('screen.input')).toEqual([])
  })

  it('bedient keine offene Benutzerpflege', async () => {
    replies['txn.start'] = () => ({ txn_id: 't1', screen: entry({ screen_id: 'SU01.2' }), step: 0 })
    await store().startTransaction('SU01')
    expect(reason((await run([{ do: 'expect', screen: 'SU01.2' }, press])).error)).toBe('scriptAdmin')
    expect(sent('screen.input')).toEqual([])
  })
})

describe('Aufzeichnung', () => {
  it('hält geänderte Werte, Funktion und Antwort fest, aber keine geheimen Felder', async () => {
    const original = store().sendInput
    const recording = startRecording(() => {}, () => {})
    await store().startTransaction('mm01')
    store().setFieldValue('number', '47')
    store().setFieldValue('number', '4711')
    store().setFieldValue('code_word', 'streng-geheim')
    store().updateTable('items', (rows) => [...rows.map((r) => [r[0], 'M1']), ['', 'M2']])
    await store().sendInput('SAVE')
    store().closeTab('t1')
    const { steps, secrets } = recording.stop()
    expect(steps).toEqual([...START,
      { do: 'set', field: 'number', value: '4711' },
      { do: 'cell', table: 'items', row: 1, column: 'material', value: 'M1' }, { do: 'cell', table: 'items', row: 2, column: 'material', value: 'M2' },
      { do: 'press', code: 'SAVE' }, { do: 'expect', screen: 'MM01.1', message: 'S' }, { do: 'press', code: 'CANCEL' }])
    expect(secrets).toBe(true)
    expect(JSON.stringify(steps)).not.toContain('geheim')
    expect(store().sendInput).toBe(original)
    expect(parseScript(source(steps)).steps).toEqual(steps)
    expect(await run(steps)).toMatchObject({ result: 'done' })
  })

  it.each<[string, string, () => unknown]>([
    ['Benutzerpflege', 'scriptEndAdmin', () => store().startTransaction('SU01')],
    ['Listenzeile', 'scriptEndPick', () => store().sendInput('PICK', { table: 'items', row: 0 })],
    ['gelöschte Zeile', 'scriptEndRows', () => { store().updateTable('items', () => []); return store().sendInput('SAVE') }],
    ['anderer Modus', 'scriptEndTab', () => store().switchTab('t2')],
    ['Fehler', 'scriptEndError', () => { replies['screen.input'] = () => { throw new UiError('errTimeout') }; return store().sendInput('SAVE') }],
  ])('endet mit Hinweis: %s', async (_name, key, act) => {
    await store().startTransaction('MM01')
    useScriptStore.getState().record()
    expect(useScriptStore.getState().phase).toBe('recording')
    await Promise.resolve(act()).catch(() => {})
    const { phase, notice, text } = useScriptStore.getState()
    expect([phase, reason(notice)]).toEqual(['idle', key])
    expect(text).not.toContain('SU01')
  })

  it('Abmelden verwirft Skript und Ergebnis', () => {
    useScriptStore.setState({ text: 'x', open: true, result: { result: 'done', done: 1, values: [{ field: 'a', value: 'b' }] } })
    useAuthStore.setState({ isAuthenticated: false })
    expect(useScriptStore.getState()).toMatchObject({ text: '', open: false, result: null, phase: 'idle' })
  })
})
