// Druckansicht einer Liste: Titel, Mandant, Stand und alle gefilterten Zeilen, ohne Fensterung.
import React from 'react'
import { createPortal } from 'react-dom'
import type { TableColumn } from '@shared/types'
import { formatDateTime, useT } from '../../i18n'
import { displayText, isNumeric } from '../format'
import { HEADER_CURRENCY, exportHeader, type Item, type Rows, type SumLine } from './gridModel'

/** Inhalt einer Summenzelle; die Einheit steht in ihrer eigenen Spalte oder, falls ausgeblendet, beim Wert. */
export function useSumText(cols: number[], columns: TableColumn[]): (line: SumLine, col: number) => string {
  const t = useT()
  const unitText = (unit: string, col: number) => (col === HEADER_CURRENCY ? unit : displayText(columns[col].type, unit, columns[col].options)) || t('gridNoUnit')
  return (line, col) => {
    const total = line.totals.get(col)
    if (total) {
      const text = total.text ?? '–'
      return cols.includes(total.unitCol) ? text : `${text} ${unitText(total.unit, total.unitCol)}`
    }
    const unit = line.units.get(col)
    return unit === undefined ? '' : unitText(unit, col)
  }
}

/** Erste freie Spalte der Zeile, dort steht „Summe“. */
export const labelColumn = (line: SumLine, cols: number[]): number => cols.find((col) => !line.totals.has(col) && !line.units.has(col)) ?? -1

export const GridPrint: React.FC<{
  title: string
  client: string
  columns: TableColumn[]
  cols: number[]
  rows: Rows
  items: Item[]
  totals: SumLine[]
  groupColumn?: TableColumn
  currency: string
}> = ({ title, client, columns, cols, rows, items, totals, groupColumn, currency }) => {
  const t = useT()
  const sumText = useSumText(cols, columns)
  const align = (c: TableColumn) => ({ textAlign: c.align ?? 'left' })
  const sumRow = (key: string, line: SumLine, label: string) => (
    <tr key={key} className="sap-grid-strong">
      {cols.map((col) => <td key={col} style={align(columns[col])} className={line.totals.has(col) ? 'sap-table-num' : undefined}>{sumText(line, col) || (col === labelColumn(line, cols) ? label : '')}</td>)}
    </tr>
  )

  return createPortal(
    <div className="sap-grid-print">
      <h1>{title}</h1>
      <p>{client && `${t('client')} ${client} · `}{t('gridPrintedAt')} {formatDateTime(new Date().toISOString())}</p>
      <table>
        <thead>
          <tr>{cols.map((col) => <th key={col} scope="col" style={align(columns[col])}>{exportHeader(columns[col], currency)}</th>)}</tr>
        </thead>
        <tbody>
          {items.map((item, i) => (item.kind === 'row'
            ? (
              <tr key={i}>
                {cols.map((col) => (
                  <td key={col} style={align(columns[col])} className={isNumeric(columns[col].type) ? 'sap-table-num' : undefined}>
                    {displayText(columns[col].type, rows[item.index][col], columns[col].options)}
                  </td>
                ))}
              </tr>
            )
            : item.kind === 'group'
              ? <tr key={i} className="sap-grid-strong"><td colSpan={cols.length}>{t('gridGroupRow', { column: groupColumn?.header ?? '', value: item.key || t('gridGroupEmpty') })} ({item.count})</td></tr>
              : sumRow(String(i), item.line, item.first ? t('gridSubtotal') : '')))}
          {/* Nicht im tfoot: Der stünde auf jeder Seite, die Summe gehört nur ans Ende. */}
          {totals.map((line, i) => sumRow(`total-${i}`, line, i === 0 ? t('gridTotal') : ''))}
        </tbody>
      </table>
    </div>,
    document.body,
  )
}
