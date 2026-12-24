import { act, useState } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { useUiStore } from '../stores/uiStore'
import { DateInput } from './DateInput'
import { filterDate } from './format'

describe('DateInput', () => {
  let host: HTMLDivElement
  let root: Root
  let last = ''
  const Field = ({ initial }: { initial: string }) => {
    const [value, setValue] = useState(initial)
    return <DateInput value={value} onChange={(v) => { last = v; setValue(v) }} />
  }
  const input = () => host.querySelector('input')!
  const button = (label: string) => host.querySelector<HTMLButtonElement>(`button[aria-label="${label}"]`)!

  beforeEach(() => {
    last = ''
    host = document.body.appendChild(document.createElement('div'))
    root = createRoot(host)
    act(() => root.render(<Field initial="20260131" />))
  })
  afterEach(() => {
    act(() => { root.unmount(); useUiStore.getState().setLanguage('de') })
    host.remove()
  })

  it('ergänzt Punkte beim Tippen, nicht beim Löschen', () => {
    let text = ''
    for (const c of '24a122026') text = filterDate(text + c, text)
    expect(text).toBe('24.12.2026')
    expect(filterDate('24.', '24.1')).toBe('24.')
  })

  it('Platzhalter, Kalender und Hinweis folgen der Sprache', () => {
    expect(input().placeholder).toBe('TT.MM.JJJJ')
    act(() => button('Kalender öffnen (Alt+Pfeil unten)').click())
    expect(host.querySelector('.sap-calendar strong')!.textContent).toBe('Januar 2026')
    act(() => useUiStore.getState().setLanguage('en'))
    expect(input().placeholder).toBe('DD.MM.YYYY')
    expect(host.querySelector('.sap-calendar strong')!.textContent).toBe('January 2026')
  })

  it('Monatswechsel bleibt im Monat, Auswahl meldet JJJJMMTT', () => {
    act(() => button('Kalender öffnen (Alt+Pfeil unten)').click())
    act(() => button('Nächster Monat').click())
    act(() => host.querySelector<HTMLButtonElement>('.sap-calendar [tabindex="0"]')!.click())
    expect(last).toBe('20260228')
    expect(input().value).toBe('28.02.2026')
    expect(host.querySelector('.sap-calendar')).toBeNull()
  })
})
