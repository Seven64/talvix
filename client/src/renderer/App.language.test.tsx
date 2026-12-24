// Umschalten der Sprache: Shell sofort, Masken über den Server, Eingaben bleiben erhalten.
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ScreenModel } from '@shared/types'
import App from './App'
import { useAuthStore } from './stores/authStore'
import { useTransactionStore } from './stores/transactionStore'
import { useUiStore } from './stores/uiStore'

const request = vi.hoisted(() => vi.fn())
vi.mock('@/services/websocket', () => ({
  getWebSocketService: () => ({ request, notify: () => {}, onEvent: () => () => {}, onError: () => () => {}, onConnect: () => () => {} }),
}))

let root: Root
let host: HTMLDivElement
const fetchMock = vi.fn()
const setLanguage = vi.fn()

const screenIn = (lang: string, over: Partial<ScreenModel> = {}): ScreenModel => {
  const say = (de: string, en: string) => (lang === 'de' ? de : en)
  return {
    screen_id: 'DOC',
    title: say('Bestellung', 'Purchase order'),
    fields: [
      { name: 'partner', label: say('Lieferant', 'Vendor'), type: 'CHAR', value: '' },
      { name: 'state', label: 'Status', type: 'CHAR', value: say('Offen', 'Open'), readonly: true },
    ],
    table_controls: [{
      name: 'items', title: say('Positionen', 'Items'), editable: true,
      columns: [
        { field: 'text', header: say('Menge', 'Quantity'), type: 'DEC', editable: true, decimals: 3 },
        { field: 'state', header: 'Status', type: 'CHAR' },
      ],
      rows: [['1', say('Offen', 'Open')], ['2', say('Geliefert', 'Delivered')]],
    }],
    gui_status: { functions: [{ code: 'SAVE', text: say('Sichern', 'Save'), icon: '', enabled: true }] },
    messages: [{ type: 'E', text: say('Lieferant fehlt', 'Vendor is missing'), field: 'partner' }],
    ...over,
  }
}

const store = () => useTransactionStore.getState()
const text = () => host.textContent!
const $ = <T extends HTMLElement = HTMLInputElement>(sel: string) => host.querySelector<T>(sel)!
const switchTo = (language: 'de' | 'en') => act(async () => { useUiStore.getState().setLanguage(language) })
const type = (el: HTMLInputElement, value: string) => act(async () => {
  Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!.call(el, value)
  el.dispatchEvent(new Event('input', { bubbles: true }))
})

describe('Sprachumschaltung', () => {
  let serverLanguage: string
  beforeEach(async () => {
    vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
    vi.stubGlobal('fetch', fetchMock.mockReset().mockRejectedValue(new TypeError('Failed to fetch')))
    vi.stubGlobal('electronAPI', { setLanguage: setLanguage.mockReset() })
    vi.spyOn(console, 'warn').mockImplementation(() => {})
    localStorage.clear()
    useUiStore.setState({ language: 'de', toasts: [] })
    serverLanguage = 'de'
    let started = 0
    request.mockReset().mockImplementation(async (op: string, payload: { language: string }) => {
      if (op === 'session.language') serverLanguage = payload.language
      if (op === 'txn.start') return { txn_id: `t${++started}`, screen: screenIn(serverLanguage) }
      if (op === 'screen.render') return screenIn(serverLanguage)
      if (op === 'txn.catalog') {
        const say = (de: string, en: string) => (serverLanguage === 'de' ? de : en)
        return { familiar: true, items: [{ code: 'ME21N', alias: 'MM.PUR.010', title: say('Bestellung anlegen', 'Create purchase order'), group: say('Einkauf', 'Purchasing') }] }
      }
      return {}
    })
    store().clearTransaction()
    useAuthStore.setState({ isAuthenticated: true, demoMode: false, token: 'tok', restoreSession: vi.fn() } as never)
    host = document.createElement('div')
    document.body.append(host)
    root = createRoot(host)
    await act(async () => root.render(<App />))
  })
  afterEach(async () => {
    await act(async () => root.unmount())
    host.remove()
    useUiStore.setState({ language: 'de', toasts: [] })
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('übersetzt Shell, Easy Access, lokale Meldungen und Toasts sofort', async () => {
    act(() => {
      store().showMessage({ key: 'noDebug' }, 'W')
      useUiStore.getState().toast({ key: 'waitForAction' }, 'W')
    })
    expect(text()).toContain('Transaktion finden')
    expect(text()).toContain('Debug-Modus ist')
    await switchTo('en')
    for (const english of ['Find a transaction', 'Purchasing', 'Create purchase order', 'Log Off', 'Debug mode is not enabled', 'Please wait']) {
      expect(text()).toContain(english)
    }
    expect(text()).not.toMatch(/Bestellung|Abmelden|Favoriten|Debug-Modus|Bitte|[äöüß]/)
    expect($('#command-field').placeholder).toBe('Action code, e.g. ME21N or /oVA01')
    expect(document.documentElement.lang).toBe('en')
    expect(setLanguage).toHaveBeenLastCalledWith('en')
    await switchTo('de')
    expect(text()).toContain('Transaktion finden')
    expect(document.documentElement.lang).toBe('de')
  })

  it('übersetzt Anmeldung samt Fehlermeldung und lässt Eingaben stehen', async () => {
    await act(async () => useAuthStore.setState({ isAuthenticated: false, token: null }))
    await type($('#logon-user'), 'Benutzer')
    await type($('#logon-password'), 'x')
    await act(async () => { $<HTMLFormElement>('form').requestSubmit() })
    expect($('[role=alert]').textContent).toContain('Server nicht erreichbar')
    expect(fetchMock.mock.lastCall![1].headers).toMatchObject({ 'Accept-Language': 'de' })
    const select = $<HTMLSelectElement>('#logon-language')
    await act(async () => { select.value = 'en'; select.dispatchEvent(new Event('change', { bubbles: true })) })
    expect($('[role=alert]').textContent).toContain('Server unreachable')
    expect($('h1').textContent).toBe('Logon')
    expect($('#logon-user').value).toBe('Benutzer')
  })

  it('die Palette bietet den Wechsel in beiden Sprachen an', async () => {
    await switchTo('en')
    await act(async () => { window.dispatchEvent(new KeyboardEvent('keydown', { key: 'k', ctrlKey: true })) })
    await type($('.sap-palette input'), 'sprache')
    const item = $<HTMLButtonElement>('.sap-palette-item')
    expect(item.textContent).toContain('Language: Deutsch')
    await act(async () => item.click())
    expect(useUiStore.getState().language).toBe('de')
  })

  it('beschriftet offene Masken neu, ohne ungesendete Eingaben oder den Fokus zu verlieren', async () => {
    await act(async () => { await store().startTransaction('ME21N') })
    await act(async () => { await store().startTransaction('ME22N') })
    await type($('#fld-partner'), 'Mein Lieferant')
    await type($('#cell-items-1-0'), '7,5')
    act(() => store().updateTable('items', (rows) => [...rows.slice(1), ['3', '']])) // Zeile 1 entfernt, neue angehängt
    $('#command-field').focus()
    await switchTo('en')
    expect(request.mock.calls.filter(([op]) => op !== 'txn.catalog').slice(2)).toEqual([
      ['session.language', { language: 'en' }], ['screen.render', { txn_id: 't1' }], ['screen.render', { txn_id: 't2' }],
    ])
    expect(store()).toMatchObject({
      txnId: 't2',
      fieldValues: { partner: 'Mein Lieferant', state: 'Open' },
      tableControlData: { items: [['7,5', 'Delivered'], ['3', '']] },
      dirtyScreens: ['DOC'],
    })
    expect($('#fld-partner').value).toBe('Mein Lieferant')
    expect(document.activeElement).toBe($('#command-field'))
    for (const english of ['Purchase order', 'Vendor', 'Items', 'Quantity', 'Vendor is missing']) expect(text()).toContain(english)
    act(() => store().switchTab('t1'))
    expect(store()).toMatchObject({ screen: { title: 'Purchase order' }, fieldValues: { partner: '', state: 'Open' } })
  })

  it('ohne Verbindung oder bei beendeter Transaktion bleibt die Maske mit Eingaben stehen', async () => {
    await act(async () => { await store().startTransaction('ME21N') })
    await type($('#fld-partner'), '4711')
    request.mockRejectedValue(new Error('TXN_NOT_ACTIVE'))
    await switchTo('en')
    expect($('#fld-partner').value).toBe('4711')
    expect(store()).toMatchObject({ txnId: 't1', error: null, isLoading: false })
    expect(text()).toContain('Log Off')
  })
})
