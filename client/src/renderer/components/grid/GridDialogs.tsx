// Dialoge der Tabelle: Spalten, Sortieren und Gruppieren, Filter, Layouts.
// Spalten und Sortierung wirken sofort, der Filter erst mit „Filtern“.
import React, { useState } from 'react'
import type { TableColumn } from '@shared/types'
import { useT } from '../../i18n'
import { MAX_LAYOUT_NAME, layoutsOf, useLayoutStore } from '../../stores/layoutStore'
import { DateInput } from '../DateInput'
import { isoDate, realDate } from '../format'
import { Icon } from '../Icon'
import { Modal } from '../Modal'
import { parseDecimal } from './decimal'
import {
  MAX_WIDTH, MIN_WIDTH, clampWidth, defaultWidth, filterKind, moveColumn, toggleFixed, toggleHidden, toggleSum, visibleColumns,
  type Filter, type Layout, type SortKey,
} from './gridModel'

interface LayoutDialogProps {
  columns: TableColumn[]
  layout: Layout
  onChange: (layout: Layout) => void
  onClose: () => void
}

export const ColumnsDialog: React.FC<LayoutDialogProps & { editable: boolean; summable: string[]; onReset: () => void }> = ({ columns, layout, editable, summable, onChange, onReset, onClose }) => {
  const t = useT()
  // Reihenfolge wie in der Tabelle; ausgeblendete behalten ihren Platz
  const list = visibleColumns({ ...layout, hidden: [] }, columns)
  const canSum = summable.length > 0
  const lastVisible = layout.hidden.length >= columns.length - 1

  return (
    <Modal title={t('gridColumns')} onClose={onClose}>
      <div className="sap-grid-dialog">
        <table className="sap-grid-columns">
          <thead>
            <tr>
              <th scope="col">{t('gridColumn')}</th>
              <th scope="col">{t('gridVisible')}</th>
              {!editable && <th scope="col">{t('gridFixed')}</th>}
              {canSum && <th scope="col">{t('gridSum')}</th>}
              <th scope="col">{t('gridWidth')}</th>
              {!editable && <th scope="col">{t('gridOrder')}</th>}
            </tr>
          </thead>
          <tbody>
            {list.map((col, i) => {
              const c = columns[col]
              const visible = !layout.hidden.includes(c.field)
              const width = layout.widths[c.field] ?? defaultWidth(c)
              const setWidth = (el: HTMLInputElement) => {
                const next = clampWidth(Number(el.value) || defaultWidth(c))
                el.value = String(next)
                if (next !== width) onChange({ ...layout, widths: { ...layout.widths, [c.field]: next } })
              }
              const move = (step: number) => {
                const target = columns[list[i + step]]
                return target ? moveColumn(layout, c.field, target.field) : layout
              }
              return (
                <tr key={c.field}>
                  <td>{c.header || c.field}</td>
                  <td>
                    <input
                      type="checkbox"
                      aria-label={t('gridVisibleOf', { column: c.header })}
                      checked={visible}
                      disabled={visible && (c.editable || lastVisible)}
                      onChange={() => onChange(toggleHidden(layout, c))}
                    />
                  </td>
                  {!editable && (
                    <td>
                      <input type="checkbox" aria-label={t('gridFixedOf', { column: c.header })} checked={layout.fixed.includes(c.field)} onChange={() => onChange(toggleFixed(layout, c.field))} />
                    </td>
                  )}
                  {canSum && (
                    <td>
                      {summable.includes(c.field) && (
                        <input type="checkbox" aria-label={t('gridSumOf', { column: c.header })} checked={layout.sums.includes(c.field)} onChange={() => onChange(toggleSum(layout, c.field))} />
                      )}
                    </td>
                  )}
                  <td>
                    <input
                      key={width}
                      type="number"
                      className="sap-field"
                      aria-label={t('gridWidthOf', { column: c.header })}
                      min={MIN_WIDTH}
                      max={MAX_WIDTH}
                      step={10}
                      defaultValue={width}
                      onBlur={(e) => setWidth(e.currentTarget)}
                      onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); setWidth(e.currentTarget) } }}
                    />
                  </td>
                  {!editable && (
                    <td>
                      <button type="button" className="sap-f4-btn" disabled={move(-1) === layout} aria-label={t('gridMoveUp', { column: c.header })} title={t('gridMoveUp', { column: c.header })} onClick={() => onChange(move(-1))}>
                        <Icon name="arrow-up" />
                      </button>
                      <button type="button" className="sap-f4-btn" disabled={move(1) === layout} aria-label={t('gridMoveDown', { column: c.header })} title={t('gridMoveDown', { column: c.header })} onClick={() => onChange(move(1))}>
                        <Icon name="arrow-down" />
                      </button>
                    </td>
                  )}
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
      {columns.some((c) => c.editable) && <div className="sap-help-info">{t('gridInputStays')}</div>}
      <div className="sap-modal-buttons">
        <button type="button" className="sap-btn" onClick={onReset}>{t('gridReset')}</button>
        <button type="button" className="sap-btn sap-btn-primary" onClick={onClose}>{t('close')}</button>
      </div>
    </Modal>
  )
}

export const SortDialog: React.FC<LayoutDialogProps> = ({ columns, layout, onChange, onClose }) => {
  const t = useT()
  const sortable = columns.filter((c) => c.sortable !== false)
  const free = sortable.filter((c) => !layout.sort.some((s) => s.field === c.field))
  const setLevel = (i: number, next: SortKey) => onChange({ ...layout, sort: layout.sort.map((s, n) => (n === i ? next : s)) })

  return (
    <Modal title={t('gridSortGroup')} onClose={onClose}>
      <div className="sap-grid-levels sap-grid-dialog">
        {layout.sort.map((level, i) => (
          <div key={level.field} className="sap-grid-level-row">
            <select className="sap-field" aria-label={t('gridSortLevel', { n: i + 1 })} value={level.field} onChange={(e) => setLevel(i, { ...level, field: e.target.value })}>
              {sortable.filter((c) => c.field === level.field || free.includes(c)).map((c) => <option key={c.field} value={c.field}>{c.header}</option>)}
            </select>
            <select className="sap-field" aria-label={t('gridSortDirection', { n: i + 1 })} value={level.dir} onChange={(e) => setLevel(i, { ...level, dir: e.target.value === 'desc' ? 'desc' : 'asc' })}>
              <option value="asc">{t('gridAscending')}</option>
              <option value="desc">{t('gridDescending')}</option>
            </select>
            <button type="button" className="sap-f4-btn" aria-label={t('gridSortRemove', { n: i + 1 })} title={t('gridSortRemove', { n: i + 1 })} onClick={() => onChange({ ...layout, sort: layout.sort.filter((s) => s !== level) })}>
              <Icon name="close" size={12} />
            </button>
          </div>
        ))}
        {free.length > 0 && (
          <div>
            <button type="button" className="sap-btn" onClick={() => onChange({ ...layout, sort: [...layout.sort, { field: free[0].field, dir: 'asc' }] })}>
              <Icon name="plus" />{t('gridSortAdd')}
            </button>
          </div>
        )}
      </div>
      <label className="sap-grid-label">
        {t('gridGroupBy')}
        <select className="sap-field" value={layout.group ?? ''} onChange={(e) => onChange({ ...layout, group: e.target.value || null })}>
          <option value="">{t('gridNoGroup')}</option>
          {columns.map((c) => <option key={c.field} value={c.field}>{c.header}</option>)}
        </select>
      </label>
      <div className="sap-modal-buttons">
        <button type="button" className="sap-btn" onClick={() => onChange({ ...layout, sort: [], group: null })}>{t('gridReset')}</button>
        <button type="button" className="sap-btn sap-btn-primary" onClick={onClose}>{t('close')}</button>
      </div>
    </Modal>
  )
}

export const FilterDialog: React.FC<{
  column: TableColumn
  filter: Filter | undefined
  onApply: (filter: Filter | null) => void
  onClose: () => void
}> = ({ column, filter, onApply, onClose }) => {
  const t = useT()
  const kind = filterKind(column)
  const [text, setText] = useState(filter?.kind === 'text' ? filter.text : '')
  const [range, setRange] = useState(filter?.kind === 'range' ? { from: filter.from, to: filter.to } : { from: '', to: '' })
  const [values, setValues] = useState<string[]>(filter?.kind === 'list' ? filter.values : [])
  const [checked, setChecked] = useState(false)
  const isDate = column.type === 'DATS'
  const valid = (v: string) => v.trim() === '' || (isDate ? realDate(isoDate(v)) : parseDecimal(v) !== null)

  const submit = (e: React.FormEvent) => {
    e.preventDefault()
    if (kind === 'range' && !(valid(range.from) && valid(range.to))) { setChecked(true); return }
    onApply(kind === 'text' ? { kind, text } : kind === 'range' ? { kind, ...range } : { kind, values })
    onClose()
  }
  const bound = (key: 'from' | 'to', label: string) => {
    const wrong = checked && !valid(range[key])
    const common = { 'aria-label': label, 'aria-invalid': wrong || undefined, className: `sap-field${wrong ? ' sap-field-error' : ''}` }
    const set = (value: string) => setRange((cur) => ({ ...cur, [key]: value }))
    return (
      <div className="sap-grid-label">
        <span aria-hidden="true">{label}</span>
        <div className="sap-field-control">
          {isDate
            ? <DateInput {...common} value={range[key]} onChange={set} />
            : <input {...common} type="text" inputMode="decimal" autoComplete="off" value={range[key]} onChange={(e) => set(e.target.value)} />}
        </div>
        {wrong && <span className="sap-field-error-text" role="alert">{t(isDate ? 'dateInvalid' : 'gridNumberInvalid')}</span>}
      </div>
    )
  }

  return (
    <Modal title={t('filterColumn', { column: column.header })} onClose={onClose}>
      {/* noValidate: DateInput meldet Unvollständiges über die Gültigkeit, der Satz steht hier am Feld */}
      <form className="sap-grid-levels" noValidate onSubmit={submit}>
        {kind === 'text' && (
          <label className="sap-grid-label">
            {t('gridContains')}
            <input className="sap-field" type="text" autoComplete="off" value={text} onChange={(e) => setText(e.target.value)} />
          </label>
        )}
        {kind === 'range' && <>{bound('from', t('gridFrom'))}{bound('to', t('gridTo'))}</>}
        {kind === 'list' && (
          <div className="sap-grid-dialog" role="group" aria-label={column.header}>
            {column.options?.map((o) => (
              <label key={o.value} className="sap-check">
                <input
                  type="checkbox"
                  checked={values.includes(o.value)}
                  onChange={(e) => setValues((cur) => (e.target.checked ? [...cur, o.value] : cur.filter((v) => v !== o.value)))}
                />
                {o.text || t('gridGroupEmpty')}
              </label>
            ))}
          </div>
        )}
        <div className="sap-modal-buttons">
          <button type="button" className="sap-btn" onClick={() => { onApply(null); onClose() }}>{t('gridReset')}</button>
          <button type="submit" className="sap-btn sap-btn-primary">{t('gridFilterApply')}</button>
        </div>
      </form>
    </Modal>
  )
}

export const LayoutsDialog: React.FC<{
  storageKey: string
  layout: Layout
  onLoad: (layout: Layout | null) => void
  onClose: () => void
}> = ({ storageKey, layout, onLoad, onClose }) => {
  const t = useT()
  const all = useLayoutStore((s) => s.all)
  const { items, standard } = layoutsOf(all, storageKey)
  const [name, setName] = useState('')
  const [failed, setFailed] = useState(false)
  const store = useLayoutStore.getState

  const save = (e: React.FormEvent) => {
    e.preventDefault()
    if (!name.trim()) return
    const ok = store().save(storageKey, name.trim(), layout)
    setFailed(!ok)
    if (ok) setName('')
  }

  return (
    <Modal title={t('gridLayouts')} onClose={onClose}>
      <form className="sap-grid-level-row" onSubmit={save}>
        <input className="sap-field" type="text" autoComplete="off" maxLength={MAX_LAYOUT_NAME} aria-label={t('gridLayoutName')} placeholder={t('gridLayoutName')} value={name} onChange={(e) => setName(e.target.value)} />
        <button type="submit" className="sap-btn sap-btn-primary" disabled={!name.trim()}>{t('gridLayoutSave')}</button>
      </form>
      {failed && <div className="sap-field-error-text" role="alert">{t('gridLayoutFailed')}</div>}
      <div className="sap-grid-levels sap-grid-dialog">
        {items.length === 0 && <div className="sap-help-info">{t('gridLayoutsEmpty')}</div>}
        {items.map((item) => (
          <div key={item.name} className="sap-grid-level-row">
            <button type="button" className="sap-btn" aria-label={t('gridLayoutLoad', { name: item.name })} onClick={() => { onLoad(item.layout); onClose() }}>{item.name}</button>
            <label className="sap-check">
              <input
                type="checkbox"
                aria-label={t('gridLayoutStandardOf', { name: item.name })}
                checked={standard === item.name}
                onChange={(e) => setFailed(!store().setStandard(storageKey, e.target.checked ? item.name : null))}
              />
              {t('gridLayoutStandard')}
            </label>
            <button type="button" className="sap-f4-btn" aria-label={t('gridLayoutDelete', { name: item.name })} title={t('gridLayoutDelete', { name: item.name })} onClick={() => setFailed(!store().remove(storageKey, item.name))}>
              <Icon name="trash" />
            </button>
          </div>
        ))}
      </div>
      <div className="sap-modal-buttons">
        <button type="button" className="sap-btn" onClick={() => { onLoad(null); onClose() }}>{t('gridLayoutBase')}</button>
        <button type="button" className="sap-btn" onClick={onClose}>{t('close')}</button>
      </div>
    </Modal>
  )
}
