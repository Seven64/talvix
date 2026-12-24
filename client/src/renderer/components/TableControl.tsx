// TableControl: Listen (sortieren, filtern, Zeile öffnen) und editierbare Tabellen.
// Zeilenindizes nach außen meinen immer die Reihenfolge des Servers, nie die Ansicht.
import React, { useEffect, useMemo, useRef, useState } from 'react'
import type { TableColumn, TableControl } from '@shared/types'
import { useT } from '../i18n'
import { asText, displayText, isNumeric, parseNumber } from './format'
import { Icon } from './Icon'
import { ValueInput } from './ValueInput'

const MAX_ROWS = 500 // Obergrenze des Servers je Tabelle

type Rows = unknown[][]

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

// Datumsfelder brauchen Platz für zehn Zeichen und den Kalenderknopf.
const defaultWidth = (c: TableColumn) => Math.max(c.editable && c.type === 'DATS' ? 170 : 0, c.width || Math.max(100, (c.header.length + 2) * 8))

function compare(type: string, a: unknown, b: unknown, factor: number): number {
  const [x, y] = isNumeric(type) ? [parseNumber(a), parseNumber(b)] : [asText(a) || null, asText(b) || null]
  if (x === null || y === null) return x === y ? 0 : x === null ? 1 : -1 // Leeres steht immer am Ende
  const order = typeof x === 'number' && typeof y === 'number'
    ? x - y
    : String(x).localeCompare(String(y), 'de', { numeric: true })
  return order * factor
}

function columnSum(rows: Rows, col: number): string {
  const values = rows.map((r) => r[col]).filter((v) => parseNumber(v) !== null)
  const decimals = Math.max(0, ...values.map((v) => /[.,](\d+)$/.exec(asText(v).trim())?.[1].length ?? 0))
  const sum = values.reduce<number>((acc, v) => acc + (parseNumber(v) ?? 0), 0)
  // Schreibweise der Zellen: Der Server liefert Zahlen in jeder Sprache mit Dezimalkomma.
  return sum.toLocaleString('de-DE', { minimumFractionDigits: decimals, maximumFractionDigits: decimals })
}

export const TableControlComponent: React.FC<TableControlProps> = ({
  control, rows = control.rows, busy = false, onChange, onEnter, onPick, onHelp,
}) => {
  const t = useT()
  const { columns } = control
  const [sort, setSort] = useState<{ col: number; factor: 1 | -1 } | null>(null)
  const [filters, setFilters] = useState<Record<string, string>>({})
  const [widths, setWidths] = useState<Record<string, number>>({})
  const [activeRow, setActiveRow] = useState(0)
  const [focusNewRow, setFocusNewRow] = useState(false)
  const bodyRef = useRef<HTMLTableSectionElement>(null)
  const addRef = useRef<HTMLButtonElement>(null)

  const canEditRows = !!control.editable && !control.fixed_rows && !!onChange
  const isEditable = canEditRows || columns.some((c) => c.editable)
  // Nach dem Entfernen einer Zeile passen die Indizes nicht mehr zum Server.
  const canPick = !!control.pickable && !!onPick && (!isEditable || rows.length === control.rows.length)

  const view = useMemo(() => {
    const all = rows.map((row, index) => ({ row, index }))
    if (isEditable) return all
    const active = columns
      .map((c, col) => ({ c, col, text: (filters[c.field] ?? '').trim().toLowerCase() }))
      .filter((f) => f.text)
    const visible = all.filter(({ row }) =>
      active.every(({ c, col, text }) => displayText(c.type, row[col], c.options).toLowerCase().includes(text)))
    if (sort) visible.sort((a, b) => compare(columns[sort.col].type, a.row[sort.col], b.row[sort.col], sort.factor))
    return visible
  }, [rows, isEditable, columns, filters, sort])

  const current = Math.min(activeRow, Math.max(0, view.length - 1))

  useEffect(() => {
    if (!focusNewRow) return
    setFocusNewRow(false)
    bodyRef.current?.rows[rows.length - 1]?.querySelector<HTMLElement>('[data-value-input]')?.focus()
  }, [focusNewRow, rows.length])

  const startResize = (column: TableColumn, e: React.MouseEvent) => {
    e.preventDefault()
    const startX = e.clientX
    const startWidth = widths[column.field] ?? defaultWidth(column)
    const move = (m: MouseEvent) =>
      setWidths((prev) => ({ ...prev, [column.field]: Math.max(50, startWidth + m.clientX - startX) }))
    const up = () => {
      document.removeEventListener('mousemove', move)
      document.removeEventListener('mouseup', up)
    }
    document.addEventListener('mousemove', move)
    document.addEventListener('mouseup', up)
  }

  const onRowKeyDown = (e: React.KeyboardEvent<HTMLTableRowElement>, position: number, index: number) => {
    if (e.target !== e.currentTarget) return // Tasten in Zellen gehören der Zelle
    if (e.key === 'Enter') {
      e.preventDefault()
      onPick?.(index)
    } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      const next = Math.min(view.length - 1, Math.max(0, position + (e.key === 'ArrowDown' ? 1 : -1)))
      setActiveRow(next)
      bodyRef.current?.rows[next]?.focus()
    }
  }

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

  const totalWidth = columns.reduce((sum, c) => sum + (widths[c.field] ?? defaultWidth(c)), canEditRows ? 52 : 0)
  const align = (c: TableColumn) => ({ textAlign: c.align ?? 'left' })

  return (
    <div className="sap-table-box">
      {control.title && <div className="sap-table-title">{control.title}</div>}
      <div className="sap-table-scroll">
        <table className="sap-table" style={{ width: totalWidth }} aria-label={control.title || control.name}>
          <colgroup>
            {columns.map((c) => <col key={c.field} style={{ width: widths[c.field] ?? defaultWidth(c) }} />)}
            {canEditRows && <col style={{ width: 52 }} />}
          </colgroup>
          <thead>
            <tr>
              {columns.map((c, col) => {
                const sorted = !isEditable && sort?.col === col ? sort.factor : 0
                return (
                  <th
                    key={c.field}
                    scope="col"
                    style={align(c)}
                    aria-sort={sorted === 1 ? 'ascending' : sorted === -1 ? 'descending' : undefined}
                  >
                    {c.sortable && !isEditable ? (
                      <button type="button" className="sap-table-sort" onClick={() => setSort({ col, factor: sorted === 1 ? -1 : 1 })}>
                        {c.header}{sorted !== 0 && <Icon name={sorted === 1 ? 'arrow-up' : 'arrow-down'} size={12} />}
                      </button>
                    ) : c.header}
                    <span className="sap-table-resize" aria-hidden="true" onMouseDown={(e) => startResize(c, e)} />
                  </th>
                )
              })}
              {canEditRows && <th scope="col"><span className="sr-only">{t('removeRow')}</span></th>}
            </tr>
            {!isEditable && rows.length > 0 && (
              <tr className="sap-table-filter">
                {columns.map((c) => (
                  <td key={c.field} style={align(c)}>
                    <input
                      type="text"
                      className="sap-field"
                      placeholder={t('filter')}
                      aria-label={t('filterColumn', { column: c.header })}
                      value={filters[c.field] ?? ''}
                      onChange={(e) => setFilters((prev) => ({ ...prev, [c.field]: e.target.value }))}
                    />
                  </td>
                ))}
              </tr>
            )}
          </thead>
          <tbody ref={bodyRef}>
            {view.length === 0 && (
              <tr><td className="sap-table-empty" colSpan={columns.length + (canEditRows ? 1 : 0)}>{t('noData')}</td></tr>
            )}
            {view.map(({ row, index }, position) => (
              <tr
                key={index}
                className={canPick ? 'sap-table-pickable' : undefined}
                tabIndex={canPick ? (position === current ? 0 : -1) : undefined}
                onFocus={() => setActiveRow(position)}
                onKeyDown={canPick ? (e) => onRowKeyDown(e, position, index) : undefined}
                onDoubleClick={canPick ? (e) => {
                  if (!(e.target as HTMLElement).closest('input, select, textarea, button')) onPick?.(index)
                } : undefined}
              >
                {columns.map((c, col) => (
                  <td key={c.field} style={align(c)} className={isNumeric(c.type) ? 'sap-table-num' : undefined}>
                    {renderCell(row, index, c, col)}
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
            ))}
          </tbody>
          {columns.some((c) => c.summable) && (
            <tfoot>
              <tr>
                {columns.map((c, col) => (
                  <td key={c.field} style={align(c)} className="sap-table-num">
                    {c.summable ? `Σ ${columnSum(view.map((v) => v.row), col)}` : ''}
                  </td>
                ))}
                {canEditRows && <td />}
              </tr>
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
    </div>
  )
}
