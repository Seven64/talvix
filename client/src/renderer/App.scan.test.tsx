// Barcode-Scanner: Was ein gelesener Code in der Maske auslöst, und was ohne Kamera geschieht.
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import App from './App'
import { useAuthStore } from './stores/authStore'
import { useCatalogStore } from './stores/catalogStore'
import { useTransactionStore } from './stores/transactionStore'
import { useUiStore } from './stores/uiStore'

const request = vi.hoisted(() => vi.fn())
const camera = vi.hoisted(() => ({ code: null as string | null }))
vi.mock('@/services/websocket', () => ({
  getWebSocketService: vi.fn(() => ({ request, notify: vi.fn(), onEvent: () => () => {}, onError: () => () => {}, onConnect: () => () => {} })),
}))
vi.mock('./scanner/decode', () => ({ decode: async () => camera.code }))

type Msg = { type: string; text: string; field?: string }
const count = (messages: Msg[] = [], scan = '') => ({
  screen_id: 'COUNT', title: 'Zählen', messages,
  fields: [
    { name: 'scan', label: 'Barcode', type: 'CHAR', value: scan, scan: 'series' },
    { name: 'step', label: 'Menge je Scan', type: 'QUAN', value: '1' },
    { name: 'reference', label: 'Lieferschein', type: 'CHAR', value: '', scan: 'fill' },
    { name: 'note', label: 'Grund', type: 'CHAR', value: '' },
  ],
  table_controls: [{
    name: 'items', fixed_rows: true, rows: [['Schraube', '1', '']],
    columns: [{ field: 'text', header: 'Bezeichnung', type: 'CHAR', width: 260 }, { field: 'quantity', header: 'Gezählt', type: 'QUAN', editable: true }, { field: 'open', header: 'Offen', type: 'QUAN' }],
  }],
  gui_status: { functions: [{ code: 'ENTER', text: 'Zählen', icon: '', enabled: true }, { code: 'SAVE', text: 'Buchen', icon: '', enabled: true }] },
})
const orders = { ...count(), screen_id: 'ORDERS', table_controls: [], fields: [{ name: 'order_number', label: 'Bestellung', type: 'CHAR', value: '', scan: 'enter' }] }

let root: Root
let host: HTMLDivElement
let first: unknown
let answer: () => unknown
let stop: ReturnType<typeof vi.fn>
let getUserMedia: ReturnType<typeof vi.fn>
const $ = (sel: string) => document.querySelector<HTMLElement>(sel)
const button = (text: string) => [...document.querySelectorAll('button')].find((b) => b.textContent === text)!
const click = (el: Element) => act(async () => { (el as HTMLElement).click() })
const wait = (ms: number) => act(async () => { await new Promise((r) => setTimeout(r, ms)) })
const until = (check: () => unknown) => vi.waitFor(async () => { await wait(20); if (!check()) throw new Error('noch nicht') }, { timeout: 3000 })
const inputs = () => request.mock.calls.filter(([op]) => op === 'screen.input').map(([, p]) => [p.ok_code, p.field_values.scan ?? p.field_values.order_number])
const result = () => $('.sap-scanner-result')?.textContent
const start = async (screen: unknown) => {
  first = screen
  await act(async () => { await useTransactionStore.getState().startTransaction('ZSCAN') })
}

beforeEach(async () => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
  vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new Error('offline')))
  vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener: () => {}, removeEventListener: () => {} }))
  vi.spyOn(HTMLMediaElement.prototype, 'play').mockResolvedValue()
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({ drawImage: () => {}, getImageData: () => ({}) } as never)
  for (const [name, value] of [['videoWidth', 1280], ['videoHeight', 720], ['clientWidth', 300], ['clientHeight', 200]] as const) {
    Object.defineProperty(HTMLVideoElement.prototype, name, { configurable: true, get: () => value })
  }
  stop = vi.fn()
  const track = { stop, addEventListener: () => {} }
  getUserMedia = vi.fn(async () => ({ getTracks: () => [track], getVideoTracks: () => [track] }))
  Object.defineProperty(navigator, 'mediaDevices', { configurable: true, value: { getUserMedia } })
  camera.code = null
  answer = () => count([{ type: 'S', text: 'Schraube: 1 von 5 gezählt' }])
  localStorage.clear()
  request.mockReset()
  request.mockImplementation(async (op: string) => (op === 'txn.catalog' ? { familiar: true, items: [] }
    : op === 'screen.input' ? { screen: answer() } : { txn_id: 'txn-1', screen: first }))
  useTransactionStore.getState().clearTransaction()
  useCatalogStore.getState().clear()
  useUiStore.setState({ toasts: [], log: [], language: 'de' })
  useAuthStore.setState({ isAuthenticated: true, demoMode: false, token: null, restoreSession: vi.fn() } as never)
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  await act(async () => root.render(<App />))
})
afterEach(async () => {
  await act(async () => root.unmount())
  host.remove()
  delete (window as { electronAPI?: unknown }).electronAPI
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

it('zählt einen gehaltenen Code einmal und lässt die Kamera an', async () => {
  await start(count())
  await click(button('Scannen'))
  camera.code = '4006381333931'
  await until(() => result() === 'Schraube: 1 von 5 gezählt')
  await wait(500)
  expect(inputs()).toEqual([['ENTER', '4006381333931']])
  expect($('.sap-scanner-result')!.dataset.result).toBe('ok')
  expect($('.sap-scanner')).not.toBeNull()
  await click(button('Schließen'))
  expect($('.sap-scanner')).toBeNull()
  expect(stop).toHaveBeenCalled()
})

it('ein abgelehnter Code bleibt nicht im Feld stehen', async () => {
  answer = () => count([{ type: 'E', text: 'Kein Material', field: 'scan' }], '999')
  await start(count())
  await click(button('Scannen'))
  camera.code = '999'
  await until(() => result() === 'Kein Material')
  expect($('.sap-scanner-result')!.dataset.result).toBe('error')
  expect(($('#fld-scan') as HTMLInputElement).value).toBe('')
})

it('ohne Kamera wird ein abgelehnter Code markiert, damit der nächste ihn ersetzt', async () => {
  answer = () => count([{ type: 'E', text: 'Kein Material', field: 'scan' }], '999')
  await start(count())
  await act(async () => { useTransactionStore.getState().setFieldValue('scan', '999') })
  await click($('[data-code="ENTER"]')!)
  const input = $('#fld-scan') as HTMLInputElement
  expect(document.activeElement).toBe(input)
  expect([input.selectionStart, input.selectionEnd]).toEqual([0, 3])
})

it('Buchen schließt die Kamera und zeigt das bemängelte Feld', async () => {
  answer = () => count([{ type: 'E', text: 'Grund ist Pflicht', field: 'note' }])
  await start(count())
  await click(button('Scannen'))
  await click($('[data-code="SAVE"]')!)
  expect($('.sap-scanner')).toBeNull()
  expect(document.activeElement?.id).toBe('fld-note')
})

it('füllt ein einfaches Feld, ohne etwas zu senden', async () => {
  await start(count())
  await click($('[aria-label="Barcode für Lieferschein scannen"]')!)
  camera.code = 'LS-7'
  await until(() => !$('.sap-scanner'))
  expect(($('#fld-reference') as HTMLInputElement).value).toBe('LS-7')
  expect(inputs()).toEqual([])
})

it('ein Bestellcode öffnet die Bestellung und schließt die Kamera', async () => {
  answer = () => count()
  await start(orders)
  await click($('[aria-label="Barcode für Bestellung scannen"]')!)
  camera.code = '4500000001'
  await until(() => $('#fld-step'))
  expect(inputs()).toEqual([['ENTER', '4500000001']])
  expect($('.sap-scanner')).toBeNull()
})

it('ohne HTTPS hilft ein Foto des Codes', async () => {
  Object.defineProperty(navigator, 'mediaDevices', { configurable: true, value: undefined })
  await start(count())
  await click(button('Scannen'))
  expect($('.sap-scanner [role="alert"]')!.textContent).toContain('HTTPS')
  const choose = async () => {
    const input = $('.sap-scanner input[type="file"]')!
    Object.defineProperty(input, 'files', { configurable: true, value: [new File(['x'], 'code.jpg', { type: 'image/jpeg' })] })
    await act(async () => { input.dispatchEvent(new Event('change', { bubbles: true })) })
  }
  await choose()
  await until(() => result()?.includes('kein Barcode'))
  camera.code = '4006381333931'
  await choose()
  await until(() => result() === 'Schraube: 1 von 5 gezählt')
})

it.each([['NotAllowedError', 'keinen Zugriff'], ['NotFoundError', 'keine Kamera'], ['NotReadableError', 'andere App']])('erklärt %s', async (name, text) => {
  getUserMedia.mockRejectedValue(new DOMException('', name))
  await start(count())
  await click(button('Scannen'))
  await until(() => $('.sap-scanner [role="alert"]')?.textContent?.includes(text))
})

it('die Windows-App bietet keine Kamera an, das Feld bleibt für Hand-Scanner', async () => {
  (window as { electronAPI?: unknown }).electronAPI = { setLanguage: vi.fn(), confirmsUnload: true }
  await start(count())
  await act(async () => root.render(<App key="neu" />))
  expect(button('Scannen')).toBeUndefined()
  expect($('#fld-scan')).not.toBeNull()
})

it('zeigt feste Zeilen auf dem Smartphone als Karten mit Beschriftung', async () => {
  await start(count())
  const cells = [...document.querySelectorAll<HTMLElement>('.sap-grid-cards tbody td')]
  expect(cells.map((c) => c.dataset.label)).toEqual(['Bezeichnung', 'Gezählt', 'Offen'])
  expect(cells[0].dataset.title).toBe('true')
  expect(cells[2].dataset.empty).toBe('true')
  expect(cells[1].querySelector('input')).not.toBeNull()
})

/* ----- Hand-Scanner: tippt wie eine Tastatur, nur schneller ----- */
// Feste Zeitstempel: Das Ergebnis darf nicht davon abhängen, wie schnell der Testrechner ist.
let clock = 10_000
const type = async (code: string, gap = 5, pause?: { after: number; ms: number }) => {
  let enter = false
  const seen = (e: KeyboardEvent) => { if (e.key === 'Enter') enter = true }
  document.addEventListener('keydown', seen, true)
  for (const [i, key] of [...code, 'Enter'].entries()) {
    clock += pause?.after === i ? pause.ms : gap
    const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true })
    Object.defineProperty(event, 'timeStamp', { value: clock })
    await act(async () => {
      const el = document.activeElement
      const go = (el ?? document.body).dispatchEvent(event)
      if (key !== 'Enter' && go && el instanceof HTMLInputElement) {
        Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(el, el.value + key)
        el.dispatchEvent(new Event('input', { bubbles: true }))
      }
    })
  }
  document.removeEventListener('keydown', seen, true)
  return enter // false: Der Code wurde übernommen
}
const sentNote = () => request.mock.calls.find(([op]) => op === 'screen.input')![1].field_values.note
const focus = (sel: string) => act(async () => { $(sel)!.focus() })
const value = (sel: string) => ($(sel) as HTMLInputElement).value
const lookup = { ...count(), screen_id: 'MENU', table_controls: [], fields: [{ name: 'scan', label: 'Barcode', type: 'CHAR', value: '', scan: 'series' }] }
const catalog = (...codes: string[]) => act(async () => {
  useCatalogStore.setState({ items: codes.map((code) => ({ code: `X.${code}`, alias: code, title: code, group: 'G' })) as never })
})

it('Hand-Scanner: der Code landet im Scan-Feld, egal wo der Fokus steht', async () => {
  await start(count())
  await act(async () => { useTransactionStore.getState().setFieldValue('note', 'Messe') })
  await focus('#fld-note')
  expect(await type('4006381333931')).toBe(false)
  await until(() => inputs().length === 1)
  expect(inputs()).toEqual([['ENTER', '4006381333931']])
  expect(sentNote()).toBe('Messe')
  await act(async () => { (document.activeElement as HTMLElement).blur() })
  await type('M-1234')
  await until(() => inputs().length === 2)
})

it.each([1, 6, 12])('Hand-Scanner: stockt er nach %i Zeichen, wird kein halber Code übernommen', async (after) => {
  await start(count())
  await focus('#fld-note')
  expect(await type('4006381333931', 5, { after, ms: 120 })).toBe(true)
  await focus('#fld-scan')
  expect(await type('4006381333931', 5, { after, ms: 120 })).toBe(true)
  await wait(50)
  for (const [, code] of inputs()) expect(['', '4006381333931']).toContain(code ?? '')
})

it('Hand-Scanner: nach einer Eingabe von Hand beginnt der Code neu', async () => {
  await start(count())
  await focus('#fld-note')
  expect(await type('74006381333931', 5, { after: 1, ms: 400 })).toBe(false)
  await until(() => inputs().length === 1)
  expect(inputs()).toEqual([['ENTER', '4006381333931']])
  expect(sentNote()).toBe('7')
})

it('Hand-Scanner: schnelle Codes werden nacheinander gezählt, keiner geht verloren', async () => {
  await start(count())
  await focus('#fld-scan')
  for (const code of ['1111', '2222', '3333']) await type(code)
  await until(() => inputs().length === 3)
  expect(inputs().map(([, code]) => code)).toEqual(['1111', '2222', '3333'])
})

it('Hand-Scanner: gewähltes Feld „Lieferschein“, Getipptes, Sätze und Dialoge bleiben, wie sie sind', async () => {
  await start(count())
  await focus('#fld-reference')
  expect(await type('LS-4711')).toBe(true)
  await until(() => inputs().length === 1)
  expect(request.mock.calls.find(([op]) => op === 'screen.input')![1].field_values).toMatchObject({ reference: 'LS-4711', scan: '' })
  await focus('#fld-note')
  expect(await type('Bruch', 70)).toBe(true)
  expect(await type('ab')).toBe(true)
  expect(await type('zwei Worte')).toBe(true)
  const dialog = document.createElement('div')
  dialog.setAttribute('aria-modal', 'true')
  document.body.append(dialog)
  expect(await type('4006381333931')).toBe(true)
  dialog.remove()
})

it('Hand-Scanner: ohne offene Transaktion zeigt der Code sein Produkt', async () => {
  await catalog('ZSCAN', 'MM01')
  first = lookup
  await focus('#command-field')
  expect(await type('MM01')).toBe(true)
  request.mockClear()
  await act(async () => { useTransactionStore.getState().clearTransaction() })
  await focus('#command-field')
  await type('4006381333931')
  await until(() => inputs().length === 1)
  expect(request.mock.calls.find(([op]) => op === 'txn.start')![1].action_code).toBe('ZSCAN')
  expect(inputs()).toEqual([['ENTER', '4006381333931']])
  expect(value('#command-field')).not.toContain('4006381333931')
})

it('Hand-Scanner: ohne Scan-Feld oder ohne Recht auf ZSCAN geschieht nichts Eigenes', async () => {
  await focus('#command-field')
  expect(await type('4006381333931')).toBe(true)
  await start({ ...lookup, fields: [{ name: 'note', label: 'Notiz', type: 'CHAR', value: '' }] })
  await focus('#fld-note')
  expect(await type('4006381333931')).toBe(true)
})
