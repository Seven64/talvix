// Smartphone: Das Layout folgt der Fenstergröße von selbst, Zeilen öffnen sich mit einem Tippen.
import { act } from 'react'
import { readFileSync } from 'node:fs'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import App from './App'
import { useAuthStore } from './stores/authStore'
import { useCatalogStore } from './stores/catalogStore'
import { useTransactionStore } from './stores/transactionStore'
import { useUiStore } from './stores/uiStore'
import { COARSE, PHONE, TOUCH } from './viewport'

const request = vi.hoisted(() => vi.fn())
vi.mock('@/services/websocket', () => ({
  getWebSocketService: vi.fn(() => ({ request, notify: vi.fn(), onEvent: () => () => {}, onError: () => () => {}, onConnect: () => () => {} })),
}))

const screen = {
  screen_id: 'LIST', title: 'Bestellungen', messages: [],
  fields: [{ name: 'vendor', label: 'Lieferant', type: 'CHAR', value: '' }],
  table_controls: [{ name: 'hits', title: 'Treffer', pickable: true, columns: [{ field: 'no', header: 'Nummer', type: 'CHAR' }], rows: [['A'], ['B']] }],
  gui_status: { functions: [{ code: 'BACK', text: 'Zurück', icon: '', enabled: true }] },
}

let root: Root
let host: HTMLDivElement
let size: { width: number; height: number; coarse: boolean }
const listeners = new Set<() => void>()

// jsdom kennt kein matchMedia; ausgewertet werden nur die drei Bedingungen aus viewport.ts
const evaluate = (query: string) => query.split(', ').some((part) => {
  const [, name, value] = /\((max-width|max-height|pointer): ([^)]+)\)/.exec(part)!
  return name === 'pointer' ? size.coarse : (name === 'max-width' ? size.width : size.height) <= parseFloat(value)
})
const resize = (width: number, height: number, coarse = true) => act(async () => {
  size = { width, height, coarse }
  listeners.forEach((l) => l())
})
const $ = (sel: string) => document.querySelector<HTMLElement>(sel)
const byLabel = (label: string) => $(`[aria-label="${label}"]`)!
const click = (el: Element) => act(async () => { (el as HTMLElement).click() })
const inputs = () => request.mock.calls.filter(([op]) => op === 'screen.input').map(([, payload]) => [payload.ok_code, payload.pick?.row])
const pointer = (el: Element, pointerType: string) => act(async () => {
  el.dispatchEvent(Object.assign(new MouseEvent('pointerdown', { bubbles: true }), { pointerType }))
})

beforeEach(async () => {
  size = { width: 390, height: 844, coarse: true }
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
  vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new Error('offline')))
  vi.stubGlobal('matchMedia', (query: string) => ({
    get matches() { return evaluate(query) },
    addEventListener: (_: string, l: () => void) => listeners.add(l),
    removeEventListener: (_: string, l: () => void) => listeners.delete(l),
  }))
  localStorage.clear()
  request.mockReset()
  request.mockImplementation(async (op: string) => (op === 'txn.catalog'
    ? { familiar: true, items: [{ code: 'ME21N', alias: 'MM.PUR.010', title: 'Bestellung anlegen', group: 'Einkauf' }] }
    : { txn_id: 'txn-1', screen }))
  useTransactionStore.getState().clearTransaction()
  useCatalogStore.getState().clear()
  useUiStore.setState({ toasts: [], log: [], language: 'de' })
  useAuthStore.setState({ isAuthenticated: true, demoMode: false, token: null, restoreSession: vi.fn() } as never)
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  await act(async () => root.render(<App />))
})
afterEach(async () => {
  await act(async () => root.unmount())
  host.remove()
  vi.unstubAllGlobals()
})

it.each([[320, 568], [360, 780], [384, 832], [390, 844], [402, 874], [412, 915], [414, 921], [430, 932], [440, 956], [844, 390]])(
  '%i × %i zeigt die Kopfzeile für Smartphones', async (width, height) => {
    await resize(width, height)
    expect($('.sap-phonebar')).not.toBeNull()
    expect($('.sap-menubar')).toBeNull()
  })

it.each([[700, 900], [768, 1024], [1280, 800]])('%i × %i behält Menü- und Symbolleiste', async (width, height) => {
  await resize(width, height)
  expect($('.sap-phonebar')).toBeNull()
  expect($('.sap-toolbar')).not.toBeNull()
  expect($('.sap-easyaccess')).not.toBeNull()
})

it('Drehen und Aufklappen wechselt das Layout, ohne Eingaben zu verlieren', async () => {
  await act(async () => { await useTransactionStore.getState().startTransaction('ME21N') })
  const field = $('.sap-fields-grid input')
  const command = $('#command-field')
  await resize(1024, 768)
  expect($('.sap-menubar')).not.toBeNull()
  await resize(390, 844)
  expect($('.sap-fields-grid input')).toBe(field)
  expect($('#command-field')).toBe(command)
})

it('Easy Access öffnet sich auf Wunsch und schließt sich nach der Auswahl', async () => {
  expect($('.sap-easyaccess')).toBeNull()
  await click(byLabel('Easy Access'))
  expect(byLabel('Easy Access').getAttribute('aria-expanded')).toBe('true')
  await click($('[data-node$="/MM.PUR.010"]')!)
  expect($('.sap-easyaccess')).toBeNull()
  expect($('.sap-screen-title')!.textContent).toContain('Bestellungen')
  // Die Bildschirmtastatur soll sich nicht ungefragt öffnen
  expect(document.activeElement?.closest('.sap-screen-scroll')).toBeNull()
})

it('das Menü nennt jeden Eintrag einmal und führt ihn aus', async () => {
  await click(byLabel('Menü'))
  const labels = [...document.querySelectorAll('.sap-modal .sap-list-row')].map((b) => b.textContent)
  expect(labels).toContain('Drucken')
  expect(new Set(labels).size).toBe(labels.length)
  await click([...document.querySelectorAll('.sap-modal .sap-list-row')].find((b) => b.textContent === 'Optionen')!)
  expect($('.sap-modal')!.textContent).toContain('Schriftgröße')
})

it('ein Tippen öffnet die Zeile, ein einzelner Mausklick nicht', async () => {
  await act(async () => { await useTransactionStore.getState().startTransaction('ME21N') })
  const cell = document.querySelectorAll('.sap-table tbody td')[1]
  await pointer(cell, 'mouse')
  await click(cell)
  expect(inputs()).toEqual([])
  await pointer(cell, 'touch')
  await click(cell)
  expect(inputs()).toEqual([['PICK', 1]])
})

it('viewport.ts und phone.css verwenden dieselben Bedingungen', () => {
  const css = readFileSync('src/renderer/styles/phone.css', 'utf8')
  for (const query of [PHONE, COARSE, TOUCH]) expect(css).toContain(`@media ${query} {`)
})
