// Maskenbedienung in der Shell: Tastatur, Tabellen, Wertehilfe, Rückfragen, Befehlsfeld.
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import type { ScreenModel } from '@shared/types'
import App from './App'
import { useAuthStore } from './stores/authStore'
import { ServerError } from './services/http'
import { useTransactionStore } from './stores/transactionStore'
import { useUiStore } from './stores/uiStore'
import { useCatalogStore } from './stores/catalogStore'
import { useSystemsStore } from './stores/systemsStore'

const request = vi.hoisted(() => vi.fn())
const notify = vi.hoisted(() => vi.fn())
vi.mock('@/services/websocket', () => ({
  getWebSocketService: vi.fn(() => ({ request, notify, onEvent: () => () => {}, onError: () => () => {}, onConnect: () => () => {} })),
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
    window.dispatchEvent(new StorageEvent('storage', { key: null })) // Speicher neu einlesen
    request.mockReset()
    notify.mockReset()
    started = 0
    replies = {
      'screen.input': () => ({ screen: store().screen }),
      'txn.catalog': () => ({ familiar: true, items: [
        { code: 'ME21N', alias: 'MM.PUR.010', title: 'Bestellung anlegen', group: 'Einkauf' },
        { code: 'MIGO', alias: 'MM.BEW.010', title: 'Wareneingang', group: 'Bestand' },
      ] }),
    }
    request.mockImplementation(async (op: string, payload: never) => replies[op](payload))
    store().clearTransaction()
    useCatalogStore.getState().clear()
    useUiStore.setState({ toasts: [], log: [], fieldHistory: true })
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
      const search = $('[role="dialog"] [role="combobox"]')!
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
      await press($('[role="dialog"] [role="combobox"]')!, 'Escape')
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
      await type($('[role="dialog"] [role="combobox"]')!, 'be')
      await settle(300)
      await act(async () => { pending.be({ values: [values[1]] }) })
      await act(async () => { pending['']({ values }) })
      expect([...document.querySelectorAll('[role="option"]')].map((o) => o.textContent)).toEqual(['200Beta'])
      replies['valuehelp.query'] = () => { throw new Error('Wertehilfe nicht verfügbar') }
      await type($('[role="dialog"] [role="combobox"]')!, 'x')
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

  describe('Tasten hinter Dialog und Verwaltung', () => {
    const toolbar = (text: string) => [...document.querySelectorAll<HTMLButtonElement>('.sap-toolbar button')].find((b) => b.textContent === text)!

    it('Verbindungen: F12 wirkt nicht dahinter, der Fokus bleibt im Dialog, Escape schließt', async () => {
      await openScreen(makeScreen())
      await click(button('Springen'))
      await click(button('Verbindungen'))
      const dialog = $<HTMLElement>('[role="dialog"]')!
      expect(dialog.getAttribute('aria-modal')).toBe('true')
      expect(dialog.contains(document.activeElement)).toBe(true)
      await press(window, 'F12')
      await press(window, 'F3')
      expect(store().txnId).toBe('txn-1')
      expect(inputs()).toHaveLength(0)
      const items = [...dialog.querySelectorAll<HTMLElement>('input:not([hidden]), select, button:not(:disabled)')]
      items.at(-1)!.focus()
      await press(items.at(-1)!, 'Tab')
      expect(document.activeElement).toBe(items[0])
      await press(items[0], 'Tab', { shiftKey: true })
      expect(document.activeElement).toBe(items.at(-1))
      items.at(-1)!.blur() // z. B. nach einem Klick auf Text
      await press(document.body, 'Tab')
      expect(document.activeElement).toBe(items[0])
      items[0].blur()
      await press(document.body, 'Escape')
      expect($('[role="dialog"]')).toBeNull()
    })

    it.each([['F3', {}], ['F3', { shiftKey: true }], ['F12', {}]])('%s %o schließt die Verwaltung und lässt die Transaktion stehen', async (key, init) => {
      await openScreen(makeScreen())
      await click(toolbar('Verwaltung'))
      expect($('.sap-admin')).not.toBeNull()
      await press(window, 's', { ctrlKey: true })
      await press(window, key, init)
      expect($('.sap-admin')).toBeNull()
      expect(store().txnId).toBe('txn-1')
      expect(inputs()).toHaveLength(0)
      expect(notify).not.toHaveBeenCalled()
    })

    it('Befehlsfeld löst in der Verwaltung keine Funktion der verdeckten Maske aus', async () => {
      await openScreen(makeScreen())
      await click(toolbar('Verwaltung'))
      await command('/n')
      expect($('.sap-admin')).toBeNull()
      expect(notify).not.toHaveBeenCalled()
      await click(toolbar('Verwaltung'))
      await command('save')
      expect(inputs()).toHaveLength(0)
    })

    it('Shift+F3 verlässt die Transaktion wie der Knopf Beenden', async () => {
      for (const leave of [() => press(window, 'F3', { shiftKey: true }), () => click($('[title="Beenden (Shift+F3)"]')!)]) {
        await openScreen(makeScreen())
        const id = store().txnId
        await leave()
        expect(notify).toHaveBeenLastCalledWith('txn.end', { txn_id: id })
        expect(store().txnId).toBeNull()
      }
      expect(inputs()).toHaveLength(0)
    })
  })

  it('eine neue Meldung löst die Fehlermeldung eines unbekannten Codes ab', async () => {
    await openScreen(makeScreen())
    replies['txn.start'] = () => { throw new Error('unbekannter Aktionscode') }
    await command('xyz')
    await command('/q')
    expect($('.sap-statusbar, [role=status]')!.textContent).toContain('Diesen Befehl gibt es nicht')
    expect(host.textContent).not.toContain('unbekannter Aktionscode')
  })

  it('Fehler eines unbekannten Codes verschwindet mit der nächsten erfolgreichen Aktion', async () => {
    await openScreen(makeScreen())
    replies['txn.start'] = () => { throw new Error('unbekannter Aktionscode') }
    await command('xyz')
    expect(host.textContent).toContain('unbekannter Aktionscode')
    await press($('#fld-partner')!, 'Enter')
    expect(host.textContent).not.toContain('unbekannter Aktionscode')
    await command('xyz')
    await openScreen(makeScreen(), 'MM01')
    await act(async () => store().switchTab('txn-1'))
    expect(host.textContent).not.toContain('unbekannter Aktionscode')
  })

  it('verlorene Transaktion: Eingaben bleiben sichtbar und lassen sich neu öffnen', async () => {
    await openScreen(makeScreen())
    await type($('#fld-partner')!, '4711')
    replies['txn.resume'] = () => ({ txns: [], missing: ['txn-1'] })
    await act(async () => { await store().resumeTransactions() })
    expect($('#fld-partner')!.value).toBe('4711')
    expect($('[role="alert"]')?.textContent).toContain('nicht gesichert')
    replies['txn.start'] = () => ({ txn_id: 'neu', screen: makeScreen(), step: 0 })
    await click(button('Mit Eingaben neu öffnen'))
    await settle()
    expect(store()).toMatchObject({ txnId: 'neu', lost: false, dirtyScreens: ['DOC'] })
    expect($('#fld-partner')!.value).toBe('4711')
    expect(store().tabs.map((tab) => tab.id)).toEqual(['neu'])
    expect(inputs()).toHaveLength(0)
  })

  describe('Modi', () => {
    it('höchstens sechs; der siebte wird mit Meldung abgelehnt', async () => {
      for (let i = 0; i < 6; i++) await openScreen(makeScreen())
      await command('mm01')
      expect(starts()).toEqual([])
      expect(store().tabs).toHaveLength(6)
      expect($('.sap-status-msg')?.textContent).toContain('schon 6 Modi offen')
    })

    it('Alt+Ziffer und Strg+Tab wechseln, nicht gesicherte Eingaben sind am Tab sichtbar', async () => {
      await openScreen(makeScreen())
      await type($('#fld-partner')!, '1')
      await openScreen(makeScreen(), 'VA01')
      const marks = () => [...document.querySelectorAll('.sap-tab')].map((tab) => !!tab.querySelector('.sap-tab-unsaved'))
      expect(marks()).toEqual([true, false])
      await press(window, '1', { altKey: true, code: 'Digit1' })
      expect(store().txnId).toBe('txn-1')
      expect($('#fld-partner')!.value).toBe('1')
      await press(window, 'Tab', { ctrlKey: true })
      expect(store().txnId).toBe('txn-2')
      await press(window, 'Tab', { ctrlKey: true, shiftKey: true })
      expect(store().txnId).toBe('txn-1')
      expect(marks()).toEqual([true, false])
    })

    it('Neu laden fragt nur bei nicht gesicherten Eingaben nach', async () => {
      const leave = () => { const e = new Event('beforeunload', { cancelable: true }); window.dispatchEvent(e); return e.defaultPrevented }
      await openScreen(makeScreen())
      expect(leave()).toBe(false)
      await type($('#fld-partner')!, '1')
      expect(leave()).toBe(true)
    })

    it('kennzeichnet das System der Sitzung, nicht das für später gewählte', async () => {
      const base = { description: '', tenant: '', folder: '', favorite: false, lastUsedAt: null }
      await act(async () => {
        useSystemsStore.setState({ selectedId: 'q', systems: [
          { ...base, id: 'p', name: 'P01', url: 'http://p', env: 'PROD', color: 'lagoon' }, { ...base, id: 'q', name: 'Q01', url: 'http://q', env: 'QA' }] })
        useAuthStore.setState({ serverUrl: 'http://p' })
      })
      expect($('.sap-titlebar .sap-system')?.textContent).toBe('P01Produktivsystem')
      expect($('.sap-system-strip')?.dataset.systemColor).toBe('lagoon')
      await act(async () => useAuthStore.setState({ serverUrl: null }))
    })
  })

  describe('Hilfe und Meldungen', () => {
    it('F1 im Feld beschreibt Feld oder Spalte, sonst Tasten und Befehle', async () => {
      await openScreen(makeScreen({ table_controls: [items] }))
      $('#fld-partner')!.focus()
      await press($('#fld-partner')!, 'F1')
      expect($('[role="dialog"]')?.textContent).toMatch(/Feld: Lieferant.*F4 zeigt.*partner.*CHAR.*20/)
      await press(document.body, 'Escape')
      byLabel('Datum, Zeile 1').focus()
      await press(byLabel('Datum, Zeile 1'), 'F1')
      expect($('[role="dialog"]')?.textContent).toMatch(/Feld: Datum.*TT\.MM\.JJJJ.*DATS/)
      await press(document.body, 'Escape')
      ;(document.activeElement as HTMLElement).blur()
      await press(window, 'F1')
      expect($('[role="dialog"]')?.textContent).toMatch(/Strg\+S.*\/nend/)
    })

    it('Klick auf die Statuszeile zeigt Langtext, Fehlercode und frühere Meldungen', async () => {
      await openScreen(makeScreen())
      replies['screen.input'] = () => ({ screen: makeScreen({ messages: [{ type: 'S', text: 'Beleg 1 gesichert' }] }) })
      await press(window, 's', { ctrlKey: true })
      await settle()
      replies['screen.input'] = () => { throw new ServerError('TXN_REJECTED', 'So geht es nicht') }
      await press(window, 's', { ctrlKey: true })
      await settle()
      const status = $('.sap-status-msg')!
      expect(status.textContent).toBe('ESo geht es nicht')
      await click(status)
      expect($('.sap-msg-detail')?.textContent).toMatch(/Fehler.*So geht es nicht.*TXN_REJECTED/)
      const rows = [...document.querySelectorAll('.sap-msg-log button')]
      expect(rows).toHaveLength(2)
      await click(rows[1])
      expect($('.sap-msg-detail')?.textContent).toContain('Beleg 1 gesichert')
    })

    it('F8 führt aus, F4 ohne Wertehilfe sagt das', async () => {
      await openScreen(makeScreen({ gui_status: { functions: [fn('BACK'), fn('EXECUTE')] } }))
      await press(window, 'F8')
      expect(inputs().map((i) => i.ok_code)).toEqual(['EXECUTE'])
      await openScreen(makeScreen())
      await press(window, 'F8')
      expect(inputs()).toEqual([])
      $('#fld-note')!.focus()
      await press($('#fld-note')!, 'F4')
      expect($('.sap-status-msg')?.textContent).toContain('keine Wertehilfe')
    })
  })

  describe('Eingabehistorie', () => {
    const secret = { name: 'code', label: 'Code', type: 'CHAR' as const, value: '', secret: true }
    const enter = async (value: string) => {
      await type($('#fld-partner')!, value)
      await press($('#fld-partner')!, 'Enter')
      await settle()
    }
    const options = () => [...document.querySelectorAll('.sap-field-control [role="option"]')].map((o) => o.textContent)

    it('merkt nur nach Erfolg, nie Geheimes, und schlägt beim Tippen vor', async () => {
      const screen = makeScreen({ fields: [...makeScreen().fields, secret] })
      await openScreen(screen)
      replies['screen.input'] = () => ({ screen: { ...screen, messages: [{ type: 'E', text: 'falsch' }] } })
      await type($('#fld-code')!, 'ganz-geheim')
      await enter('4711')
      expect(localStorage.getItem('talvix-personal')).toBeNull()
      replies['screen.input'] = () => ({ screen })
      await type($('#fld-code')!, 'ganz-geheim')
      await enter('4712')
      expect(localStorage.getItem('talvix-personal')).not.toContain('ganz-geheim')
      await type($('#fld-partner')!, '47')
      expect(options()).toEqual(['4712'])
      request.mockClear()
      await press($('#fld-partner')!, 'ArrowDown')
      await press($('#fld-partner')!, 'Enter')
      expect($('#fld-partner')!.value).toBe('4712')
      expect(inputs()).toEqual([]) // Enter hat nur den Vorschlag übernommen
    })

    it('F4 öffnet trotz Vorschlag die Wertehilfe; abschalten und löschen wirken sofort', async () => {
      await openScreen(makeScreen())
      replies['screen.input'] = () => ({ screen: makeScreen() })
      await enter('4712')
      await type($('#fld-partner')!, '4')
      expect(options()).toEqual(['4712'])
      replies['valuehelp.query'] = () => ({ values: [] })
      await press($('#fld-partner')!, 'F4')
      await settle(10)
      expect($('[role="dialog"]')).not.toBeNull()
      await press(document.body, 'Escape')
      await click(button('System'))
      await click(button('Optionen'))
      await click([...document.querySelectorAll('.sap-check')].find((e) => e.textContent === 'Eingaben merken und vorschlagen')!)
      await type($('#fld-partner')!, '47')
      expect(options()).toEqual([])
      await click(button('Historie löschen'))
      expect(localStorage.getItem('talvix-personal')).not.toContain('4712')
    })
  })

  describe('Transaktionskatalog', () => {
    const leaves = () => [...document.querySelectorAll('.sap-tree-leaf')].map((e) => e.textContent)

    it('Baum, Favoriten und Palette zeigen nur, was der Server freigibt', async () => {
      expect(leaves()).toEqual(['ME21NBestellung anlegen', 'ME21NBestellung anlegen', 'MIGOWareneingang'])
      await click(byLabel('Wareneingang zu den Favoriten'))
      expect([...document.querySelectorAll('.sap-fav-code')].map((e) => e.textContent)).toEqual(['ME21N', 'MIGO'])
      await click(byLabel('Bestellung anlegen aus den Favoriten entfernen'))
      expect(leaves()[0]).toBe('MIGOWareneingang')
      await press(window, 'k', { ctrlKey: true })
      const found = [...document.querySelectorAll('.sap-palette-item')].map((e) => e.textContent).filter((text) => text?.startsWith('Transaktion'))
      expect(found).toEqual(['TransaktionBestellung anlegenME21N', 'TransaktionWareneingangMIGO'])
    })

    it('ein Tabstopp, Pfeiltasten wandern und erreichen den Stern', async () => {
      const tree = $('.sap-easyaccess')!
      expect(tree.querySelectorAll('button[tabindex="0"]')).toHaveLength(1)
      await act(async () => $('.sap-tree-folder')!.focus())
      await press(document.activeElement!, 'ArrowDown')
      expect(document.activeElement?.textContent).toBe('ME21NBestellung anlegen')
      await press(document.activeElement!, 'ArrowRight')
      expect(document.activeElement?.className).toContain('sap-tree-star')
      await press(document.activeElement!, 'ArrowLeft')
      await press(document.activeElement!, 'ArrowLeft')
      await press(document.activeElement!, 'ArrowLeft')
      expect(document.activeElement?.getAttribute('aria-expanded')).toBe('false')
    })

    it('Fehler beim Laden lässt sich wiederholen', async () => {
      useCatalogStore.getState().clear()
      const catalog = replies['txn.catalog']
      replies['txn.catalog'] = () => { throw new Error('Datenbank nicht erreichbar') }
      await act(async () => { await useCatalogStore.getState().load() })
      expect($('.sap-easyaccess [role="alert"]')?.textContent).toContain('Datenbank nicht erreichbar')
      replies['txn.catalog'] = catalog
      await click(button('Erneut versuchen'))
      expect(leaves()).toHaveLength(3)
    })
  })

  describe('Belegfluss', () => {
    const flow = makeScreen({
      screen_id: 'FLOW.1', fields: [], gui_status: { functions: [fn('BACK')] },
      table_controls: [{
        name: 'DOC_FLOW', title: 'Belege', pickable: true,
        columns: ['KIND', 'NUMBER', 'TITLE', 'DATE', 'STATUS', 'AMOUNT', 'CURRENCY'].map((field) => ({ field, header: field, type: 'CHAR' })),
        rows: [
          ['Bestellung', '45', 'Muster', '20260102', 'Offen', '10,00', 'EUR'],
          ['Wareneingang', '50', 'Muster', '20260103', 'Gebucht', '10,00', 'EUR'],
        ],
      }],
      doc_flow: { current: 1, edges: [[0, 1]], tones: ['W', 'S'] },
    })
    const nodes = () => [...document.querySelectorAll<HTMLElement>('[role="treeitem"]')]

    it('Pfeiltasten wandern, Enter und Klick senden PICK mit der Zeile des Servers', async () => {
      await openScreen(flow)
      expect(nodes()[1].getAttribute('aria-current')).toBe('true')
      expect(document.activeElement).toBe(nodes()[1])
      await press(nodes()[1], 'ArrowUp')
      expect(document.activeElement).toBe(nodes()[0])
      await press(nodes()[0], 'Enter')
      await settle()
      await click(nodes()[1])
      expect(inputs().map((i) => [i.ok_code, i.pick])).toEqual([['PICK', { table: 'DOC_FLOW', row: 0 }], ['PICK', { table: 'DOC_FLOW', row: 1 }]])
    })

    it('lässt sich auf die Tabelle umschalten', async () => {
      await openScreen(flow)
      await click(button('Als Tabelle'))
      expect(nodes()).toEqual([])
      expect(document.querySelectorAll('.sap-table-pickable')).toHaveLength(2)
      await click(button('Als Belegfluss'))
      expect(nodes()).toHaveLength(2)
    })
  })

  describe('Passwort ändern', () => {
    const open = async () => {
      await click(button('System'))
      await click(button('Passwort ändern'))
      return [...document.querySelectorAll<HTMLInputElement>('[role="dialog"] input[type="password"]')]
    }
    const reply = (status: number, body: unknown) => vi.fn(async () => new Response(JSON.stringify(body), { status }))

    it('prüft die Wiederholung, zeigt Serverfehler und schließt nach Erfolg', async () => {
      useAuthStore.setState({ token: 'tok' })
      const [current, next, repeat] = await open()
      await type(current, 'alt')
      await type(next, 'neu-geheim')
      await type(repeat, 'anders')
      const send = $<HTMLButtonElement>('[role="dialog"] [type="submit"]')!
      const wrong = reply(401, { code: 'AUTHN_INVALID_CREDENTIALS', message: 'Das aktuelle Passwort ist nicht richtig' })
      vi.stubGlobal('fetch', wrong)
      await click(send)
      expect($('[role="alert"]')?.textContent).toContain('stimmen nicht überein')
      expect(wrong).not.toHaveBeenCalled()
      await type(repeat, 'neu-geheim')
      await click(send)
      await settle()
      expect($('[role="alert"]')?.textContent).toBe('Das aktuelle Passwort ist nicht richtig')
      const ok = reply(200, {})
      vi.stubGlobal('fetch', ok)
      await click(send)
      await settle()
      const [url, init] = ok.mock.calls[0] as unknown as [string, RequestInit]
      expect(url).toMatch(/\/api\/v1\/auth\/password$/)
      expect(JSON.parse(init.body as string)).toEqual({ current_password: 'alt', new_password: 'neu-geheim' })
      expect($('[role="dialog"]')).toBeNull()
      expect(useUiStore.getState().toasts.at(-1)?.text).toEqual({ key: 'passwordChanged' })
    })
  })

  describe('Verwaltung', () => {
    const audit = (n: number) => ({ entries: Array.from({ length: n }, (_, id) => ({ id, actor: 'uuid-1', actor_name: 'meier', action: 'create', obj_type: 'user', obj_id: 'x', hash: 'abcdef', created_at: '2026-01-01T00:00:00Z' })) })
    const openAdmin = async () => {
      await click([...document.querySelectorAll('.sap-toolbar button')].find((b) => b.textContent === 'Verwaltung')!)
      await settle()
    }

    it('meldet einen nicht erreichbaren Server verständlich', async () => {
      vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')))
      vi.spyOn(console, 'warn').mockImplementation(() => {})
      await openAdmin()
      expect(host.textContent).toContain('Server nicht erreichbar')
      expect(host.textContent).not.toContain('Failed to fetch')
    })

    it('Audit-Log zeigt Namen, weist auf mehr Einträge hin und exportiert ohne Grenze', async () => {
      const fetchMock = vi.fn(async (_url: string) => new Response(JSON.stringify(audit(100))))
      vi.stubGlobal('fetch', fetchMock)
      await openAdmin()
      await click(button('Audit-Log'))
      await settle()
      expect(host.textContent).toContain('meier')
      expect(host.textContent).toContain('nur die neuesten 100 Einträge')
      fetchMock.mockImplementation(async () => ({ ok: true, text: () => Promise.reject(new TypeError('network error')) }) as never)
      await click(button('Export CSV'))
      await settle()
      const url = fetchMock.mock.lastCall![0]
      expect(url).toContain('/audit/export')
      expect(url).not.toContain('limit')
      expect(useUiStore.getState().toasts.at(-1)?.text).toEqual({ key: 'errExportIncomplete', params: undefined })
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

    it('/o<Code> öffnet einen neuen Modus, /o zeigt die Liste, /i löscht den aktuellen', async () => {
      await openScreen(makeScreen())
      await command('/ova01')
      expect(store().tabs.map((tab) => tab.code)).toEqual(['ME21N', 'VA01'])
      await command('/o')
      const rows = [...document.querySelectorAll<HTMLElement>('[role="dialog"] .sap-list-row')]
      expect(rows.map((r) => r.textContent)).toEqual(['1ME21NBeleg', '2VA01Belegaktuell'])
      await click(rows[0])
      expect(store().txnId).toBe('txn-1')
      expect($('[role="dialog"]')).toBeNull()
      await command('/i')
      expect(notify).toHaveBeenCalledWith('txn.end', { txn_id: 'txn-1' })
      expect(store().tabs.map((tab) => tab.code)).toEqual(['VA01'])
    })

    it('/nend fragt bei offenen Eingaben nach, /nex nicht', async () => {
      const logout = vi.fn(async () => {})
      await act(async () => useAuthStore.setState({ logout }))
      await openScreen(makeScreen())
      await type($('#fld-partner')!, '1')
      await command('/nend')
      expect(logout).not.toHaveBeenCalled()
      expect($('[role="alertdialog"]')?.textContent).toContain('1 ME21N')
      await click(button('Weiter bearbeiten'))
      await command('/nex')
      expect(logout).toHaveBeenCalledOnce()
    })

    it('Verlauf: nur ausgeführte Befehle, je Benutzer, mit Pfeil hoch zurück', async () => {
      const field = () => $('#command-field')!
      const shown = async (key = 'ArrowUp') => { await press(field(), key); return field().value }
      await command('Geheim-Wort!')
      replies['txn.start'] = () => { throw new Error('unbekannter Aktionscode') }
      await command('sommer2026')
      expect(await shown()).toBe('')
      await openScreen(makeScreen())
      await command('mm01')
      await command('/ova01')
      expect([await shown(), await shown(), await shown('ArrowDown'), await shown('ArrowDown')]).toEqual(['/OVA01', 'MM01', '/OVA01', ''])
      await press(field(), 'F4')
      await press(field(), 'ArrowDown')
      await press(field(), 'ArrowDown')
      expect(field().value).toBe('MM01')
      await press(field(), 'Escape')
      await act(async () => useAuthStore.setState({ userId: 'andere' }))
      expect(await shown()).toBe('')
      expect(localStorage.getItem('talvix-personal')).not.toMatch(/sommer|geheim/i)
      await act(async () => useAuthStore.setState({ userId: null }))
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
