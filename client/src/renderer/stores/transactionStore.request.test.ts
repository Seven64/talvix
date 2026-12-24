// transactionStore: Anfragen an den Server inkl. Fehler- und Navigationspfade.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { useTransactionStore } from './transactionStore'

const request = vi.hoisted(() => vi.fn())
const notify = vi.hoisted(() => vi.fn())
vi.mock('@/services/websocket', () => ({ getWebSocketService: vi.fn(() => ({ request, notify })) }))

const screen = (id: string, value = '') => ({
  screen_id: id,
  title: id,
  fields: [{ name: 'LIFNR', label: 'Lieferant', type: 'CHAR', value }],
  table_controls: [],
  gui_status: { functions: [] },
  messages: [{ type: 'S', text: id }],
})
const store = () => useTransactionStore.getState()
const open = async (id: string, first: unknown) => {
  request.mockResolvedValueOnce({ txn_id: id, screen: first })
  await store().startTransaction(id.toUpperCase())
}

describe('transactionStore Anfragen', () => {
  beforeEach(() => {
    request.mockReset()
    notify.mockReset()
    store().clearTransaction()
    useTransactionStore.setState({ isLoading: false })
  })

  it('startet eine Transaktion und verwirft alte Feldwerte', async () => {
    useTransactionStore.setState({ fieldValues: { ALT: 'x' } })
    request.mockResolvedValue({ txn_id: 't1', screen: screen('S1') })
    await store().startTransaction('MM.PUR.001')
    expect(request).toHaveBeenCalledWith('txn.start', { action_code: 'MM.PUR.001', params: undefined })
    expect(store()).toMatchObject({ txnId: 't1', actionCode: 'MM.PUR.001', fieldValues: {}, isLoading: false })
    expect(store().messages).toHaveLength(1)
  })

  it('zeigt den Fehler beim Start (z. B. Sperrkonflikt) und bleibt ohne Transaktion', async () => {
    request.mockRejectedValue(new Error('Transaktion bereits gesperrt'))
    await expect(store().startTransaction('MM.PUR.001')).rejects.toThrow('gesperrt')
    expect(store()).toMatchObject({ txnId: null, error: 'Transaktion bereits gesperrt', isLoading: false })
  })

  it('sendInput ohne Transaktion wird abgelehnt, ohne zu senden', async () => {
    await expect(store().sendInput('SAVE')).rejects.toThrow('Keine aktive Transaktion')
    expect(request).not.toHaveBeenCalled()
  })

  it('sendInput übernimmt die Serverwerte und trägt nichts aus der alten Maske weiter', async () => {
    useTransactionStore.setState({ txnId: 't1', fieldValues: { LIFNR: '100', MENGE: 5 } })
    request.mockResolvedValue({ screen: screen('S2', '0000000100') })
    await store().sendInput('ENTER')
    expect(request.mock.calls[0][1]).toMatchObject({ field_values: { LIFNR: '100', MENGE: 5 } })
    expect(store().fieldValues).toEqual({ LIFNR: '0000000100' })
    expect(store()).toMatchObject({ isLoading: false, screen: { screen_id: 'S2' } })
  })

  it('sendInput behält bei Fehlern Transaktion und Maske', async () => {
    useTransactionStore.setState({ txnId: 't1', screen: screen('S1') as never })
    request.mockRejectedValue(new Error('Request timeout: screen.input'))
    await expect(store().sendInput('SAVE')).rejects.toThrow('timeout')
    expect(store()).toMatchObject({ txnId: 't1', isLoading: false, error: 'Request timeout: screen.input', screen: { screen_id: 'S1' } })
  })

  it('Navigation "back" schließt die Transaktion und beendet den Ladezustand', async () => {
    useTransactionStore.setState({ txnId: 't1', screen: screen('S1') as never })
    request.mockResolvedValue({ screen: screen('previous.screen'), navigate: { action: 'back' } })
    await store().sendInput('BACK')
    expect(store().txnId).toBeNull()
    expect(store().screen).toBeNull()
    expect(store().isLoading).toBe(false)
    expect(notify).not.toHaveBeenCalled() // der Server hat sie selbst beendet
  })

  it('lokales Schließen beendet die Transaktion am Server (Sperre frei)', () => {
    useTransactionStore.setState({ txnId: 't1' })
    store().navigate({ action: 'close' })
    expect(notify).toHaveBeenCalledWith('txn.end', { txn_id: 't1' })
    expect(store().txnId).toBeNull()
  })

  it('verspätete Antwort landet im Snapshot ihres Tabs statt in der Maske eines anderen', async () => {
    await open('t2', screen('ANDERER'))
    await open('t1', screen('S1'))
    let answer!: (v: unknown) => void
    request.mockReturnValue(new Promise((r) => { answer = r }))
    const p = store().sendInput('ENTER')
    store().switchTab('t2')
    expect(store().isLoading).toBe(false)
    answer({ screen: screen('S1b') })
    await p
    expect(store()).toMatchObject({ txnId: 't2', isLoading: false, screen: { screen_id: 'ANDERER' } })
    store().switchTab('t1')
    expect(store()).toMatchObject({ txnId: 't1', isLoading: false, screen: { screen_id: 'S1b' } })
  })

  it('verspäteter Fehler und verspätetes Ende treffen nur den eigenen Tab', async () => {
    await open('t2', screen('ANDERER'))
    await open('t1', screen('S1'))
    let fail!: (e: Error) => void
    request.mockReturnValue(new Promise((_, r) => { fail = r }))
    const p = store().sendInput('SAVE')
    store().switchTab('t2')
    fail(new Error('Verbindung unterbrochen'))
    await expect(p).rejects.toThrow('unterbrochen')
    expect(store()).toMatchObject({ txnId: 't2', error: null })
    store().switchTab('t1')
    expect(store()).toMatchObject({ error: 'Verbindung unterbrochen', isLoading: false })

    let answer!: (v: unknown) => void
    request.mockReturnValue(new Promise((r) => { answer = r }))
    const q = store().sendInput('BACK')
    store().switchTab('t2')
    answer({ screen: screen('previous.screen'), navigate: { action: 'back' } })
    await q
    expect(store().txnId).toBe('t2')
    expect(store().tabs.map((tab) => tab.id)).toEqual(['t2'])
  })

  it('sendet während einer laufenden Anfrage keine zweite Aktion und nimmt keine Eingaben an', async () => {
    await open('t1', screen('S1', 'alt'))
    request.mockClear()
    request.mockReturnValue(new Promise(() => {}))
    void store().sendInput('SAVE')
    await store().sendInput('SAVE')
    store().setFieldValue('LIFNR', 'neu')
    expect(request).toHaveBeenCalledTimes(1)
    expect(store().fieldValues.LIFNR).toBe('alt')
  })

  it('Antworten aus einer beendeten Sitzung verfallen', async () => {
    let answer!: (v: unknown) => void
    request.mockReturnValue(new Promise((r) => { answer = r }))
    const p = store().startTransaction('SU01')
    store().clearTransaction()
    answer({ txn_id: 't1', screen: screen('S1') })
    await p
    expect(store()).toMatchObject({ txnId: null, screen: null, tabs: [], isStarting: false })
  })

  describe('geheime Felder', () => {
    const secret = { ...screen('SU01.5'), fields: [{ name: 'password', label: 'Passwort', type: 'CHAR', secret: true, value: '' }] }

    it('stehen nie in einem Snapshot', async () => {
      await open('t2', screen('ANDERER'))
      await open('t1', secret)
      store().setFieldValue('password', 'geheim')
      store().switchTab('t2')
      expect(JSON.stringify(store())).not.toContain('geheim')
    })

    it('werden gesendet und nach Antwort wie Fehler geleert', async () => {
      await open('t1', secret)
      for (const reply of [() => request.mockResolvedValue({ screen: secret }), () => request.mockRejectedValue(new Error('x'))]) {
        store().setFieldValue('password', 'geheim')
        reply()
        await store().sendInput('SAVE').catch(() => {})
        expect(request.mock.lastCall![1]).toMatchObject({ field_values: { password: 'geheim' } })
        expect(JSON.stringify(store())).not.toContain('geheim')
      }
    })
  })

  describe('ungesicherte Eingaben', () => {
    const doc = (id: string, save: boolean, messages: Array<{ type: string; text: string }> = []) => ({
      ...screen(id), messages, gui_status: { functions: save ? [{ code: 'SAVE', text: 'Sichern', icon: '', enabled: true }] : [] },
    })
    const step = async (ok: string, next: unknown) => {
      request.mockResolvedValue({ screen: next })
      await store().sendInput(ok)
      return store().dirtyScreens
    }

    it('bleiben bei Prüfung, Fehler und Rückfrage offen und enden erst mit der Erfolgsmeldung', async () => {
      await open('t1', doc('DOC', true))
      store().setFieldValue('LIFNR', '1')
      expect(await step('ENTER', doc('DOC', true))).toEqual(['DOC'])
      expect(await step('SAVE', doc('DOC', true, [{ type: 'E', text: 'Pflicht' }]))).toEqual(['DOC'])
      expect(await step('SAVE', doc('DOC', true, [{ type: 'W', text: 'Preise prüfen' }]))).toEqual(['DOC'])
      expect(await step('SAVE', doc('DOC', true, [{ type: 'S', text: 'gesichert' }]))).toEqual([])
    })

    it('eines Belegs überstehen das Sichern einer Zwischenmaske', async () => {
      await open('t1', doc('DOC', true))
      store().setFieldValue('LIFNR', '1')
      await step('PARTNER', doc('PARTNER', true))
      store().setFieldValue('LIFNR', 'x')
      expect(await step('SAVE', doc('DOC', true, [{ type: 'S', text: 'angelegt' }]))).toEqual(['DOC'])
    })

    it('gibt es nach einer Such- oder Einstiegsmaske nicht', async () => {
      await open('t1', doc('ENTRY', false))
      store().setFieldValue('LIFNR', '1')
      expect(await step('ENTER', doc('DOC', true))).toEqual([])
    })
  })
})
