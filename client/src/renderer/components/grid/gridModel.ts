// Rechenkern der Tabelle ohne Oberfläche: Layout, Filter, Sortierung, Gruppen und Summen.
// Zeilen werden nur über ihren Index beim Server angesprochen, die Daten selbst bleiben unberührt.
import type { ScreenModel, TableColumn, TableControl } from '@shared/types'
import { asText, displayText, isInteger, isNumeric, isoDate } from '../format'
import { addDecimal, atScale, compareDecimal, formatDecimal, parseDecimal, type Decimal } from './decimal'

export type Rows = unknown[][]
export interface SortKey { field: string; dir: 'asc' | 'desc' }
export type Filter =
  | { kind: 'text'; text: string }
  | { kind: 'range'; from: string; to: string }
  | { kind: 'list'; values: string[] }

export interface Layout {
  order: string[]
  hidden: string[]
  /** Fixierte Spalten stehen immer links. */
  fixed: string[]
  widths: Record<string, number>
  sort: SortKey[]
  filters: Record<string, Filter>
  sums: string[]
  group: string | null
}

export const MIN_WIDTH = 40
export const MAX_WIDTH = 1000
export const clampWidth = (width: number) => Math.round(Math.min(MAX_WIDTH, Math.max(MIN_WIDTH, width)))

// Datumsfelder brauchen Platz für zehn Zeichen und den Kalenderknopf.
export const defaultWidth = (c: TableColumn) =>
  Math.max(c.editable && c.type === 'DATS' ? 170 : 0, c.width || Math.max(100, (c.header.length + 2) * 8))

export const filterKind = (c: TableColumn): Filter['kind'] =>
  c.options?.length ? 'list' : isNumeric(c.type) || c.type === 'DATS' ? 'range' : 'text'

// --- Währung und Einheit ---

const CURRENCY = /(^|_)(currency|curr|cuky|waers)$/i
const UNIT = /(^|_)(unit|uom|meins)$/i
const AMOUNT = /(^|_)(amount|total|value|opening|closing|debit|credit|net|base|tax|gross)$/i
const QUANTITY = /(^|_)(quantity|qty|free|ordered|reserved|available|moved|billed|open)$/i
// Preise, Kurse und laufende Salden ergeben addiert nichts Sinnvolles.
const NEVER_SUMMED = /(^|_)(price|average|rate|balance)$/i
const MONEY_NOT_SUMMED = /(^|_)(price|average|balance)$/i

export const NO_UNIT = -1
/** Die Währung steht nicht in der Tabelle, sondern gilt aus dem Maskenkopf für alle Zeilen. */
export const HEADER_CURRENCY = -2

const isCurrency = (c: { type: string; field: string }) => c.type === 'CUKY' || CURRENCY.test(c.field)
const isUnit = (c: TableColumn) => c.type === 'UNIT' || UNIT.test(c.field)

/**
 * Währung des Maskenkopfs für eine Tabelle ohne eigene Währungsspalte, sonst ''.
 * Es zählt der Stand des Servers, nicht die laufende Eingabe: Eine neu gewählte Währung gilt erst nach dem Ausführen.
 */
export function headerCurrency(screen: ScreenModel | null, control: TableControl): string {
  if (!screen?.table_controls.includes(control) || control.columns.some(isCurrency)) return ''
  const fields = screen.fields.filter((f) => isCurrency({ type: f.type, field: f.name }))
  if (fields.length !== 1) return ''
  // Nach einem Eingabefehler wiederholt der Server die alten Zeilen mit den neuen Eingaben im Kopf.
  if (!fields[0].readonly && screen.messages.some((m) => 'EAX'.includes(m.type))) return ''
  return asText(fields[0].value).trim()
}

/** Spaltenüberschrift für Dateien und Druck; die Währung aus dem Maskenkopf ginge dort sonst verloren. */
export function exportHeader(c: TableColumn, currency: string): string {
  const money = isNumeric(c.type) && !isInteger(c.type) && (c.type === 'CURR' || (c.type !== 'QUAN' && (AMOUNT.test(c.field) || MONEY_NOT_SUMMED.test(c.field))))
  return currency && money ? `${c.header} (${currency})` : c.header
}

/**
 * Index der Währungs- oder Einheitenspalte zu einer Zahlenspalte, HEADER_CURRENCY für Beträge
 * in der Währung des Maskenkopfs, sonst NO_UNIT (dann gibt es keine Summe).
 * Typ und technischer Feldname entscheiden, ob es ein Betrag oder eine Menge ist; ist beides unklar,
 * zählt nur eine unmittelbar folgende Währungs- oder Einheitenspalte.
 */
export function unitColumn(columns: TableColumn[], col: number, currency = ''): number {
  const c = columns[col]
  if (!c || !isNumeric(c.type) || isInteger(c.type) || c.options?.length || NEVER_SUMMED.test(c.field)) return NO_UNIT
  const matches = c.type === 'CURR' || (c.type !== 'QUAN' && AMOUNT.test(c.field)) ? isCurrency
    : c.type === 'QUAN' || QUANTITY.test(c.field) ? isUnit
      : null
  if (!matches) {
    const next = columns[col + 1]
    return next && (isCurrency(next) || isUnit(next)) ? col + 1 : NO_UNIT
  }
  const found = columns.flatMap((o, i) => (matches(o) ? [i] : []))
  return found.find((i) => columns[i].field.toLowerCase().startsWith(`${c.field.toLowerCase()}_`))
    ?? found.find((i) => i > col)
    ?? found.at(-1) ?? (currency && matches === isCurrency ? HEADER_CURRENCY : NO_UNIT)
}

// --- Layout ---

// Ob eine Spalte grundsätzlich summierbar ist; ob die Kopfwährung gerade gilt, entscheidet sich erst beim Summieren.
const maySum = (columns: TableColumn[], field: string) => unitColumn(columns, columns.findIndex((c) => c.field === field), '?') !== NO_UNIT

export const baseLayout = (columns: TableColumn[]): Layout => ({
  order: columns.map((c) => c.field), hidden: [], fixed: [], widths: {}, sort: [], filters: {},
  sums: columns.filter((c) => c.summable && maySum(columns, c.field)).map((c) => c.field), group: null,
})

/** Passt ein gespeichertes Layout an die Spalten der Maske an: Unbekanntes fällt weg, Neues kommt dazu. */
export function resolveLayout(saved: Layout, columns: TableColumn[], editable: boolean): Layout {
  const byField = new Map(columns.map((c) => [c.field, c]))
  const known = (fields: string[]) => [...new Set(fields)].filter((f) => byField.has(f))
  const widths = Object.fromEntries(Object.entries(saved.widths).filter(([f]) => byField.has(f)).map(([f, w]) => [f, clampWidth(w)]))
  // Eingabespalten bleiben sichtbar: Das Modell sagt nicht, welche davon Pflicht sind.
  let hidden = known(saved.hidden).filter((f) => !byField.get(f)!.editable)
  if (hidden.length >= columns.length) hidden = []
  if (editable) return { ...baseLayout(columns), hidden, widths }

  const order = known(saved.order)
  columns.forEach((c, i) => {
    if (!order.includes(c.field)) order.splice(i === 0 ? 0 : order.indexOf(columns[i - 1].field) + 1, 0, c.field)
  })
  return {
    order, hidden, widths,
    fixed: known(saved.fixed),
    sort: saved.sort.filter((s, i, all) => byField.has(s.field) && byField.get(s.field)!.sortable !== false && all.findIndex((o) => o.field === s.field) === i),
    filters: Object.fromEntries(Object.entries(saved.filters).filter(([f, filter]) => {
      const c = byField.get(f)
      return c && c.filterable !== false && filterKind(c) === filter.kind
    })),
    sums: known(saved.sums).filter((f) => maySum(columns, f)),
    group: saved.group !== null && byField.has(saved.group) ? saved.group : null,
  }
}

/** Sichtbare Spalten als Index im Spaltenmodell, fixierte zuerst. */
export function visibleColumns(layout: Layout, columns: TableColumn[]): number[] {
  const shown = layout.order.filter((f) => !layout.hidden.includes(f))
  return [...shown.filter((f) => layout.fixed.includes(f)), ...shown.filter((f) => !layout.fixed.includes(f))]
    .map((f) => columns.findIndex((c) => c.field === f)).filter((i) => i >= 0)
}

/** Stellt eine Spalte an den Platz einer anderen; fixierte und freie Spalten mischen sich nicht. */
export function moveColumn(layout: Layout, field: string, target: string): Layout {
  const from = layout.order.indexOf(field), to = layout.order.indexOf(target)
  if (from < 0 || to < 0 || from === to || layout.fixed.includes(field) !== layout.fixed.includes(target)) return layout
  const order = layout.order.filter((f) => f !== field)
  order.splice(to, 0, field)
  return { ...layout, order }
}

const toggled = (list: string[], field: string) => (list.includes(field) ? list.filter((f) => f !== field) : [...list, field])

export function toggleHidden(layout: Layout, column: TableColumn): Layout {
  const hide = !layout.hidden.includes(column.field)
  if (hide && (column.editable || layout.hidden.length >= layout.order.length - 1)) return layout
  return { ...layout, hidden: toggled(layout.hidden, column.field) }
}
export const toggleFixed = (layout: Layout, field: string): Layout => ({ ...layout, fixed: toggled(layout.fixed, field) })
export const toggleSum = (layout: Layout, field: string): Layout => ({ ...layout, sums: toggled(layout.sums, field) })

/** Klick auf den Spaltenkopf: allein sortiert nur diese Spalte, additiv kommt sie als weitere Stufe dazu. */
export function toggleSort(layout: Layout, field: string, additive: boolean): Layout {
  const current = layout.sort.find((s) => s.field === field)
  if (!additive) return { ...layout, sort: [{ field, dir: current?.dir === 'asc' ? 'desc' : 'asc' }] }
  if (!current) return { ...layout, sort: [...layout.sort, { field, dir: 'asc' }] }
  return {
    ...layout,
    sort: current.dir === 'asc'
      ? layout.sort.map((s) => (s === current ? { field, dir: 'desc' } : s))
      : layout.sort.filter((s) => s !== current),
  }
}

// --- Filtern und Sortieren ---

type Test = (cell: unknown) => boolean

function rangeTest(type: string, { from, to }: { from: string; to: string }): Test | null {
  if (type === 'DATS') {
    const low = isoDate(from), high = isoDate(to)
    if (!low && !high) return null
    return (cell) => { const date = isoDate(cell); return date !== '' && (!low || date >= low) && (!high || date <= high) }
  }
  const low = parseDecimal(from), high = parseDecimal(to)
  if (!low && !high) return null
  return (cell) => {
    const n = parseDecimal(cell)
    return n !== null && (!low || compareDecimal(n, low) >= 0) && (!high || compareDecimal(n, high) <= 0)
  }
}

function filterTest(c: TableColumn, filter: Filter): Test | null {
  if (filter.kind === 'range') return rangeTest(c.type, filter)
  if (filter.kind === 'list') return filter.values.length === 0 ? null : (cell) => filter.values.includes(asText(cell))
  const text = filter.text.trim().toLowerCase()
  return text === '' ? null : (cell) => displayText(c.type, cell, c.options).toLowerCase().includes(text)
}

export const isActiveFilter = (c: TableColumn, filter: Filter | undefined): boolean => !!filter && filterTest(c, filter) !== null

const collator = new Intl.Collator('de', { numeric: true })
// rank: 0 vergleichbarer Wert, 1 unlesbarer Text, 2 leer. Der Rang gilt in beiden Richtungen: Leeres steht am Ende.
interface Comparable { rank: 0 | 1 | 2; value: bigint | string }

function comparables(rows: Rows, indices: number[], c: TableColumn, col: number): Map<number, Comparable> {
  const numeric = isNumeric(c.type) && !c.options?.length
  const numbers = numeric ? indices.map((i) => parseDecimal(rows[i][col])) : []
  const scale = numbers.reduce((max, d) => Math.max(max, d?.scale ?? 0), 0)
  return new Map(indices.map((index, i): [number, Comparable] => {
    const text = asText(rows[index][col]).trim()
    if (text === '') return [index, { rank: 2, value: '' }]
    if (numeric) {
      const d = numbers[i]
      return [index, d ? { rank: 0, value: atScale(d, scale) } : { rank: 1, value: text }]
    }
    if (c.type === 'DATS') {
      const date = isoDate(text)
      return [index, date ? { rank: 0, value: date } : { rank: 1, value: text }]
    }
    return [index, { rank: 0, value: displayText(c.type, text, c.options) }]
  }))
}

function compare(a: Comparable, b: Comparable, factor: number): number {
  if (a.rank !== b.rank) return a.rank - b.rank
  if (typeof a.value === 'bigint' && typeof b.value === 'bigint') return a.value < b.value ? -factor : a.value > b.value ? factor : 0
  return collator.compare(String(a.value), String(b.value)) * factor
}

/** Serverindizes der Zeilen nach Filter, Gruppe und Sortierung. */
export function viewRows(rows: Rows, columns: TableColumn[], { filters, sort, group }: Pick<Layout, 'filters' | 'sort' | 'group'>): number[] {
  const tests = columns.flatMap((c, col) => {
    const test = Object.hasOwn(filters, c.field) ? filterTest(c, filters[c.field]) : null
    return test ? [{ col, test }] : []
  })
  const indices = rows.map((_, i) => i).filter((i) => tests.every(({ col, test }) => test(rows[i][col])))
  // Die Gruppe ist immer die erste Stufe, ihre Richtung kommt aus der Sortierung.
  const levels: SortKey[] = group === null ? sort
    : [{ field: group, dir: sort.find((s) => s.field === group)?.dir ?? 'asc' }, ...sort.filter((s) => s.field !== group)]
  const keys = levels.flatMap(({ field, dir }) => {
    const col = columns.findIndex((c) => c.field === field)
    return col < 0 ? [] : [{ factor: dir === 'asc' ? 1 : -1, values: comparables(rows, indices, columns[col], col) }]
  })
  if (keys.length === 0) return indices
  return indices.sort((a, b) => {
    for (const { factor, values } of keys) {
      const order = compare(values.get(a)!, values.get(b)!, factor)
      if (order !== 0) return order
    }
    return a - b
  })
}

// --- Summen ---

/** Eine Summenzeile: je Währung oder Einheit genau eine. */
export interface SumLine {
  /** Spaltenindex → Summe mit ihrer Einheit (unitCol auch HEADER_CURRENCY); text ist null, wenn eine Zelle keine lesbare Zahl enthält */
  totals: Map<number, { text: string | null; unit: string; unitCol: number }>
  /** Index der Währungs- oder Einheitenspalte → ihr Wert in dieser Zeile */
  units: Map<number, string>
}

export function sumLines(rows: Rows, indices: number[], columns: TableColumn[], sums: string[], currency = ''): SumLine[] {
  const byUnitCol = new Map<number, number[]>()
  columns.forEach((c, col) => {
    const unitCol = sums.includes(c.field) ? unitColumn(columns, col, currency) : NO_UNIT
    if (unitCol !== NO_UNIT) byUnitCol.set(unitCol, [...(byUnitCol.get(unitCol) ?? []), col])
  })
  const lines: SumLine[] = []
  for (const [unitCol, cols] of byUnitCol) {
    const units = new Map<string, Map<number, Decimal | null>>()
    for (const index of indices) {
      const row = rows[index]
      const unit = unitCol === HEADER_CURRENCY ? currency : asText(row[unitCol]).trim()
      for (const col of cols) {
        if (asText(row[col]).trim() === '') continue
        const totals = units.get(unit) ?? new Map<number, Decimal | null>()
        units.set(unit, totals)
        const value = parseDecimal(row[col])
        const sum = totals.get(col)
        totals.set(col, value === null || sum === null ? null : sum ? addDecimal(sum, value) : value)
      }
    }
    const names = [...units.keys()].sort(collator.compare)
    names.forEach((unit, i) => {
      const line = (lines[i] ??= { totals: new Map(), units: new Map() })
      if (unitCol !== HEADER_CURRENCY) line.units.set(unitCol, unit)
      for (const [col, sum] of units.get(unit)!) line.totals.set(col, { text: sum && formatDecimal(sum), unit, unitCol })
    })
  }
  return lines
}

// --- Anzeigezeilen ---

export type Item =
  | { kind: 'row'; index: number }
  | { kind: 'group'; key: string; count: number; open: boolean }
  | { kind: 'sum'; key: string; line: SumLine; first: boolean }

/** Datenzeilen, Gruppenköpfe und Zwischensummen in Anzeigereihenfolge. */
export function gridItems(rows: Rows, indices: number[], columns: TableColumn[], { group, sums }: Pick<Layout, 'group' | 'sums'>, closed: ReadonlySet<string>, currency = ''): Item[] {
  const col = group === null ? -1 : columns.findIndex((c) => c.field === group)
  if (col < 0) return indices.map((index) => ({ kind: 'row', index }))
  const groups = new Map<string, number[]>()
  for (const index of indices) {
    const key = displayText(columns[col].type, rows[index][col], columns[col].options).trim()
    const members = groups.get(key)
    if (members) members.push(index)
    else groups.set(key, [index])
  }
  return [...groups].flatMap(([key, members]): Item[] => [
    { kind: 'group', key, count: members.length, open: !closed.has(key) },
    ...(closed.has(key) ? [] : members.map((index): Item => ({ kind: 'row', index }))),
    ...sumLines(rows, members, columns, sums, currency).map((line, i): Item => ({ kind: 'sum', key, line, first: i === 0 })),
  ])
}
