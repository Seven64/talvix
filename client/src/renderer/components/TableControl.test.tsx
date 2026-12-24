// Tabelle bedienen: Zeilenzuordnung, Tastatur, Blockauswahl, Layouts, Druck und lange Listen.
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { TableControl } from '@shared/types'
import { useAuthStore } from '../stores/authStore'
import { useTransactionStore } from '../stores/transactionStore'
import { useUiStore } from '../stores/uiStore'
import { TableControlComponent } from './TableControl'

const list: TableControl = {
  name: 'movements', title: 'Bewegungen', pickable: true,
  columns: [
    { field: 'number', header: 'Beleg', type: 'CHAR' },
    { field: 'date', header: 'Datum', type: 'DATS' },
    { field: 'value', header: 'Wert', type: 'DEC' },
    { field: 'currency', header: 'Währung', type: 'CHAR' },
  ],
  rows: [['A', '20260301', '1000,50', 'EUR'], ['B', '20260101', '9,00', 'USD'], ['C', '20260201', '-20,00', 'EUR']],
}
const items: TableControl = {
  name: 'items', title: 'Positionen', editable: true, pickable: true,
  columns: [
    { field: 'pos', header: 'Pos', type: 'NUMC' },
    { field: 'material', header: 'Material', type: 'CHAR', editable: true },
    { field: 'name', header: 'Name', type: 'CHAR' },
  ],
  rows: [['10', 'M1', 'Eins'], ['20', 'M2', 'Zwei']],
}

let root: Root
let host: HTMLDivElement
const onPick = vi.fn()
const $ = <T extends HTMLElement = HTMLElement>(sel: string) => document.querySelector<T>(sel)!
const $$ = (sel: string) => [...document.querySelectorAll<HTMLElement>(sel)]
const byLabel = <T extends HTMLElement = HTMLElement>(label: string) => $<T>(`[aria-label="${label}"]`)
const firstCells = () => $$('tbody tr[data-item]').map((r) => r.firstElementChild!.textContent)
const show = (control: TableControl, onChange?: () => void) =>
  act(() => root.render(<TableControlComponent control={control} onPick={onPick} onChange={onChange} />))
const click = (el: Element, init: MouseEventInit = {}) => act(() => { el.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, ...init })) })
const press = (key: string, init: KeyboardEventInit = {}, el: Element = document.activeElement!) =>
  act(() => { el.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init })) })
const type = (el: HTMLElement, value: string) => act(() => {
  Object.getOwnPropertyDescriptor(Object.getPrototypeOf(el), 'value')!.set!.call(el, value)
  el.dispatchEvent(new Event(el.tagName === 'SELECT' ? 'change' : 'input', { bubbles: true }))
})
const head = (text: string) => $$('.sap-table-sort').find((b) => b.textContent!.startsWith(text))!
const menuItem = (text: string) => $$('[role="menuitem"]').find((b) => b.textContent === text)!
const button = (text: string) => $$('button').find((b) => b.textContent === text)!
const contextMenu = (el: Element) => act(() => { el.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, button: 2 })) })
function copied(): string {
  let text = ''
  const event = new Event('copy', { bubbles: true, cancelable: true })
  Object.assign(event, { clipboardData: { setData: (_: string, value: string) => { text = value } } })
  act(() => { document.activeElement!.dispatchEvent(event) })
  return text
}

beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
  localStorage.clear()
  onPick.mockReset()
  useUiStore.setState({ language: 'de', toasts: [] })
  useAuthStore.setState({ tenantId: 't1', tenantName: 'DEMO', userId: 'u1' })
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
})
afterEach(() => {
  act(() => root.unmount())
  host.remove()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('Listen', () => {
  it('sortiert über mehrere Spalten; Doppelklick und Enter melden die Zeile des Servers', () => {
    show(list)
    click(head('Währung'))
    click(head('Wert'), { shiftKey: true })
    expect(firstCells()).toEqual(['C', 'A', 'B'])
    expect($$('th[aria-sort]').map((h) => [h.title, h.getAttribute('aria-sort')])).toEqual([['Währung', 'ascending']])
    act(() => { $('tbody td').dispatchEvent(new MouseEvent('dblclick', { bubbles: true })) })
    press('Enter', {}, $$('tbody tr')[2])
    expect(onPick.mock.calls).toEqual([[2], [1]])
  })

  it('Zahlenfilter von–bis über den Dialog, mit Zurücksetzen und eigener Meldung ohne Treffer', () => {
    show(list)
    click(byLabel('Filter Wert'))
    type(byLabel('Von'), 'abc')
    click(button('Filtern'))
    expect($('[role="alert"]').textContent).toContain('Zahl')
    type(byLabel('Von'), '-20')
    type(byLabel('Bis'), '9')
    click(button('Filtern'))
    expect(firstCells()).toEqual(['B', 'C'])
    expect(byLabel('Filter Wert: -20 – 9').textContent).toBe('-20 – 9')
    expect($('.sap-grid-info').textContent).toBe('2 von 3 Zeilen')
    press('Enter', {}, $$('tbody tr')[1])
    expect(onPick).toHaveBeenCalledWith(2)
    type(byLabel('Filter Beleg'), 'zzz')
    expect($('.sap-table-empty').textContent).toBe('Zu diesem Filter gibt es keine Zeile.')
    click(byLabel('Filter zurücksetzen'))
    expect(firstCells()).toEqual(['A', 'B', 'C'])
  })

  it('Summen je Währung; ist die Währungsspalte ausgeblendet, steht sie am Betrag', () => {
    show(list)
    expect($('tfoot')).toBeNull()
    click(byLabel('Summen ein-/ausblenden'))
    const foot = () => $$('tfoot tr').map((r) => [...r.children].map((c) => c.textContent))
    expect(foot()).toEqual([['Summe', '', '980,50', 'EUR'], ['', '', '9,00', 'USD']])
    contextMenu($$('th')[3])
    click(menuItem('Spalte ausblenden'))
    expect(foot()).toEqual([['Summe', '', '980,50 EUR'], ['', '', '9,00 USD']])
  })

  it('Währung im Maskenkopf: Summe mit Währung; eine neue Auswahl zählt erst nach dem Ausführen', () => {
    const control: TableControl = { name: 'balances', rows: [['1010', '10,50'], ['1020', '2,00']], columns: [
      { field: 'number', header: 'Konto', type: 'CHAR' }, { field: 'debit', header: 'Soll', type: 'DEC' },
    ] }
    act(() => useTransactionStore.setState({
      screen: { screen_id: 'FBL3N.1', title: '', fields: [{ name: 'currency', label: 'Währung', type: 'SELECT', value: 'EUR' }], table_controls: [control], gui_status: { functions: [] }, messages: [] },
      fieldValues: { currency: 'EUR' },
    }))
    show(control)
    click(byLabel('Summen ein-/ausblenden'))
    expect($('tfoot').textContent).toBe('Summe12,50 EUR')
    act(() => useTransactionStore.setState({ fieldValues: { currency: 'USD' } }))
    expect($('tfoot').textContent).toBe('Summe12,50 EUR')
    act(() => useTransactionStore.setState({ screen: null, fieldValues: {} }))
    expect($('tfoot')).toBeNull()
  })

  it('Summen zeigen die Einheit wie die Zeilen, nicht ihren Schlüssel', () => {
    show({ name: 'items', rows: [['1,000', 'ST'], ['2,000', 'ST']], columns: [
      { field: 'quantity', header: 'Menge', type: 'DEC', summable: true },
      { field: 'unit', header: 'Einheit', type: 'SELECT', options: [{ value: 'ST', text: 'Stück' }] },
    ] })
    expect($('tfoot').textContent).toBe('3,000Stück')
  })

  it('gruppiert über das Menü; Enter klappt zu, Pfeile überspringen Summenzeilen', () => {
    show(list)
    contextMenu($$('th')[3])
    click(menuItem('Danach gruppieren'))
    const groups = $$('.sap-grid-group')
    expect(groups.map((g) => g.textContent)).toEqual(['Währung: EUR2', 'Währung: USD1'])
    act(() => groups[0].focus())
    press('Enter')
    expect($$('tbody tr[data-item]')).toHaveLength(3)
    press('ArrowDown')
    press('ArrowDown')
    press('Enter')
    expect(onPick.mock.calls).toEqual([[1]])
  })

  it('Spaltenkopf per Tastatur: Breite, Platz, zusätzliche Sortierung; der Fokus bleibt an der Spalte', () => {
    show(list)
    act(() => head('Beleg').focus())
    press('ArrowRight', { shiftKey: true })
    expect($('col').style.width).toBe('110px')
    press('ArrowRight', { ctrlKey: true })
    expect($$('th').map((h) => h.title)).toEqual(['Datum', 'Beleg', 'Wert', 'Währung'])
    expect(document.activeElement).toBe(head('Beleg'))
    press('ArrowRight')
    expect(document.activeElement).toBe(head('Wert'))
    press('Enter', { shiftKey: true })
    expect(firstCells()).toEqual(['01.02.2026', '01.01.2026', '01.03.2026'])
    expect($$('.sap-grid-head button[tabindex="0"], th [tabindex="0"]')).toHaveLength(2)
  })

  it('Spalten: ausblenden, fixieren und Breite im Dialog', () => {
    show(list)
    click(byLabel('Spalten'))
    click(byLabel('Beleg anzeigen'))
    click(byLabel('Währung fixieren'))
    const input = byLabel<HTMLInputElement>('Breite von Währung')
    input.value = '5'
    press('Enter', {}, input)
    click(button('Schließen'))
    expect($$('th').map((h) => h.title)).toEqual(['Währung', 'Datum', 'Wert'])
    expect($('th').className).toContain('sap-grid-fixed')
    expect($('col').style.width).toBe('40px')
  })

  it('Layout speichern, als Standard setzen und beim nächsten Öffnen vorfinden', () => {
    show(list)
    click(head('Wert'))
    click(byLabel('Layouts'))
    type(byLabel('Name des Layouts'), 'Nach Wert')
    click(button('Layout speichern'))
    click(byLabel('Nach Wert als Standard'))
    act(() => root.unmount())
    root = createRoot(host)
    show(list)
    expect(firstCells()).toEqual(['C', 'B', 'A'])
    click(byLabel('Layouts'))
    click(button('Ausgangslayout'))
    expect(firstCells()).toEqual(['A', 'B', 'C'])
  })

  it('Strg+Y wählt einen Block, Strg+C kopiert ihn, Esc beendet', () => {
    show(list)
    click(head('Wert')) // C, B, A
    press('y', { ctrlKey: true }, document.body)
    expect(document.activeElement).toBe($('tbody td'))
    press('ArrowDown', { shiftKey: true })
    press('ArrowRight', { shiftKey: true })
    expect($$('td[aria-selected="true"]')).toHaveLength(4)
    expect(copied()).toBe('C\t01.02.2026\r\nB\t01.01.2026')
    press('Enter')
    expect(onPick).not.toHaveBeenCalled()
    press('Escape')
    expect($('[aria-selected]')).toBeNull()
    expect(document.activeElement).toBe($$('tbody tr')[1])
  })

  it('Druckansicht: Titel, Mandant, alle Zeilen; danach ist sie wieder weg', () => {
    let printed = ''
    vi.stubGlobal('print', () => { printed = $('.sap-grid-print').textContent! })
    show(list)
    click(byLabel('Liste drucken'))
    expect(printed).toMatch(/^BewegungenMandant DEMO · Stand .*BelegDatumWertWährungA01\.03\.2026/)
    act(() => { window.dispatchEvent(new Event('afterprint')) })
    expect($('.sap-grid-print')).toBeNull()
    expect(document.body.dataset.gridPrint).toBeUndefined()
  })

  it('5000 Zeilen: nur ein Ausschnitt im Dokument, Tastatur und PICK treffen trotzdem', () => {
    show({ ...list, rows: Array.from({ length: 5000 }, (_, i) => [String(i), '20260101', `${i},00`, 'EUR']) })
    expect($$('tbody tr[data-item]').length).toBeLessThan(100)
    expect($('table').getAttribute('aria-rowcount')).toBe('5002')
    act(() => $('tbody tr[data-item="0"]').focus())
    press('End')
    expect(document.activeElement!.getAttribute('aria-rowindex')).toBe('5002')
    press('ArrowUp')
    press('Enter')
    expect(onPick).toHaveBeenCalledWith(4998)
  })

  it('Druck der ganzen Maske enthält auch die Zeilen außerhalb des Ausschnitts', () => {
    show({ ...list, rows: Array.from({ length: 300 }, (_, i) => [String(i), '20260101', `${i},00`, 'EUR']) })
    expect($$('tbody tr[data-item]').length).toBeLessThan(100)
    act(() => { window.dispatchEvent(new Event('beforeprint')) })
    expect($$('tbody tr[data-item]')).toHaveLength(300)
    act(() => { window.dispatchEvent(new Event('afterprint')) })
    expect($$('tbody tr[data-item]').length).toBeLessThan(100)
  })
})

describe('Bearbeitbare Tabellen', () => {
  it('bieten nur Spalten und Kopieren an; Eingabespalten lassen sich nicht ausblenden', () => {
    show(items, () => {})
    expect($$('.sap-grid-tools button').map((b) => b.getAttribute('aria-label'))).toEqual(['Spalten', 'Blockauswahl (Strg+Y)', 'Kopieren'])
    contextMenu($$('th')[1])
    expect($$('[role="menuitem"]').map((b) => b.textContent)).toEqual(['Kopieren', 'Blockauswahl (Strg+Y)', 'Spalten …'])
    press('Escape')
    click(byLabel('Spalten'))
    expect(byLabel<HTMLInputElement>('Material anzeigen').disabled).toBe(true)
    click(byLabel('Pos anzeigen'))
    click(button('Schließen'))
    expect($$('th[data-col]').map((h) => h.title)).toEqual(['Material', 'Name'])
  })

  it('Eingaben treffen auch mit ausgeblendeter Spalte die richtige Zelle', () => {
    let rows = items.rows
    const draw = () => root.render(<TableControlComponent control={items} rows={rows} onChange={(update) => { rows = update(rows); draw() }} />)
    act(draw)
    contextMenu($$('th')[0])
    click(menuItem('Spalte ausblenden'))
    type(byLabel('Material, Zeile 2'), 'M9')
    expect(rows).toEqual([['10', 'M1', 'Eins'], ['20', 'M9', 'Zwei']])
  })
})
