// Maskenbedienung in der Shell: Tastatur, Tabellen, Wertehilfe, Rückfragen, Befehlsfeld.
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import type { ScreenModel } from '@shared/types'
import App from './App'
import { useAuthStore } from './stores/authStore'
import { useTransactionStore } from './stores/transactionStore'

const request = vi.hoisted(() => vi.fn())
const notify = vi.hoisted(() => vi.fn())
vi.mock('@/services/websocket', () => ({
  getWebSocketService: vi.fn(() => ({ request, notify, onEvent: () => () => {}, onError: () => () => {} })),
}))

let root: Root
let host: HTMLDivElement
let replies: Record<string, (payload: never) => unknown>
let started: number

const fn = (code: string) => ({ code, text: code, icon: '', enabled: true })
const makeScreen = (over: Partial<ScreenModel> = {}): ScreenModel => ({
  screen_id: 'DOC',
  title: 'Beleg',
  fields: [
    { name: 'partner', label: 'Lieferant', type: 'CHAR', value: '', length: 20, value_help: 'vendor' },
    { name: 'note', label: 'Notiz', type: 'LCHR', value: '' },
  ],
  table_controls: [],
  gui_status: { functions: [fn('BACK'), fn('CANCEL'), fn('SAVE')] },
  messages: [],
  ...over,
})
const items = {
  name: 'items', title: 'Positionen', editable: true,
  columns: [
    { field: 'pos', header: 'Pos', type: 'NUMC' },
    { field: 'material', header: 'Material', type: 'CHAR', editable: true, sortable: true, value_help: 'material' },
    { field: 'unit', header: 'Einheit', type: 'SELECT', editable: true, options: [{ value: 'ST', text: 'Stück' }] },
    { field: 'date', header: 'Datum', type: 'DATS', editable: true },
  ],
  rows: [['10', 'M1', 'ST', '20260131'], ['', '', '', '']],
}
const hits = {
  name: 'hits', title: 'Treffer', pickable: true,
  columns: [
    { field: 'number', header: 'Nummer', type: 'CHAR', sortable: true },
    { field: 'total', header: 'Wert', type: 'DEC', sortable: true },
  ],
  rows: [['A', '1000,50'], ['B', '9,00'], ['C', '20,00']],
}

const $ = <T extends HTMLElement = HTMLInputElement>(sel: string) => document.querySelector<T>(sel)
const byLabel = <T extends HTMLElement = HTMLInputElement>(label: string) => $<T>(`[aria-label="${label}"]`)!
const store = () => useTransactionStore.getState()
const inputs = () => request.mock.calls.filter(([op]) => op === 'screen.input').map(([, payload]) => payload)
const starts = () => request.mock.calls.filter(([op]) => op === 'txn.start').map(([, payload]) => payload.action_code)
const settle = (ms = 0) => act(async () => { await new Promise((r) => setTimeout(r, ms)) })

async function press(target: EventTarget, key: string, init: KeyboardEventInit = {}) {
  await act(async () => { target.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init })) })
}
async function type(el: HTMLElement, text: string) {
  const proto = Object.getPrototypeOf(el)
  await act(async () => {
    Object.getOwnPropertyDescriptor(proto, 'value')!.set!.call(el, text)
    el.dispatchEvent(new Event(el.tagName === 'SELECT' ? 'change' : 'input', { bubbles: true }))
  })
}
const click = (el: Element) => act(async () => { (el as HTMLElement).click() })
const button = (text: string) => [...document.querySelectorAll('button')].find((b) => b.textContent?.trim() === text)!
async function command(text: string) {
  await type($('#command-field')!, text)
  await press($('#command-field')!, 'Enter')
  await settle()
}
async function openScreen(screen: ScreenModel, code = 'ME21N') {
  replies['txn.start'] = () => ({ txn_id: `txn-${++started}`, screen })
  await act(async () => { await store().startTransaction(code) })
  request.mockClear()
}

describe('App: Masken bedienen', () => {
  beforeEach(async () => {
    vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new Error('offline')))
    localStorage.clear()
    request.mockReset()
    notify.mockReset()
    started = 0
    replies = { 'screen.input': () => ({ screen: store().screen }) }
    request.mockImplementation(async (op: string, payload: never) => replies[op](payload))
    store().clearTransaction()
    useAuthStore.setState({ isAuthenticated: true, demoMode: false, token: null, restoreSession: vi.fn() } as never)
    host = document.createElement('div')
    document.body.append(host)
    root = createRoot(host)
    await act(async () => root.render(<App />))
  })
  afterEach(async () => {
    await act(async () => root.unmount())
    host.remove()
    vi.unstubAllGlobals()
  })

  describe('Felder', () => {
    it('Enter sendet ENTER mit den Eingaben, im mehrzeiligen Feld nicht', async () => {
      await openScreen(makeScreen())
      await type($('#fld-partner')!, '4711')
      await press($('#fld-note')!, 'Enter')
      expect(inputs()).toHaveLength(0)
      await press($('#fld-partner')!, 'Enter')
      expect(inputs()).toEqual([expect.objectContaining({ ok_code: 'ENTER', field_values: { partner: '4711', note: '' } })])
    })

    it('Meldung mit field steht am Feld, das den Fokus erhält', async () => {
      await openScreen(makeScreen())
      replies['screen.input'] = () => ({ screen: makeScreen({ messages: [{ type: 'E', text: 'Lieferant fehlt', field: 'partner' }] }) })
      await press($('#fld-partner')!, 'Enter')
      const field = $('#fld-partner')!
      expect(field.getAttribute('aria-invalid')).toBe('true')
      expect(document.getElementById(field.getAttribute('aria-describedby')!)?.textContent).toBe('Lieferant fehlt')
      expect(document.activeElement).toBe(field)
    })

    it('unvollständiges Datum wird nicht als leer gesendet', async () => {
      await openScreen(makeScreen({ fields: [{ name: 'd', label: 'Datum', type: 'DATS', value: '20260131' }] }))
      await type($('#fld-d') as HTMLInputElement, '31.0')
      await press($('#fld-d')!, 'Enter')
      expect(inputs()).toHaveLength(0)
    })
  })

  describe('Tabellen', () => {
    it('sendet alle Zeilen in Spaltenreihenfolge, auch leere', async () => {
      await openScreen(makeScreen({ table_controls: [items] }))
      expect(byLabel('Datum, Zeile 1').value).toBe('31.01.2026')
      await type(byLabel('Material, Zeile 1'), 'M9')
      await click(button('＋ Zeile hinzufügen'))
      expect(document.activeElement).toBe(byLabel('Material, Zeile 3'))
      await type(byLabel('Datum, Zeile 3'), '2026-02-01')
      await press(byLabel('Material, Zeile 3'), 'Enter')
      expect(inputs()[0]).toMatchObject({
        ok_code: 'ENTER',
        table_control_data: { items: [['10', 'M9', 'ST', '20260131'], ['', '', '', ''], ['', '', '', '20260201']] },
      })
    })

    it('Auswahlspalten haben eine leere Option, leere Zeilen bleiben leer', async () => {
      await openScreen(makeScreen({ table_controls: [items] }))
      const select = byLabel<HTMLSelectElement>('Einheit, Zeile 2')
      expect(select.value).toBe('')
      expect([...byLabel<HTMLSelectElement>('Einheit, Zeile 1').options].map((o) => o.value)).toEqual(['', 'ST'])
    })

    it('feste Zeilen: Zellen änderbar, aber kein Hinzufügen oder Entfernen', async () => {
      await openScreen(makeScreen({ table_controls: [{ ...items, fixed_rows: true }] }))
      expect(button('＋ Zeile hinzufügen')).toBeUndefined()
      expect($('[aria-label="Zeile 1 entfernen"]')).toBeNull()
      expect(byLabel('Material, Zeile 1').readOnly).toBe(false)
    })

    it('entfernt Zeilen; danach gelten die Zeilen des Servers', async () => {
      await openScreen(makeScreen({ table_controls: [items] }))
      await click(byLabel('Zeile 1 entfernen'))
      expect(store().tableControlData.items).toEqual([['', '', '', '']])
      replies['screen.input'] = () => ({ screen: makeScreen({ table_controls: [{ ...items, rows: [['10', 'SERVER', '', '']] }] }) })
      await press(byLabel('Material, Zeile 1'), 'Enter')
      expect(byLabel('Material, Zeile 1').value).toBe('SERVER')
      expect(byLabel('Material, Zeile 2')).toBeNull()
    })

    it('editierbare Tabellen lassen sich nicht sortieren oder filtern', async () => {
      await openScreen(makeScreen({ table_controls: [items] }))
      expect($('.sap-table-sort')).toBeNull()
      expect($('.sap-table-filter')).toBeNull()
    })

    it('PICK meint nach Sortieren und Filtern den Index des Servers', async () => {
      await openScreen(makeScreen({ table_controls: [hits] }))
      const cells = () => [...document.querySelectorAll('.sap-table tbody tr')].map((r) => r.firstElementChild!.textContent)
      await click([...document.querySelectorAll('.sap-table-sort')][1])
      expect(cells()).toEqual(['B', 'C', 'A']) // 9,00 < 20,00 < 1000,50
      await act(async () => {
        $('.sap-table tbody tr td')!.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }))
      })
      await type(byLabel('Filter Nummer'), 'c')
      expect(cells()).toEqual(['C'])
      await press($('.sap-table tbody tr')!, 'Enter')
      expect(inputs().map((i) => [i.ok_code, i.pick])).toEqual([['PICK', { table: 'hits', row: 1 }], ['PICK', { table: 'hits', row: 2 }]])
      expect(request.mock.calls.some(([op]) => op === 'list.action')).toBe(false)
    })

    it('Pfeiltasten wandern durch die Zeilen; leere Liste zeigt „Keine Daten"', async () => {
      await openScreen(makeScreen({ table_controls: [hits, { ...hits, name: 'leer', rows: [] }] }))
      const first = $<HTMLTableRowElement>('.sap-table tbody tr')!
      first.focus()
      await press(first, 'ArrowDown')
      expect(document.activeElement?.firstElementChild?.textContent).toBe('B')
      expect($('.sap-table-empty')?.textContent).toBe('Keine Daten')
    })
  })

  describe('Wertehilfe', () => {
    const values = [{ value: '100', text: 'Alpha' }, { value: '200', text: 'Beta' }]

    it('F4 fragt den Server, Pfeil und Enter übernehmen, der Fokus kehrt zurück', async () => {
      await openScreen(makeScreen())
      replies['valuehelp.query'] = () => ({ values })
      $('#fld-partner')!.focus()
      await press($('#fld-partner')!, 'F4')
      await settle(10)
      expect(request).toHaveBeenCalledWith('valuehelp.query', { txn_id: 'txn-1', name: 'vendor', query: '' })
      const search = $('[role="combobox"]')!
      expect(document.activeElement).toBe(search)
      await press(search, 'ArrowDown')
      await press(search, 'Enter')
      expect($('[role="dialog"]')).toBeNull()
      expect($('#fld-partner')!.value).toBe('200')
      expect(document.activeElement).toBe($('#fld-partner'))
      expect(inputs()).toHaveLength(0)
    })

    it('▾ in einer Zelle schreibt in genau diese Zelle; Escape ändert nichts', async () => {
      await openScreen(makeScreen({ table_controls: [items] }))
      replies['valuehelp.query'] = () => ({ values })
      await click(byLabel('Wertehilfe für Material, Zeile 2 (F4)'))
      await settle(10)
      await press($('[role="combobox"]')!, 'Escape')
      expect($('[role="dialog"]')).toBeNull()
      expect(document.activeElement).toBe(byLabel('Material, Zeile 2'))
      await click(byLabel('Wertehilfe für Material, Zeile 2 (F4)'))
      await settle(10)
      await click($('[role="option"]')!)
      expect(store().tableControlData.items).toEqual([['10', 'M1', 'ST', '20260131'], ['', '100', '', '']])
    })

    it('verwirft veraltete Antworten und zeigt Fehler', async () => {
      await openScreen(makeScreen())
      const pending: Record<string, (v: unknown) => void> = {}
      replies['valuehelp.query'] = ({ query }: { query: string }) => new Promise((r) => { pending[query] = r })
      await press($('#fld-partner')!, 'F4')
      await settle(10)
      await type($('[role="combobox"]')!, 'be')
      await settle(300)
      await act(async () => { pending.be({ values: [values[1]] }) })
      await act(async () => { pending['']({ values }) })
      expect([...document.querySelectorAll('[role="option"]')].map((o) => o.textContent)).toEqual(['200Beta'])
      replies['valuehelp.query'] = () => { throw new Error('Wertehilfe nicht verfügbar') }
      await type($('[role="combobox"]')!, 'x')
      await settle(300)
      expect($('[role="alert"]')?.textContent).toBe('Wertehilfe nicht verfügbar')
    })
  })

  describe('Zurück und Verlassen', () => {
    it('F3 sendet BACK, der Server entscheidet über die nächste Maske', async () => {
      await openScreen(makeScreen())
      replies['screen.input'] = () => ({ screen: makeScreen({ screen_id: 'ENTRY', title: 'Einstieg', fields: [{ name: 'partner', label: 'L', type: 'CHAR', value: 'neu' }] }) })
      await type($('#fld-partner')!, 'alt')
      await press(window, 'F3')
      expect(inputs()).toHaveLength(0) // ungesicherte Eingaben: erst nachfragen
      await click(button('Verwerfen'))
      await settle()
      expect(inputs()[0].ok_code).toBe('BACK')
      expect(notify).not.toHaveBeenCalled()
      expect(store().fieldValues).toEqual({ partner: 'neu' })
    })

    it('F12 beendet eine frische Maske ohne Rückfrage', async () => {
      await openScreen(makeScreen())
      await press(window, 'F12')
      expect(notify).toHaveBeenCalledWith('txn.end', { txn_id: 'txn-1' })
      expect($('.sap-tab')).toBeNull()
    })

    it.each([
      ['F12', () => press(window, 'F12')],
      ['Abbrechen', () => click(byLabel('CANCEL (CANCEL)'))],
      ['Tab schließen', () => click(byLabel('Tab ME21N schließen'))],
      ['/N', () => command('/N')],
      ['/NMM01', () => command('/NMM01')],
    ])('%s fragt bei ungesicherten Eingaben nach', async (_name, leave) => {
      await openScreen(makeScreen())
      await type($('#fld-partner')!, '1')
      await leave()
      expect($('[role="alertdialog"]')).not.toBeNull()
      await press(window, 'F12') // darf hinter dem Dialog nichts auslösen
      await click(button('Weiter bearbeiten'))
      expect(notify).not.toHaveBeenCalled()
      expect($('#fld-partner')!.value).toBe('1')
      await leave()
      await click(button('Verwerfen'))
      await settle()
      expect(notify).toHaveBeenCalledWith('txn.end', { txn_id: 'txn-1' })
      expect($('[role="alertdialog"]')).toBeNull()
    })

    it('fragt auch beim Schließen eines Tabs im Hintergrund', async () => {
      await openScreen(makeScreen())
      await type($('#fld-partner')!, '1')
      await openScreen(makeScreen(), 'VA01')
      await click(byLabel('Tab ME21N schließen'))
      expect(notify).not.toHaveBeenCalled()
      await click(button('Verwerfen'))
      expect(notify).toHaveBeenCalledWith('txn.end', { txn_id: 'txn-1' })
      expect(store()).toMatchObject({ txnId: 'txn-2', actionCode: 'VA01' })
    })
  })

  describe('Befehlsfeld und Sichern', () => {
    it('unterscheidet Funktionscode der Maske und neue Transaktion', async () => {
      await openScreen(makeScreen())
      await command('save')
      expect(inputs().map((i) => i.ok_code)).toEqual(['SAVE'])
      await command('mm01')
      expect(starts()).toEqual(['MM01'])
      expect(store().tabs.map((tab) => tab.code)).toEqual(['ME21N', 'MM01'])
      expect(notify).not.toHaveBeenCalled()
    })

    it('/N<Code> beendet die aktuelle Transaktion und startet neu', async () => {
      await openScreen(makeScreen())
      await command('/nva01')
      expect(notify).toHaveBeenCalledWith('txn.end', { txn_id: 'txn-1' })
      expect(starts()).toEqual(['VA01'])
      expect(store().tabs.map((tab) => tab.code)).toEqual(['VA01'])
    })

    it('Strg+S und Sichern wirken nur, wenn die Maske SAVE anbietet', async () => {
      const save = () => $<HTMLButtonElement>('[title="Sichern (Strg+S)"]')!
      await openScreen(makeScreen({ gui_status: { functions: [fn('BACK')] } }))
      await press(window, 's', { ctrlKey: true })
      expect(save().disabled).toBe(true)
      expect(inputs()).toHaveLength(0)
      await openScreen(makeScreen())
      expect(save().disabled).toBe(false)
      await press(window, 's', { ctrlKey: true })
      expect(inputs()).toHaveLength(1)
    })

    it('Drucken öffnet den Druckdialog', async () => {
      const print = vi.fn()
      vi.stubGlobal('print', print)
      await openScreen(makeScreen())
      await click($('[title="Drucken"]')!)
      expect(print).toHaveBeenCalledOnce()
    })
  })
})
