// Zahlenfelder: Filter, Einfügen, Cursor, IME — in Maskenfeldern und Tabellenzellen.
import { act, useState } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ScreenField as Field, TableControl } from '@shared/types'
import { filterNumber } from './format'
import { ScreenField } from './ScreenField'
import { TableControlComponent } from './TableControl'

describe('filterNumber', () => {
  it.each([
    ['DEC', 'abc12,5x', 2, '12,5'],
    ['CURR', '-12,50 EUR', 2, '12,50'],
    ['QUAN', '1.234,5678', 3, '1.234,567'],
    ['DEC', '1234.5', 2, '1234.5'],
    ['DEC', '1234.567', 2, '1234.56'],
    ['DEC', '1.234,50', 2, '1.234,50'],
    ['DEC', '1.234.567,50', 2, '1.234.567,50'],
    ['DEC', '1.234', 2, '1.234'], // wird beim Weitertippen 1.234,50
    ['DEC', '0.125', 2, '0.12'],
    ['DEC', '1,234.50', 2, '1234.50'],
    ['DEC', '12,5,3', undefined, '12,53'],
    ['FLTP', '1,23456789', 0, '1,23456789'],
    ['DF34_DEC', '7.0000000001', undefined, '7.0000000001'],
    ['INT4', '-1.234,5', undefined, '12345'],
    ['NUMC', '00a7', undefined, '007'],
  ])('%s: „%s“ mit %s Nachkommastellen → „%s“', (type, input, decimals, expected) => {
    expect(filterNumber(type, input, decimals)).toBe(expected)
  })

  it('jede erlaubte Schreibweise lässt sich Zeichen für Zeichen tippen', () => {
    for (const number of ['1234,5', '1234.5', '1.234,50', '12.345.678,90', '0,05', '100']) {
      expect([...number].reduce((text, ch) => filterNumber('DEC', text + ch, 2), '')).toBe(number)
    }
  })
})

describe('Zahlenfelder', () => {
  let root: Root
  let host: HTMLDivElement
  const seen = vi.fn()

  beforeEach(() => {
    vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
    seen.mockReset()
    host = document.createElement('div')
    document.body.append(host)
    root = createRoot(host)
  })
  afterEach(() => {
    act(() => root.unmount())
    host.remove()
    vi.unstubAllGlobals()
  })

  function Harness({ field }: { field: Partial<Field> }) {
    const [value, setValue] = useState<unknown>(field.value ?? '')
    return <ScreenField field={{ name: 'F', label: 'F', type: 'DEC', ...field }} value={value} onChange={(_, v) => { seen(v); setValue(v) }} />
  }
  const show = (field: Partial<Field>) => {
    act(() => root.render(<Harness field={field} />))
    return host.querySelector('input')!
  }
  // Wie der Browser nach Tippen, Einfügen oder Fallenlassen: Wert und Cursor stehen, dann folgt input.
  const input = (el: HTMLInputElement, value: string, caret = value.length, init: InputEventInit = {}) => act(() => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(el, value)
    el.setSelectionRange(caret, caret)
    el.dispatchEvent(new InputEvent('input', { bubbles: true, ...init }))
  })

  it.each(['insertFromPaste', 'insertFromDrop'])('%s: „abc12,5x“ wird zu „12,5“', (inputType) => {
    const el = show({ decimals: 2 })
    input(el, 'abc12,5x', 8, { inputType })
    expect(el.value).toBe('12,5')
    expect(seen.mock.calls).toEqual([['12,5']])
  })

  it('kürzt erst nach dem Filtern auf die Feldlänge', () => {
    const el = show({ length: 4 })
    expect(el.maxLength).toBe(-1)
    input(el, 'abc12,5x')
    expect(el.value).toBe('12,5')
    input(el, '192,5', 2) // volles Feld: das neue Zeichen entfällt, nicht das letzte
    expect(el.value).toBe('12,5')
    expect(el.selectionStart).toBe(1)
  })

  it('ein ungültiges Zeichen ändert nichts und lässt den Cursor stehen', () => {
    const el = show({ value: '1234' })
    input(el, '12x34', 3)
    expect(el.value).toBe('1234')
    expect(el.selectionStart).toBe(2)
    expect(seen).not.toHaveBeenCalled()
  })

  it('lässt eine IME-Eingabe laufen und filtert am Ende', () => {
    const el = show({ type: 'INT4' })
    input(el, 'いち1', 3, { isComposing: true })
    expect(el.value).toBe('いち1')
    expect(seen).not.toHaveBeenCalled()
    act(() => { el.dispatchEvent(new CompositionEvent('compositionend', { bubbles: true })) })
    expect(el.value).toBe('1')
    expect(seen.mock.calls).toEqual([['1']])
  })

  it('filtert auch in Tabellenzellen mit den Nachkommastellen der Spalte', () => {
    const control: TableControl = {
      name: 'items', editable: true, rows: [['', 'x']],
      columns: [
        { field: 'price', header: 'Preis', type: 'CURR', editable: true, decimals: 2 },
        { field: 'note', header: 'Notiz', type: 'CHAR', editable: true },
      ],
    }
    let rows = control.rows
    const draw = () => root.render(<TableControlComponent control={control} rows={rows} onChange={(update) => { rows = update(rows); draw() }} />)
    act(draw)
    const [price, note] = host.querySelectorAll<HTMLInputElement>('tbody input')
    input(price, 'EUR 12,555')
    input(note, 'frei 12a')
    expect(rows).toEqual([['12,55', 'frei 12a']])
    expect(price.value).toBe('12,55')
  })
})
