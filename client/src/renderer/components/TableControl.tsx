// TableControl: Listen (sortieren, filtern, gruppieren, summieren, Zeile öffnen) und editierbare Tabellen.
// Zeilenindizes nach außen meinen immer die Reihenfolge des Servers, nie die Ansicht.
// Der Rechenkern liegt in grid/gridModel.ts, hier stehen nur Darstellung und Bedienung.
import React, { useEffect, useId, useMemo, useRef, useState } from 'react'
import { flushSync } from 'react-dom'
import type { TableColumn, TableControl } from '@shared/types'
import { useT } from '../i18n'
import { PHONE, TOUCH, useMedia } from '../viewport'
import { useAuthStore } from '../stores/authStore'
import { layoutKey, standardLayout } from '../stores/layoutStore'
import { useTransactionStore } from '../stores/transactionStore'
import { useUiStore } from '../stores/uiStore'
import { asText, dateText, displayText, isNumeric, isoDate } from './format'
import { ColumnsDialog, FilterDialog, LayoutsDialog, SortDialog } from './grid/GridDialogs'
import { GridMenu, type MenuEntries } from './grid/GridMenu'
import { GridPrint, labelColumn, useSumText } from './grid/GridPrint'
import { GridToolbar, type Tool } from './grid/GridToolbar'
import { XLSX_MIME, copyText, downloadFile, fileName, toCsv, toTsv, toXlsx } from './grid/gridExport'
import {
  NO_UNIT, baseLayout, clampWidth, defaultWidth, filterKind, gridItems, headerCurrency, isActiveFilter, moveColumn, resolveLayout, sumLines,
  toggleFixed, toggleHidden, toggleSort, toggleSum, unitColumn, viewRows, visibleColumns,
  type Filter, type Item, type Layout, type Rows, type SumLine,
} from './grid/gridModel'
import { Icon } from './Icon'
import { ValueInput } from './ValueInput'

const MAX_ROWS = 500 // Obergrenze des Servers je Tabelle

// Fensterung langer Listen: Zeilenhöhe wie in styles/grid.css und styles/phone.css, Vorrat ober- und unterhalb in Zeilen
export const GRID_ROW = 28
export const GRID_ROW_TOUCH = 40
const WINDOW_FROM = 200
const STEP = 10
const VIEW_HEIGHT = 440
const WIDTH_STEP = 10
const PAGE = 10
const ACTION_WIDTH = 52
/** Mehr feste Breite ließe auf dem Smartphone keinen Platz für die übrigen Spalten. */
const MAX_FIXED_PHONE = 160

export interface CellHelp {
  row: number
  col: number
  /** Element-ID der Zelle für die Fokusrückgabe */
  fieldId: string
}

interface TableControlProps {
  control: TableControl
  /** Aktueller Stand mit Eingaben; ohne Angabe die Zeilen des Servers */
  rows?: Rows
  busy?: boolean
  onChange?: (update: (rows: Rows) => Rows) => void
  onEnter?: () => void
  onPick?: (row: number) => void
  onHelp?: (cell: CellHelp) => void
}

export const setCell = (rows: Rows, row: number, col: number, columnCount: number, value: string): Rows =>
  rows.map((r, i) => (i === row ? Array.from({ length: columnCount }, (_, j) => (j === col ? value : asText(r[j]))) : r))

/** Zelle als Anzeigezeile und sichtbare Spalte */
interface Spot { item: number; at: number }
type Dialog = 'columns' | 'sort' | 'layouts' | { filter: number }

const clamp = (n: number, max: number) => Math.max(0, Math.min(n, max))

export const TableControlComponent: React.FC<TableControlProps> = ({
  control, rows = control.rows, busy = false, onChange, onEnter, onPick, onHelp,
}) => {
  const t = useT()
  const hintId = useId()
  const phone = useMedia(PHONE)
  const rowHeight = useMedia(TOUCH) ? GRID_ROW_TOUCH : GRID_ROW
  const { columns } = control
  // Zeilen, die man nur ausfüllt, stehen auf dem Smartphone als Karten untereinander statt quer zu wischen.
  const cards = phone && !!control.fixed_rows
  const title = control.title || control.name

  const canEditRows = !!control.editable && !control.fixed_rows && !!onChange
  const isEditable = canEditRows || columns.some((c) => c.editable)
  // Nach dem Entfernen einer Zeile passen die Indizes nicht mehr zum Server.
  const canPick = !!control.pickable && !!onPick && (!isEditable || rows.length === control.rows.length)

  const tenant = useAuthStore((s) => s.tenantId ?? s.tenantName)
  const clientName = useAuthStore((s) => s.tenantName ?? s.tenantId ?? '')
  const user = useAuthStore((s) => s.userId ?? s.username)
  const transaction = useTransactionStore((s) => s.actionCode)
  const screenId = useTransactionStore((s) => s.screen?.screen_id ?? null)
  const currency = useTransactionStore((s) => headerCurrency(s.screen, control))
  const storageKey = layoutKey({ tenant, user, transaction, screen: screenId, table: control.name })

  const [layout, setLayout] = useState<Layout>(() => resolveLayout(standardLayout(storageKey) ?? baseLayout(columns), columns, isEditable))
  // Dieselbe Maske kann nach einer Antwort andere Spalten haben: Layout anpassen statt verwerfen.
  const signature = JSON.stringify([isEditable, columns.map((c) => [c.field, c.type, c.editable])])
  const [known, setKnown] = useState(signature)
  if (known !== signature) {
    setKnown(signature)
    setLayout(resolveLayout(layout, columns, isEditable))
  }

  const [closed, setClosed] = useState<ReadonlySet<string>>(new Set())
  const [activeItem, setActiveItem] = useState(0)
  const [headAt, setHeadAt] = useState(0)
  const [block, setBlock] = useState<{ anchor: Spot; head: Spot } | null>(null)
  const [menu, setMenu] = useState<{ x: number; y: number; col?: number; row?: number; exportOnly?: boolean } | null>(null)
  const [dialog, setDialog] = useState<Dialog | null>(null)
  const [printing, setPrinting] = useState<'list' | 'page' | null>(null)
  const [dragged, setDragged] = useState<{ field: string; over: string } | null>(null)
  const [scrollStep, setScrollStep] = useState(0)
  const [focusNewRow, setFocusNewRow] = useState(false)

  const boxRef = useRef<HTMLDivElement>(null)
  const scrollRef = useRef<HTMLDivElement>(null)
  const bodyRef = useRef<HTMLTableSectionElement>(null)
  const addRef = useRef<HTMLButtonElement>(null)
  const tapped = useRef(false)
  const pendingFocus = useRef<'item' | 'cell' | 'input' | null>(null)

  const { filters, sort, group, sums } = layout
  const view = useMemo(
    () => (isEditable ? rows.map((_, i) => i) : viewRows(rows, columns, { filters, sort, group })),
    [rows, columns, isEditable, filters, sort, group])
  const items = useMemo(() => gridItems(rows, view, columns, { group, sums }, closed, currency), [rows, view, columns, group, sums, closed, currency])
  const totals = useMemo(() => sumLines(rows, view, columns, sums, currency), [rows, view, columns, sums, currency])
  const cols = useMemo(() => visibleColumns(layout, columns), [layout, columns])
  const sumText = useSumText(cols, columns)

  const filtered = !isEditable && columns.some((c) => isActiveFilter(c, filters[c.field]))
  const width = (col: number) => layout.widths[columns[col].field] ?? defaultWidth(columns[col])
  const totalWidth = cols.reduce((sum, col) => sum + width(col), canEditRows ? ACTION_WIDTH : 0)
  const fixedCols = cols.filter((col) => layout.fixed.includes(columns[col].field))
  const fixedCount = cards || phone && fixedCols.reduce((sum, col) => sum + width(col), 0) > MAX_FIXED_PHONE ? 0 : fixedCols.length
  const groupColumn = columns.find((c) => c.field === group)
  const cardTitle = cards ? cols.find((col) => !columns[col].editable && (columns[col].width ?? 0) >= 200) : undefined

  /** Nächste Zeile in Schrittrichtung, die den Fokus nehmen kann (nur im Block: nur Datenzeilen). */
  const nextItem = (from: number, step: number, dataOnly: boolean): number => {
    const accepts = (item: Item | undefined) => !!item && (dataOnly ? item.kind === 'row' : item.kind !== 'sum')
    const direction = step < 0 ? -1 : 1
    const target = clamp(from + step, items.length - 1)
    for (let i = target; i >= 0 && i < items.length; i += direction) if (accepts(items[i])) return i
    for (let i = target; i >= 0 && i < items.length; i -= direction) if (accepts(items[i])) return i
    return -1
  }
  const current = nextItem(clamp(activeItem, items.length - 1), 0, false)
  const headCol = clamp(headAt, cols.length - 1)

  const spot = (s: Spot): Spot => ({ item: clamp(s.item, items.length - 1), at: clamp(s.at, cols.length - 1) })
  const blockHead = block && spot(block.head)
  const blockAnchor = block && spot(block.anchor)
  const inBlock = (item: number, at: number): boolean => !!blockHead && !!blockAnchor
    && item >= Math.min(blockHead.item, blockAnchor.item) && item <= Math.max(blockHead.item, blockAnchor.item)
    && at >= Math.min(blockHead.at, blockAnchor.at) && at <= Math.max(blockHead.at, blockAnchor.at)

  // --- Fokus und Rollen ---

  useEffect(() => {
    if (!focusNewRow) return
    setFocusNewRow(false)
    bodyRef.current?.rows[rows.length - 1]?.querySelector<HTMLElement>('[data-value-input]')?.focus()
  }, [focusNewRow, rows.length])

  // Läuft nach jedem Rendern: Erst dann gibt es die Zeile, die den Fokus bekommen soll.
  useEffect(() => {
    const kind = pendingFocus.current
    pendingFocus.current = null
    const box = scrollRef.current
    if (!kind || !box) return
    const row = bodyRef.current?.querySelector<HTMLElement>(`tr[data-item="${kind === 'item' ? current : blockHead?.item ?? current}"]`)
    const target = kind === 'item' ? row
      : kind === 'input' ? row?.querySelector<HTMLElement>('[data-value-input]')
        : row?.querySelector<HTMLElement>(`td[data-col="${cols[blockHead?.at ?? 0]}"]`)
    if (!target) return
    target.focus({ preventScroll: true })
    target.scrollIntoView?.({ block: 'nearest', inline: 'nearest' })
    // Kopf, Summen und fixierte Spalten kleben über dem Inhalt
    const rect = target.getBoundingClientRect(), frame = box.getBoundingClientRect()
    const top = box.querySelector('thead')?.getBoundingClientRect().bottom ?? frame.top
    const bottom = box.querySelector('tfoot')?.getBoundingClientRect().top ?? frame.top + box.clientHeight
    if (rect.top < top) box.scrollTop -= top - rect.top
    else if (rect.bottom > bottom) box.scrollTop += rect.bottom - bottom
    if (kind === 'cell' && blockHead && blockHead.at >= fixedCount) {
      const left = frame.left + cols.slice(0, fixedCount).reduce((sum, col) => sum + width(col), 0)
      if (rect.left < left) box.scrollLeft -= left - rect.left
    }
  })

  const focusItem = (item: number) => {
    if (item < 0) return
    pendingFocus.current = 'item'
    setActiveItem(item)
  }

  // --- Blockauswahl und Kopieren ---

  const toast = (key: 'gridCopied' | 'gridCopyFailed', n = 0) =>
    useUiStore.getState().toast({ key, params: { n } }, key === 'gridCopied' ? 'S' : 'E')

  /** Ausgewählter Block, sonst die aktuelle Zeile. */
  const copyData = () => {
    const from = blockHead && blockAnchor ? Math.min(blockHead.item, blockAnchor.item) : current
    const to = blockHead && blockAnchor ? Math.max(blockHead.item, blockAnchor.item) : current
    return {
      rows, columns,
      indices: items.slice(Math.max(0, from), to + 1).flatMap((item) => (item.kind === 'row' ? [item.index] : [])),
      cols: block ? cols.filter((_, at) => inBlock(from, at)) : cols,
    }
  }
  const copy = () => {
    const data = copyData()
    if (data.indices.length === 0) return
    void copyText(toTsv(data)).then((ok) => toast(ok ? 'gridCopied' : 'gridCopyFailed', data.indices.length))
  }
  const endBlock = () => {
    if (blockHead) setActiveItem(blockHead.item)
    pendingFocus.current = isEditable ? 'input' : 'item'
    setBlock(null)
  }
  const toggleBlock = () => {
    if (block) return endBlock()
    const item = nextItem(Math.max(0, current), 0, true)
    if (item < 0) return
    pendingFocus.current = 'cell'
    setBlock({ anchor: { item, at: 0 }, head: { item, at: 0 } })
  }
  const selectTo = (head: Spot, extend: boolean) => {
    pendingFocus.current = 'cell'
    setBlock((cur) => ({ anchor: extend && cur ? cur.anchor : head, head }))
  }

  const latest = useRef({ toggleBlock, copyData })
  latest.current = { toggleBlock, copyData }
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!(e.ctrlKey || e.metaKey) || e.shiftKey || e.altKey || e.key.toLowerCase() !== 'y') return
      if (document.querySelector('[aria-modal="true"], .sap-lock-overlay')) return
      // Gilt für die Tabelle mit Fokus, sonst für die erste der Maske
      const own = document.activeElement?.closest('.sap-table-box') ?? document.querySelector('.sap-table-box')
      if (own !== boxRef.current) return
      e.preventDefault()
      latest.current.toggleBlock()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  const blockActive = block !== null
  useEffect(() => {
    if (!blockActive) return
    const onCopy = (e: ClipboardEvent) => {
      const data = latest.current.copyData()
      if (!e.clipboardData || data.indices.length === 0 || !boxRef.current?.contains(document.activeElement)) return
      e.preventDefault()
      e.clipboardData.setData('text/plain', toTsv(data))
      useUiStore.getState().toast({ key: 'gridCopied', params: { n: data.indices.length } }, 'S')
    }
    document.addEventListener('copy', onCopy)
    return () => document.removeEventListener('copy', onCopy)
  }, [blockActive])

  const spotOf = (target: EventTarget): Spot | null => {
    const cell = (target as HTMLElement).closest<HTMLElement>('td[data-col]')
    const item = Number(cell?.closest<HTMLElement>('tr[data-item]')?.dataset.item ?? -1)
    return cell && items[item]?.kind === 'row' ? { item, at: cols.indexOf(Number(cell.dataset.col)) } : null
  }

  const onBlockKeyDown = (e: React.KeyboardEvent) => {
    if (!blockHead) return
    const { item, at } = blockHead
    const last = cols.length - 1
    const target: Record<string, () => Spot> = {
      ArrowDown: () => ({ item: nextItem(item, 1, true), at }),
      ArrowUp: () => ({ item: nextItem(item, -1, true), at }),
      PageDown: () => ({ item: nextItem(item, PAGE, true), at }),
      PageUp: () => ({ item: nextItem(item, -PAGE, true), at }),
      ArrowRight: () => ({ item, at: Math.min(last, at + 1) }),
      ArrowLeft: () => ({ item, at: Math.max(0, at - 1) }),
      Home: () => (e.ctrlKey ? { item: nextItem(0, 0, true), at: 0 } : { item, at: 0 }),
      End: () => (e.ctrlKey ? { item: nextItem(items.length - 1, 0, true), at: last } : { item, at: last }),
    }
    if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      endBlock()
    } else if (e.key.toLowerCase() === 'a' && (e.ctrlKey || e.metaKey)) {
      e.preventDefault()
      pendingFocus.current = 'cell'
      setBlock({ anchor: { item: 0, at: 0 }, head: target.End() })
    } else if (Object.hasOwn(target, e.key)) {
      e.preventDefault()
      selectTo(target[e.key](), e.shiftKey)
    }
  }

  // --- Drucken ---

  useEffect(() => {
    // Druck der ganzen Maske: Eine gefensterte Liste wäre auf dem Papier unvollständig.
    const before = () => { if (!('gridPrint' in document.body.dataset)) flushSync(() => setPrinting('page')) }
    const after = () => { delete document.body.dataset.gridPrint; setPrinting(null) }
    window.addEventListener('beforeprint', before)
    window.addEventListener('afterprint', after)
    return () => {
      window.removeEventListener('beforeprint', before)
      window.removeEventListener('afterprint', after)
    }
  }, [])
  const print = () => {
    flushSync(() => setPrinting('list'))
    document.body.dataset.gridPrint = ''
    window.print()
  }

  // --- Funktionen ---

  const exportData = () => ({ rows, columns, indices: view, cols, currency })
  const exportCsv = () => downloadFile(fileName(title, 'csv'), toCsv(exportData()), 'text/csv;charset=utf-8')
  const exportXlsx = () => downloadFile(fileName(title, 'xlsx'), toXlsx(exportData(), title), XLSX_MIME)
  const setFilter = (field: string, filter: Filter | null) => setLayout((cur) => {
    const next = { ...cur.filters }
    if (filter) next[field] = filter
    else delete next[field]
    return { ...cur, filters: next }
  })
  const setGroup = (field: string | null) => { setClosed(new Set()); setLayout((cur) => ({ ...cur, group: field })) }
  const summable = isEditable ? [] : columns.filter((_, col) => unitColumn(columns, col, currency) !== NO_UNIT).map((c) => c.field)
  const canSort = (c: TableColumn) => !isEditable && c.sortable !== false
  const resize = (field: string, next: number) => setLayout((cur) => ({ ...cur, widths: { ...cur.widths, [field]: clampWidth(next) } }))

  const exportEntries: MenuEntries = [
    { key: 'csv', label: t('gridExportCsv'), icon: 'download', onSelect: exportCsv },
    { key: 'xlsx', label: t('gridExportXlsx'), icon: 'download', onSelect: exportXlsx },
  ]
  const menuEntries = ({ col, row }: { col?: number; row?: number }): MenuEntries => {
    const c = col === undefined ? undefined : columns[col]
    const list: (MenuEntries[number] | false | undefined)[] = [
      row !== undefined && canPick && { key: 'open', label: t('gridOpen'), icon: 'edit' as const, onSelect: () => onPick?.(row) },
      { key: 'copy', label: t('copy'), icon: 'copy', onSelect: copy },
      { key: 'block', label: t('gridBlock'), icon: 'block', onSelect: toggleBlock },
      null,
      c && canSort(c) && { key: 'asc', label: t('gridSortAsc'), icon: 'arrow-up' as const, onSelect: () => setLayout((cur) => ({ ...cur, sort: [{ field: c.field, dir: 'asc' }] })) },
      c && canSort(c) && { key: 'desc', label: t('gridSortDesc'), icon: 'arrow-down' as const, onSelect: () => setLayout((cur) => ({ ...cur, sort: [{ field: c.field, dir: 'desc' }] })) },
      c && !isEditable && c.filterable !== false && { key: 'filter', label: t('gridFilterOpen'), icon: 'filter' as const, onSelect: () => setDialog({ filter: col! }) },
      c && !isEditable && { key: 'group', label: t(group === c.field ? 'gridUngroup' : 'gridGroupThis'), onSelect: () => setGroup(group === c.field ? null : c.field) },
      c && summable.includes(c.field) && { key: 'sum', label: t(sums.includes(c.field) ? 'gridSumOff' : 'gridSumOn'), icon: 'sum' as const, onSelect: () => setLayout((cur) => toggleSum(cur, c.field)) },
      c && !isEditable && { key: 'fix', label: t(layout.fixed.includes(c.field) ? 'gridUnfix' : 'gridFix'), onSelect: () => setLayout((cur) => toggleFixed(cur, c.field)) },
      c && !c.editable && cols.length > 1 && { key: 'hide', label: t('gridHide'), onSelect: () => setLayout((cur) => toggleHidden(cur, c)) },
      null,
      { key: 'columns', label: t('gridColumnsOpen'), icon: 'columns', onSelect: () => setDialog('columns') },
      ...(isEditable ? [] : [
        { key: 'sort', label: t('gridSortGroupOpen'), icon: 'sort' as const, onSelect: () => setDialog('sort') },
        { key: 'layouts', label: t('gridLayoutsOpen'), icon: 'layout' as const, onSelect: () => setDialog('layouts') },
        null, ...exportEntries,
        { key: 'print', label: t('gridPrint'), icon: 'print' as const, onSelect: print },
      ]),
    ]
    const entries = list.filter((e): e is MenuEntries[number] => e !== false && e !== undefined)
    return entries.filter((e, i) => e !== null || (i > 0 && entries[i - 1] !== null))
  }

  const tools: Tool[] = [
    { key: 'columns', label: t('gridColumns'), icon: 'columns', onPress: () => setDialog('columns') },
    ...(isEditable ? [] : [
      { key: 'sort', label: t('gridSortGroup'), icon: 'sort', onPress: () => setDialog('sort') },
      ...(filtered ? [{ key: 'filter', label: t('gridFilterClear'), icon: 'filter', onPress: () => setLayout((cur) => ({ ...cur, filters: {} })) }] : []),
      ...(summable.length > 0 ? [{
        key: 'sum', label: t('gridSums'), icon: 'sum', pressed: sums.length > 0,
        onPress: () => setLayout((cur) => ({ ...cur, sums: cur.sums.length > 0 ? [] : summable })),
      }] : []),
      { key: 'layouts', label: t('gridLayouts'), icon: 'layout', onPress: () => setDialog('layouts') },
    ] as Tool[]),
    { key: 'block', label: t('gridBlock'), icon: 'block', pressed: blockActive, onPress: toggleBlock },
    { key: 'copy', label: t('copy'), icon: 'copy', onPress: copy },
    ...(isEditable ? [] : [
      {
        key: 'export', label: t('gridExport'), icon: 'download', menu: true,
        onPress: (button) => { const r = button.getBoundingClientRect(); setMenu({ x: r.left, y: r.bottom + 4, exportOnly: true }) },
      },
      { key: 'print', label: t('gridPrint'), icon: 'print', onPress: print },
    ] as Tool[]),
  ]

  const onContextMenu = (e: React.MouseEvent) => {
    const target = e.target as HTMLElement
    if (target.closest('input, select, textarea')) return // Felder behalten ihr eigenes Menü
    e.preventDefault()
    const col = target.closest<HTMLElement>('[data-col]')?.dataset.col
    const position = target.closest<HTMLElement>('tr[data-item]')?.dataset.item
    const item = position === undefined ? undefined : items[Number(position)]
    if (position !== undefined && !block) setActiveItem(Number(position))
    // Über die Menütaste geöffnet: am Element statt an der Maus
    const r = target.getBoundingClientRect()
    setMenu({
      ...(e.button === 2 ? { x: e.clientX, y: e.clientY } : { x: r.left + 8, y: r.bottom }),
      col: col === undefined ? undefined : Number(col),
      row: item?.kind === 'row' ? item.index : undefined,
    })
  }

  // --- Spaltenkopf ---

  const startResize = (col: number, e: React.MouseEvent) => {
    e.preventDefault()
    e.stopPropagation()
    const startX = e.clientX
    const startWidth = width(col)
    const move = (m: MouseEvent) => resize(columns[col].field, startWidth + m.clientX - startX)
    const up = () => {
      document.removeEventListener('mousemove', move)
      document.removeEventListener('mouseup', up)
    }
    document.addEventListener('mousemove', move)
    document.addEventListener('mouseup', up)
  }

  const onHeadKeyDown = (e: React.KeyboardEvent<HTMLTableRowElement>) => {
    const col = cols[headCol]
    if (col === undefined) return
    const field = columns[col].field
    const step = e.key === 'ArrowLeft' ? -1 : e.key === 'ArrowRight' ? 1 : 0
    if (step !== 0) {
      e.preventDefault()
      if (e.shiftKey) return resize(field, width(col) + step * WIDTH_STEP)
      const next = headCol + step
      if (next < 0 || next >= cols.length) return
      if (e.ctrlKey || e.metaKey) {
        const moved = isEditable ? layout : moveColumn(layout, field, columns[cols[next]].field)
        if (moved === layout) return
        setLayout(moved)
        setHeadAt(next) // der Fokus wandert mit der Spalte (gleicher React-Schlüssel)
      } else {
        e.currentTarget.querySelectorAll<HTMLElement>('[data-head]')[next]?.focus()
      }
    } else if (e.key === 'Enter' && e.shiftKey && canSort(columns[col])) {
      e.preventDefault()
      setLayout(toggleSort(layout, field, true))
    } else if (e.key === 'ArrowDown' && !isEditable) {
      e.preventDefault()
      focusItem(current)
    }
  }

  const filterText = (c: TableColumn): string => {
    const filter = filters[c.field]
    if (!filter || !isActiveFilter(c, filter)) return t('filter')
    if (filter.kind === 'list') {
      return filter.values.length === 1 ? displayText(c.type, filter.values[0], c.options) : t('gridSelected', { n: filter.values.length })
    }
    if (filter.kind === 'text') return filter.text
    const show = (v: string) => (c.type === 'DATS' ? dateText(isoDate(v)) : v.trim())
    const from = show(filter.from), to = show(filter.to)
    return from && to ? `${from} – ${to}` : from ? t('gridFromValue', { value: from }) : t('gridToValue', { value: to })
  }

  // --- Zeilen ---

  const onRowKeyDown = (e: React.KeyboardEvent<HTMLTableRowElement>, position: number, item: Item) => {
    if (e.target !== e.currentTarget || block) return // Tasten in Zellen gehören der Zelle
    const steps: Record<string, number> = { ArrowDown: 1, ArrowUp: -1, PageDown: PAGE, PageUp: -PAGE, Home: -items.length, End: items.length }
    if (e.key === 'Enter') {
      e.preventDefault()
      if (item.kind === 'row' && canPick) onPick?.(item.index)
      else if (item.kind === 'group') toggleGroup(item.key)
    } else if (item.kind === 'group' && (e.key === 'ArrowRight' || e.key === 'ArrowLeft')) {
      e.preventDefault()
      if (item.open !== (e.key === 'ArrowRight')) toggleGroup(item.key)
    } else if (Object.hasOwn(steps, e.key) && !e.ctrlKey && !e.altKey) {
      e.preventDefault()
      focusItem(nextItem(position, steps[e.key], false))
    }
  }
  const toggleGroup = (key: string) => setClosed((cur) => {
    const next = new Set(cur)
    if (next.has(key)) next.delete(key)
    else next.add(key)
    return next
  })

  const renderCell = (row: unknown[], index: number, column: TableColumn, col: number) => {
    if (!column.editable || !onChange) return displayText(column.type, row[col], column.options)
    const id = `cell-${control.name}-${index}-${col}`
    const label = t('cellLabel', { column: column.header, row: index + 1 })
    const help = column.value_help && onHelp ? () => onHelp({ row: index, col, fieldId: id }) : undefined
    return (
      <div className="sap-field-control">
        <ValueInput
          id={id}
          type={column.type}
          value={row[col]}
          options={column.options}
          length={column.length}
          decimals={column.decimals}
          busy={busy}
          className="sap-field"
          aria-label={label}
          onChange={(value) => onChange((all) => setCell(all, index, col, columns.length, value))}
          onEnter={onEnter}
          onHelp={help}
        />
        {help && (
          <button type="button" className="sap-f4-btn" tabIndex={-1} onClick={help} aria-label={t('valueHelpFor', { name: label })} title={t('valueHelpKey')}>
            <Icon name="chevron-down" />
          </button>
        )}
      </div>
    )
  }

  /** Ausrichtung und Klebeposition einer Zelle */
  const cellProps = (at: number, className = ''): { style: React.CSSProperties; className: string | undefined } => {
    const fixed = at < fixedCount
    return {
      style: {
        textAlign: columns[cols[at]].align ?? 'left',
        ...(fixed && { left: cols.slice(0, at).reduce((sum, col) => sum + width(col), 0) }),
      },
      className: `${className}${fixed ? ' sap-grid-fixed' : ''}${fixed && at === fixedCount - 1 ? ' sap-grid-fixed-last' : ''}`.trim() || undefined,
    }
  }
  const sumCells = (line: SumLine, label: string) => cols.map((col, at) => (
    <td
      key={columns[col].field}
      {...cellProps(at, line.totals.has(col) ? 'sap-table-num' : label && col === labelColumn(line, cols) ? 'sap-grid-total' : '')}
      title={line.totals.get(col)?.text === null ? t('gridSumInvalid') : undefined}
    >
      {sumText(line, col) || (col === labelColumn(line, cols) ? label : '')}
    </td>
  ))

  const headRows = !isEditable && rows.length > 0 ? 2 : 1
  const colSpan = cols.length + (canEditRows ? 1 : 0)

  const pickRow = (e: React.MouseEvent, index: number) => {
    if (!(e.target as HTMLElement).closest('input, select, textarea, button')) onPick?.(index)
  }

  const renderItem = (item: Item, position: number) => {
    const rowIndex = { 'aria-rowindex': headRows + position + 1 }
    if (item.kind === 'sum') {
      return <tr key={`sum-${position}`} {...rowIndex} className="sap-grid-subtotal">{sumCells(item.line, item.first ? t('gridSubtotal') : '')}</tr>
    }
    const focusable = {
      'data-item': position,
      tabIndex: isEditable ? undefined : position === current && !block ? 0 : -1,
      onFocus: () => setActiveItem(position),
      onKeyDown: isEditable ? undefined : (e: React.KeyboardEvent<HTMLTableRowElement>) => onRowKeyDown(e, position, item),
    }
    if (item.kind === 'group') {
      return (
        <tr key={`group-${item.key}`} {...rowIndex} {...focusable} className="sap-grid-group">
          <td colSpan={colSpan}>
            <button type="button" tabIndex={-1} aria-expanded={item.open} onClick={() => toggleGroup(item.key)}>
              <Icon name={item.open ? 'chevron-down' : 'chevron-right'} size={12} />
              {t('gridGroupRow', { column: groupColumn?.header ?? '', value: item.key || t('gridGroupEmpty') })}
              <span className="sap-grid-count">{item.count}</span>
            </button>
          </td>
        </tr>
      )
    }
    const { index } = item
    const row = rows[index]
    return (
      <tr
        key={index}
        {...rowIndex}
        {...focusable}
        role={cards ? 'row' : undefined}
        className={canPick ? 'sap-table-pickable' : undefined}
        // Maus: Doppelklick. Finger: einmal tippen, denn Doppeltippen vergrößert auf manchen Geräten die Seite.
        onClick={canPick && !block ? (e) => { if (tapped.current) pickRow(e, index) } : undefined}
        onDoubleClick={canPick && !block ? (e) => { if (!tapped.current) pickRow(e, index) } : undefined}
      >
        {cols.map((col, at) => (
          <td
            key={columns[col].field}
            data-col={col}
            {...cellProps(at, isNumeric(columns[col].type) ? 'sap-table-num' : '')}
            aria-selected={block ? inBlock(position, at) : undefined}
            tabIndex={blockHead?.item === position && blockHead.at === at ? 0 : undefined}
            {...(cards && {
              role: 'gridcell', 'data-label': columns[col].header, 'data-title': col === cardTitle || undefined,
              'data-empty': (!columns[col].editable && asText(row[col]) === '') || undefined,
            })}
          >
            {renderCell(row, index, columns[col], col)}
          </td>
        ))}
        {canEditRows && (
          <td>
            <button
              type="button"
              className="sap-f4-btn"
              disabled={busy}
              aria-label={t('removeRowN', { row: index + 1 })}
              title={t('removeRow')}
              onClick={() => {
                onChange?.((all) => all.filter((_, i) => i !== index))
                addRef.current?.focus()
              }}
            >
              <Icon name="close" size={12} />
            </button>
          </td>
        )}
      </tr>
    )
  }

  // Lange Listen: nur der sichtbare Ausschnitt samt Vorrat. Die Zeile mit Fokus bleibt immer im Dokument.
  const renderBody = () => {
    if (isEditable || items.length <= WINDOW_FROM || printing === 'page') return items.map(renderItem)
    const visible = Math.ceil((scrollRef.current?.clientHeight || VIEW_HEIGHT) / rowHeight)
    const from = Math.max(0, Math.min(scrollStep, items.length - visible) - STEP)
    const to = Math.min(items.length, from + visible + 3 * STEP)
    const keep = blockHead?.item ?? current
    const shown = Array.from({ length: to - from }, (_, i) => from + i)
    if (keep >= 0 && keep < from) shown.unshift(keep)
    else if (keep >= to) shown.push(keep)
    const out: React.ReactNode[] = []
    const gap = (count: number, before: number) => {
      if (count > 0) out.push(<tr key={`gap-${before}`} className="sap-grid-gap" aria-hidden="true"><td colSpan={colSpan} style={{ height: count * rowHeight }} /></tr>)
    }
    let next = 0
    for (const position of shown) {
      gap(position - next, position)
      out.push(renderItem(items[position], position))
      next = position + 1
    }
    gap(items.length - next, items.length)
    return out
  }

  return (
    <div ref={boxRef} className="sap-table-box">
      <div className="sap-grid-head">
        {control.title && <div className="sap-table-title">{control.title}</div>}
        <span className="sap-grid-info" role="status">
          {block ? t('gridBlockHint') : filtered ? t('gridRowsOf', { shown: view.length, total: rows.length }) : ''}
        </span>
        {(rows.length > 0 || isEditable) && !cards && <GridToolbar label={t('gridToolbar', { name: title })} tools={tools} />}
      </div>
      <span id={hintId} hidden>{t(isEditable ? 'gridHeadHintEdit' : 'gridHeadHint')}</span>
      <div
        ref={scrollRef}
        className="sap-table-scroll"
        onScroll={(e) => {
          const step = Math.floor(e.currentTarget.scrollTop / rowHeight / STEP) * STEP
          if (step !== scrollStep) setScrollStep(step)
        }}
        onContextMenu={onContextMenu}
        onKeyDown={block ? onBlockKeyDown : undefined}
      >
        <table
          role="grid"
          className={`sap-table sap-grid${isEditable ? '' : ' sap-grid-list'}${block ? ' sap-grid-block' : ''}${cards ? ' sap-grid-cards' : ''}`}
          style={cards ? undefined : { width: totalWidth }}
          aria-label={title}
          aria-rowcount={headRows + items.length + totals.length}
          aria-colcount={colSpan}
          aria-multiselectable={block ? true : undefined}
        >
          <colgroup>
            {cols.map((col) => <col key={columns[col].field} style={{ width: width(col) }} />)}
            {canEditRows && <col style={{ width: ACTION_WIDTH }} />}
          </colgroup>
          <thead>
            <tr aria-rowindex={1} onKeyDown={onHeadKeyDown}>
              {cols.map((col, at) => {
                const c = columns[col]
                const level = sort.findIndex((s) => s.field === c.field)
                const direction = level < 0 ? null : sort[level].dir
                const head = {
                  'data-head': '',
                  tabIndex: at === headCol ? 0 : -1,
                  'aria-describedby': hintId,
                  onFocus: () => setHeadAt(at),
                }
                return (
                  <th
                    key={c.field}
                    scope="col"
                    data-col={col}
                    {...cellProps(at)}
                    // Nur die erste Stufe: aria-sort darf je Tabelle einmal vorkommen.
                    aria-sort={level === 0 ? (direction === 'asc' ? 'ascending' : 'descending') : undefined}
                    {...(canSort(c) ? {} : head)}
                    title={c.header}
                    draggable={!isEditable}
                    data-drop={dragged?.over === c.field && dragged.field !== c.field ? true : undefined}
                    onDragStart={(e) => {
                      e.dataTransfer.setData('application/x-talvix-column', c.field)
                      e.dataTransfer.effectAllowed = 'move'
                      setDragged({ field: c.field, over: c.field })
                    }}
                    onDragOver={(e) => {
                      if (!dragged) return
                      e.preventDefault()
                      if (dragged.over !== c.field) setDragged({ ...dragged, over: c.field })
                    }}
                    onDrop={(e) => {
                      e.preventDefault()
                      if (dragged) setLayout(moveColumn(layout, dragged.field, c.field))
                      setDragged(null)
                    }}
                    onDragEnd={() => setDragged(null)}
                  >
                    {canSort(c) ? (
                      <button type="button" className="sap-table-sort" {...head} onClick={(e) => setLayout(toggleSort(layout, c.field, e.shiftKey || e.ctrlKey || e.metaKey))}>
                        <span>{c.header}</span>
                        {direction && <Icon name={direction === 'asc' ? 'arrow-up' : 'arrow-down'} size={12} />}
                        {direction && sort.length > 1 && (
                          <span className="sap-grid-level"><span className="sr-only">{t(direction === 'asc' ? 'gridAscending' : 'gridDescending')}, {t('gridSortedAs', { n: '' })}</span>{level + 1}</span>
                        )}
                      </button>
                    ) : c.header}
                    <span className="sap-table-resize" aria-hidden="true" onMouseDown={(e) => startResize(col, e)} />
                  </th>
                )
              })}
              {canEditRows && <th scope="col"><span className="sr-only">{t('removeRow')}</span></th>}
            </tr>
            {headRows === 2 && (
              <tr className="sap-table-filter" aria-rowindex={2}>
                {cols.map((col, at) => {
                  const c = columns[col]
                  const filter = filters[c.field]
                  const label = t('filterColumn', { column: c.header })
                  return (
                    <td key={c.field} {...cellProps(at)}>
                      {c.filterable === false ? null : filterKind(c) === 'text' ? (
                        <input
                          type="text"
                          className="sap-field"
                          placeholder={t('filter')}
                          aria-label={label}
                          value={filter?.kind === 'text' ? filter.text : ''}
                          onChange={(e) => setFilter(c.field, e.target.value ? { kind: 'text', text: e.target.value } : null)}
                        />
                      ) : (
                        <button
                          type="button"
                          className="sap-field sap-grid-filter"
                          data-active={isActiveFilter(c, filter) || undefined}
                          aria-haspopup="dialog"
                          aria-label={isActiveFilter(c, filter) ? `${label}: ${filterText(c)}` : label}
                          title={filterText(c)}
                          onClick={() => setDialog({ filter: col })}
                        >
                          {filterText(c)}
                        </button>
                      )}
                    </td>
                  )
                })}
              </tr>
            )}
          </thead>
          <tbody
            ref={bodyRef}
            onPointerDown={(e) => { tapped.current = e.pointerType === 'touch' || e.pointerType === 'pen' }}
            onMouseDown={block ? (e) => {
              const at = spotOf(e.target)
              if (!at || e.button !== 0) return
              e.preventDefault() // keine Textauswahl, kein Fokus im Feld
              selectTo(at, e.shiftKey)
            } : undefined}
            onMouseOver={block ? (e) => {
              const at = e.buttons === 1 ? spotOf(e.target) : null
              if (at) selectTo(at, true)
            } : undefined}
          >
            {items.length === 0 && (
              <tr><td className="sap-table-empty" colSpan={colSpan}>{t(rows.length > 0 ? 'gridNoMatch' : 'noData')}</td></tr>
            )}
            {renderBody()}
          </tbody>
          {totals.length > 0 && (
            <tfoot>
              {totals.map((line, i) => (
                <tr key={i} aria-rowindex={headRows + items.length + i + 1}>
                  {sumCells(line, i === 0 ? t('gridTotal') : '')}
                  {canEditRows && <td />}
                </tr>
              ))}
            </tfoot>
          )}
        </table>
      </div>
      {canEditRows && (
        <div className="sap-table-actions">
          <button
            ref={addRef}
            type="button"
            className="sap-btn"
            disabled={rows.length >= MAX_ROWS}
            onClick={() => {
              if (busy) return
              onChange?.((all) => [...all, columns.map(() => '')])
              setFocusNewRow(true)
            }}
          >
            {t('addRow')}
          </button>
        </div>
      )}

      {menu && (
        <GridMenu
          label={t(menu.exportOnly ? 'gridExport' : 'gridToolbar', { name: title })}
          x={menu.x}
          y={menu.y}
          entries={menu.exportOnly ? exportEntries : menuEntries(menu)}
          onClose={() => setMenu(null)}
        />
      )}
      {dialog === 'columns' && (
        <ColumnsDialog
          columns={columns}
          layout={layout}
          editable={isEditable}
          summable={summable}
          onChange={setLayout}
          onReset={() => { const base = baseLayout(columns); setLayout((cur) => ({ ...cur, order: base.order, hidden: [], fixed: [], widths: {}, sums: base.sums })) }}
          onClose={() => setDialog(null)}
        />
      )}
      {dialog === 'sort' && (
        <SortDialog
          columns={columns}
          layout={layout}
          onChange={(next) => { if (next.group !== group) setClosed(new Set()); setLayout(next) }}
          onClose={() => setDialog(null)}
        />
      )}
      {dialog === 'layouts' && (
        <LayoutsDialog
          storageKey={storageKey}
          layout={layout}
          onLoad={(saved) => { setClosed(new Set()); setLayout(resolveLayout(saved ?? baseLayout(columns), columns, isEditable)) }}
          onClose={() => setDialog(null)}
        />
      )}
      {typeof dialog === 'object' && dialog && columns[dialog.filter] && (
        <FilterDialog
          column={columns[dialog.filter]}
          filter={filters[columns[dialog.filter].field]}
          onApply={(filter) => setFilter(columns[dialog.filter].field, filter)}
          onClose={() => setDialog(null)}
        />
      )}
      {printing === 'list' && (
        <GridPrint
          title={title}
          client={clientName}
          columns={columns}
          cols={cols}
          rows={rows}
          items={gridItems(rows, view, columns, layout, new Set(), currency)}
          totals={totals}
          groupColumn={groupColumn}
          currency={currency}
        />
      )}
    </div>
  )
}
