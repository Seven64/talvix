// Rechenkern: exakte Zahlen, typgerechter Vergleich, Filter, Gruppen und getrennte Summen.
import { describe, expect, it } from 'vitest'
import type { ScreenField, ScreenModel, TableColumn } from '@shared/types'
import { addDecimal, compareDecimal, formatDecimal, parseDecimal } from './decimal'
import {
  HEADER_CURRENCY, baseLayout, exportHeader, gridItems, headerCurrency, moveColumn, resolveLayout, sumLines, toggleHidden, toggleSort, unitColumn, viewRows, visibleColumns, type Layout,
} from './gridModel'

const col = (field: string, type = 'CHAR', over: Partial<TableColumn> = {}): TableColumn => ({ field, header: field, type, ...over })
// Spalten wie in MB51
const columns = [
  col('posting_date', 'DATS'), col('number'), col('quantity', 'DEC'), col('unit'), col('value', 'DEC'), col('currency'),
]
const rows = [
  ['20260201', '10', '1000,500', 'ST', '0,10', 'EUR'],
  ['20251231', '9', '9,000', 'KG', '0,20', 'USD'],
  ['', '100', '-20,000', 'ST', '', 'EUR'],
  ['20260110', '', '', 'ST', '99999999999999999,01', 'EUR'],
]
const layout = (over: Partial<Layout> = {}): Layout => ({ ...baseLayout(columns), ...over })
const order = (over: Partial<Layout>) => viewRows(rows, columns, layout(over))

describe('Dezimalzahlen', () => {
  it.each([
    ['1234,5', '1234,5'], ['1234.50', '1234,50'], ['1.234,50', '1234,50'], ['1.234.567', '1234567'], ['-0,05', '-0,05'],
    ['1.234', '1,234'], ['007', '7'], ['\u22123,1', '-3,1'],
  ])('liest „%s“ als %s', (text, expected) => expect(formatDecimal(parseDecimal(text)!)).toBe(expected))

  it.each(['', '-', 'abc', '1,2,3', '12 EUR', '1.23,5', ',', null])('lehnt „%s“ ab', (text) => expect(parseDecimal(text)).toBeNull())

  it('rechnet exakt', () => {
    expect(formatDecimal(addDecimal(parseDecimal('0,1')!, parseDecimal('0,20')!))).toBe('0,30')
    expect(formatDecimal(addDecimal(parseDecimal('90071992547409930,01')!, parseDecimal('0,02')!))).toBe('90071992547409930,03')
    expect(compareDecimal(parseDecimal('1,50')!, parseDecimal('1.5')!)).toBe(0)
  })
})

describe('Sortieren', () => {
  it('vergleicht Zahlen und Daten nach Wert; Leeres steht in beiden Richtungen am Ende', () => {
    expect(order({ sort: [{ field: 'quantity', dir: 'asc' }] })).toEqual([2, 1, 0, 3])
    expect(order({ sort: [{ field: 'quantity', dir: 'desc' }] })).toEqual([0, 1, 2, 3])
    expect(order({ sort: [{ field: 'posting_date', dir: 'asc' }] })).toEqual([1, 3, 0, 2])
    expect(order({ sort: [{ field: 'posting_date', dir: 'desc' }] })).toEqual([0, 3, 1, 2])
    expect(order({ sort: [{ field: 'number', dir: 'asc' }] })).toEqual([1, 0, 2, 3])
  })

  it('mehrere Stufen, gleiche Werte behalten die Reihenfolge des Servers', () => {
    expect(order({ sort: [{ field: 'unit', dir: 'desc' }, { field: 'value', dir: 'desc' }] })).toEqual([3, 0, 2, 1])
    expect(order({ sort: [{ field: 'unit', dir: 'asc' }] })).toEqual([1, 0, 2, 3])
  })

  it('Klick kehrt um, additiv ergänzt, kehrt um und entfernt', () => {
    let l = toggleSort(layout(), 'unit', false)
    l = toggleSort(l, 'value', true)
    expect(l.sort).toEqual([{ field: 'unit', dir: 'asc' }, { field: 'value', dir: 'asc' }])
    l = toggleSort(l, 'value', true)
    expect(l.sort[1].dir).toBe('desc')
    expect(toggleSort(l, 'value', true).sort).toEqual([{ field: 'unit', dir: 'asc' }])
    expect(toggleSort(l, 'unit', false).sort).toEqual([{ field: 'unit', dir: 'desc' }])
  })
})

describe('Filtern', () => {
  it('Text enthält, Zahl und Datum von–bis einschließlich der Grenzen', () => {
    expect(order({ filters: { number: { kind: 'text', text: '10' } } })).toEqual([0, 2])
    expect(order({ filters: { quantity: { kind: 'range', from: '-20', to: '9' } } })).toEqual([1, 2])
    expect(order({ filters: { quantity: { kind: 'range', from: '9,0', to: '' } } })).toEqual([0, 1])
    expect(order({ filters: { posting_date: { kind: 'range', from: '20260110', to: '20260201' } } })).toEqual([0, 3])
    expect(order({ filters: { quantity: { kind: 'range', from: '', to: '' } } })).toHaveLength(4)
  })

  it('Werteliste vergleicht den Schlüssel, nicht den Text', () => {
    const c = [col('state', 'SELECT', { options: [{ value: 'A', text: 'Offen' }, { value: 'B', text: 'Zu' }] })]
    const filters = { state: { kind: 'list' as const, values: ['B'] } }
    expect(viewRows([['A'], ['B'], ['']], c, { filters, sort: [], group: null })).toEqual([1])
  })
})

describe('Währung und Einheit', () => {
  it('findet die zugehörige Spalte über Typ und Feldnamen', () => {
    expect(unitColumn(columns, 2)).toBe(3)
    expect(unitColumn(columns, 4)).toBe(5)
    // MMBE: Die Einheit steht vor den Mengen, die Währung am Ende
    const stock = [col('unit'), col('free', 'DEC'), col('available', 'DEC'), col('average', 'DEC'), col('value', 'DEC'), col('currency')]
    expect(stock.map((_, i) => unitColumn(stock, i))).toEqual([-1, 0, 0, -1, 5, -1])
    const typed = [col('a', 'CURR'), col('b', 'QUAN'), col('w', 'CUKY'), col('m', 'UNIT')]
    expect(typed.map((_, i) => unitColumn(typed, i))).toEqual([2, 3, -1, -1])
  })

  it('rät nicht: ohne passende Spalte, bei Preisen und Nummern gibt es keine Summe', () => {
    // ME23N: Einheit vorhanden, Währung nur im Kopf der Maske
    const items = [col('pos', 'NUMC'), col('quantity', 'DEC'), col('unit'), col('price', 'DEC'), col('amount', 'DEC')]
    expect(items.map((_, i) => unitColumn(items, i))).toEqual([-1, 2, -1, -1, -1])
    // FBL3N: Beträge ohne Währungsspalte
    const balances = [col('debit', 'DEC'), col('credit', 'DEC')]
    expect(balances.map((_, i) => unitColumn(balances, i))).toEqual([-1, -1])
    expect(sumLines([['1,00', '2,00']], [0], balances, ['debit', 'credit'])).toEqual([])
  })
})

describe('Währung aus dem Maskenkopf', () => {
  const control = { name: 'balances', columns: [col('opening', 'DEC'), col('debit', 'DEC'), col('balance', 'DEC')], rows: [['1,00', '2,50', '9,00'], ['0,10', '', '9,00']] }
  const field = (name: string, value: string, over: Partial<ScreenField> = {}): ScreenField => ({ name, label: name, type: 'CHAR', value, ...over })
  const screen = (fields: ScreenField[], over: Partial<ScreenModel> = {}): ScreenModel =>
    ({ screen_id: 'X', title: '', fields, table_controls: [control], gui_status: { functions: [] }, messages: [], ...over })
  const error = [{ type: 'E' as const, text: 'Datum' }]

  it('gilt nur, wenn sie eindeutig und gefüllt ist und die Tabelle keine eigene hat', () => {
    expect(headerCurrency(screen([field('currency', 'EUR'), field('account', '1')]), control)).toBe('EUR')
    expect(headerCurrency(screen([field('w', 'USD', { type: 'CUKY' })]), control)).toBe('USD')
    expect(headerCurrency(screen([field('currency', '')]), control)).toBe('')
    expect(headerCurrency(screen([]), control)).toBe('')
    expect(headerCurrency(screen([field('currency', 'EUR'), field('local_currency', 'EUR')]), control)).toBe('')
    const own = { ...control, columns: [...control.columns, col('currency')] }
    expect(headerCurrency(screen([field('currency', 'EUR')], { table_controls: [own] }), own)).toBe('')
    expect(headerCurrency(null, control)).toBe('')
  })

  it('nach einem Eingabefehler zählt nur ein schreibgeschütztes Feld: Zeilen und Eingabe passen nicht mehr sicher zusammen', () => {
    expect(headerCurrency(screen([field('currency', 'USD')], { messages: error }), control)).toBe('')
    expect(headerCurrency(screen([field('currency', 'USD', { readonly: true })], { messages: error }), control)).toBe('USD')
  })

  it('summiert Beträge, aber keine Salden, Preise oder Mengen', () => {
    const [line] = sumLines(control.rows, [0, 1], control.columns, ['opening', 'debit', 'balance'], 'EUR')
    expect([...line.totals]).toEqual([
      [0, { text: '1,10', unit: 'EUR', unitCol: HEADER_CURRENCY }], [1, { text: '2,50', unit: 'EUR', unitCol: HEADER_CURRENCY }],
    ])
    expect(line.units.size).toBe(0)
    const items = [col('quantity', 'DEC'), col('price', 'DEC'), col('amount', 'DEC'), col('other', 'DEC')]
    expect(items.map((_, i) => unitColumn(items, i, 'EUR'))).toEqual([-1, -1, HEADER_CURRENCY, -1])
    expect(items.map((c) => exportHeader(c, 'EUR'))).toEqual(['quantity', 'price (EUR)', 'amount (EUR)', 'other'])
  })

  it('ein Layout behält seine Summen, auch wenn die Kopfwährung gerade fehlt', () => {
    expect(resolveLayout({ ...baseLayout(control.columns), sums: ['debit', 'balance'] }, control.columns, false).sums).toEqual(['debit'])
    expect(sumLines(control.rows, [0], control.columns, ['debit'])).toEqual([])
  })
})

describe('Summen', () => {
  const texts = (indices: number[]) => sumLines(rows, indices, columns, ['quantity', 'value']).map((l) => ({
    units: Object.fromEntries(l.units), totals: Object.fromEntries([...l.totals].map(([c, v]) => [c, `${v.text} ${v.unit}`])),
  }))

  it('trennt Währungen und Einheiten', () => {
    expect(texts([0, 1, 2, 3])).toEqual([
      { units: { 3: 'KG', 5: 'EUR' }, totals: { 2: '9,000 KG', 4: '99999999999999999,11 EUR' } },
      { units: { 3: 'ST', 5: 'USD' }, totals: { 2: '980,500 ST', 4: '0,20 USD' } },
    ])
  })

  it('unlesbare Zahl: lieber keine Summe als eine falsche', () => {
    const lines = sumLines([['x', 'EUR'], ['1,00', 'EUR'], ['2,00', 'USD']], [0, 1, 2], [col('amount', 'DEC'), col('currency')], ['amount'])
    expect(lines.map((l) => l.totals.get(0)!.text)).toEqual([null, '2,00'])
  })

  it('Gruppen mit Zwischensummen; zugeklappt bleiben Kopf und Summe', () => {
    const l = layout({ group: 'unit', sums: ['quantity'], sort: [{ field: 'unit', dir: 'desc' }, { field: 'quantity', dir: 'asc' }] })
    const view = viewRows(rows, columns, l)
    const short = (closed: string[]) => gridItems(rows, view, columns, l, new Set(closed)).map((i) =>
      (i.kind === 'row' ? i.index : i.kind === 'group' ? `${i.key}:${i.count}` : `= ${i.line.totals.get(2)!.text}`))
    expect(short([])).toEqual(['ST:3', 2, 0, 3, '= 980,500', 'KG:1', 1, '= 9,000'])
    expect(short(['ST'])).toEqual(['ST:3', '= 980,500', 'KG:1', 1, '= 9,000'])
  })
})

describe('Layout', () => {
  it('ignoriert unbekannte Spalten und reiht neue an ihrem Platz ein', () => {
    const saved: Layout = {
      order: ['currency', 'weg', 'posting_date', 'number', 'number'], hidden: ['weg', 'unit'], fixed: ['weg', 'number'], widths: { weg: 90, number: 5 },
      sort: [{ field: 'weg', dir: 'asc' }, { field: 'unit', dir: 'desc' }], filters: { weg: { kind: 'text', text: 'x' }, quantity: { kind: 'text', text: 'x' } },
      sums: ['weg', 'number', 'value'], group: 'weg',
    }
    expect(resolveLayout(saved, columns, false)).toEqual({
      order: ['currency', 'posting_date', 'number', 'quantity', 'unit', 'value'], hidden: ['unit'], fixed: ['number'], widths: { number: 40 },
      sort: [{ field: 'unit', dir: 'desc' }], filters: {}, sums: ['value'], group: null,
    })
  })

  it('bearbeitbare Tabellen übernehmen nur Breite und Sichtbarkeit; Eingabespalten bleiben sichtbar', () => {
    const items = [col('pos'), col('material', 'CHAR', { editable: true }), col('name')]
    const saved = { ...baseLayout(items), order: ['name', 'material', 'pos'], hidden: ['material', 'name'], sort: [{ field: 'pos', dir: 'desc' as const }], group: 'pos' }
    expect(resolveLayout(saved, items, true)).toMatchObject({ order: ['pos', 'material', 'name'], hidden: ['name'], sort: [], group: null })
    expect(toggleHidden(baseLayout(items), items[1]).hidden).toEqual([])
  })

  it('verschiebt in beide Richtungen, fixierte stehen links, eine Spalte bleibt immer sichtbar', () => {
    const fields = (l: Layout) => visibleColumns(l, columns).map((i) => columns[i].field)
    expect(fields(moveColumn(layout(), 'posting_date', 'quantity')).slice(0, 3)).toEqual(['number', 'quantity', 'posting_date'])
    expect(fields(moveColumn(layout(), 'quantity', 'posting_date')).slice(0, 3)).toEqual(['quantity', 'posting_date', 'number'])
    expect(fields(layout({ fixed: ['currency'] }))[0]).toBe('currency')
    const all = columns.reduce((l, c) => toggleHidden(l, c), layout())
    expect(fields(all)).toEqual(['currency'])
  })
})
