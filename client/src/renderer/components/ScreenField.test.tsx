// ScreenField: Zahlenfelder dürfen Eingaben nicht verfälschen.
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import type { ScreenField as Field } from '@shared/types'
import { ScreenField } from './ScreenField'

let root: Root
let host: HTMLDivElement

function typeInto(type: string, text: string): unknown {
  const onChange = vi.fn()
  const field = { name: 'F', label: 'F', type, length: 40 } as unknown as Field
  act(() => root.render(<ScreenField field={field} value="" onChange={onChange} />))
  const input = host.querySelector('input')!
  const setValue = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!
  act(() => {
    setValue.call(input, text)
    input.dispatchEvent(new Event('input', { bubbles: true }))
  })
  return onChange.mock.calls[0]?.[1]
}

describe('ScreenField', () => {
  beforeEach(() => {
    vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
    host = document.createElement('div')
    root = createRoot(host)
    document.body.append(host)
  })
  afterEach(() => {
    act(() => root.unmount())
    host.remove()
    vi.unstubAllGlobals()
  })

  it.each([
    ['DEC', '12.', '12.'],
    ['DEC', '12.50', '12.50'],
    ['DF34_DEC', '0.1000000000000000000000001', '0.1000000000000000000000001'],
    ['NUMC', '000123', '000123'],
    ['NUMC', '12a3', '123'],
    ['INT8', '9007199254740993', '9007199254740993'],
    ['DATS', '2026-01-31', '20260131'],
    ['DATS', '31.1.2026', '20260131'],
    ['DATS', '31/01/2026', '20260131'],
    ['DATS', '31012', '31.01.2'],
    ['DATS', '31.02.2026', '31.02.2026'],
    ['DATS', 'morgen', ''],
  ])('%s: %s bleibt %s', (type, text, expected) => {
    expect(typeInto(type, text)).toBe(expected)
  })

  const show = (field: Partial<Field>, value: unknown) => {
    act(() => root.render(<ScreenField field={{ name: 'F', label: 'F', type: 'CHAR', ...field }} value={value} onChange={() => {}} />))
    return host.querySelector<HTMLInputElement & HTMLSelectElement>('#fld-F')!
  }
  const options = [{ value: 'EUR', text: 'Euro' }, { value: 'USD', text: 'US-Dollar' }]

  it('Datum im Format JJJJMMTT erscheint in der Datumseingabe, schreibgeschützt als TT.MM.JJJJ', () => {
    expect(show({ type: 'DATS' }, '20260131').value).toBe('31.01.2026')
    expect(show({ type: 'DATS', readonly: true }, '20260131').value).toBe('31.01.2026')
  })

  it('Auswahl zeigt den Vorgabewert, schreibgeschützt den Text der Option', () => {
    const select = show({ type: 'SELECT', required: true, options }, 'USD')
    expect(select.value).toBe('USD')
    expect([...select.options].map((o) => o.value)).toEqual(['EUR', 'USD'])
    expect(show({ type: 'SELECT', readonly: true, options }, 'USD').value).toBe('US-Dollar')
  })

  it('ein Wert außerhalb der Liste bleibt sichtbar statt still zu wechseln', () => {
    expect(show({ type: 'SELECT', required: true, options }, 'JPY').value).toBe('JPY')
  })

  it('geheime Felder sind Passwortfelder ohne Autofill', () => {
    const input = show({ secret: true }, 'x')
    expect(input.type).toBe('password')
    expect(input.autocomplete).toBe('new-password')
  })
})
