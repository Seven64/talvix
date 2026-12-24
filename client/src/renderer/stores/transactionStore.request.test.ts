// transactionStore: Anfragen an den Server inkl. Fehler- und Navigationspfade.
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { useTransactionStore } from './transactionStore'
import { UiError } from '../i18n'
import { ServerError } from '../services/http'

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

  describe('Verbindungsabbruch', () => {
    const doc = (value = '', over = {}) => ({ ...screen('DOC', value), messages: [] as unknown[],
      gui_status: { functions: [{ code: 'SAVE', text: 'Sichern', icon: '', enabled: true }] }, ...over })
    const start = async (id: string, first: unknown, code = 'ME21N') => {
      request.mockResolvedValueOnce({ txn_id: id, screen: first, step: 0 })
      await store().startTransaction(code)
    }
    const loseAnswer = async () => {
      request.mockRejectedValueOnce(new UiError('errConnectionLost'))
      await store().sendInput('SAVE').catch(() => {})
    }
    const resume = (txns: unknown[], missing: string[] = []) => {
      request.mockResolvedValueOnce({ txns, missing })
      return store().resumeTransactions()
    }
    const ops = () => request.mock.calls.map(([op]) => op)

    it('behält Eingaben, wenn der Server denselben Stand hat', async () => {
      await start('t1', doc())
      store().setFieldValue('LIFNR', '1')
      request.mockRejectedValueOnce(new UiError('errNotConnected'))
      await store().sendInput('SAVE').catch(() => {})
      expect(store().pending).toBeNull() // nie gesendet
      store().setFieldValue('LIFNR', '12')
      await resume([{ txn_id: 't1', screen: doc(), step: 0 }])
      expect(store()).toMatchObject({ fieldValues: { LIFNR: '12' }, dirtyScreens: ['DOC'], error: null, lost: false })
      request.mockResolvedValueOnce({ screen: doc(), step: 1 })
      await store().sendInput('SAVE')
      expect(request.mock.lastCall![1]).toMatchObject({ step: 0, field_values: { LIFNR: '12' } })
      expect(store().step).toBe(1)
    })

    it('verlorene Antwort: sperrt bis zur Klärung und wiederholt nie selbst', async () => {
      await start('t1', doc())
      store().setFieldValue('LIFNR', '1')
      request.mockClear()
      await loseAnswer()
      expect(store().pending).toBe('SAVE')
      await expect(store().sendInput('SAVE')).rejects.toThrow('noch offen')
      store().setFieldValue('LIFNR', 'x')
      expect(store().fieldValues.LIFNR).toBe('1')
      await resume([{ txn_id: 't1', screen: doc('', { messages: [{ type: 'S', text: 'angelegt' }] }), step: 1 }])
      expect(ops()).toEqual(['screen.input', 'txn.resume'])
      expect(store()).toMatchObject({ pending: null, step: 1, fieldValues: { LIFNR: '' }, dirtyScreens: [] })
      expect(store().messages.map((m) => m.text)).toEqual(['angelegt', expect.stringContaining('wurde aber ausgeführt')])
    })

    it('nicht angekommene Aktion: Eingaben bleiben, der Benutzer entscheidet', async () => {
      await start('t1', doc())
      store().setFieldValue('LIFNR', '1')
      request.mockClear()
      await loseAnswer()
      await resume([{ txn_id: 't1', screen: doc(), step: 0 }])
      expect(ops()).toEqual(['screen.input', 'txn.resume'])
      expect(store()).toMatchObject({ pending: null, fieldValues: { LIFNR: '1' }, dirtyScreens: ['DOC'] })
      expect(store().messages.at(-1)).toMatchObject({ type: 'W', text: expect.stringContaining('nicht ausgeführt') })
    })

    it('veralteter Stand laut Server: holt ihn, statt zu buchen', async () => {
      await start('t1', doc())
      request.mockRejectedValueOnce(new ServerError('TXN_OUT_OF_SYNC', 'veraltet'))
      request.mockResolvedValueOnce({ txns: [{ txn_id: 't1', screen: doc('9'), step: 1 }], missing: [] })
      await store().sendInput('SAVE').catch(() => {})
      await vi.waitFor(() => expect(store()).toMatchObject({ pending: null, step: 1, fieldValues: { LIFNR: '9' } }))
    })

    it('ohne Verbindung geschlossene Tabs beendet der Server nach dem Wiederverbinden', async () => {
      await start('t1', doc())
      notify.mockReturnValueOnce(false)
      store().closeTab('t1')
      request.mockClear()
      await store().resumeTransactions()
      expect(notify).toHaveBeenCalledTimes(2)
      expect(notify).toHaveBeenLastCalledWith('txn.end', { txn_id: 't1' })
      expect(request).not.toHaveBeenCalled()
    })

    const lose = async (unknown = false) => {
      if (unknown) await loseAnswer()
      await resume([], [store().txnId!])
    }

    it('Neustart des Servers: Eingaben bleiben sichtbar, Senden ist gesperrt, das Ergebnis gilt als unbekannt', async () => {
      await start('t1', doc())
      store().setFieldValue('LIFNR', '1')
      await lose(true)
      expect(store()).toMatchObject({ lost: 'unknown', pending: null, fieldValues: { LIFNR: '1' } })
      request.mockClear()
      await expect(store().sendInput('SAVE')).rejects.toThrow('kennt diese Transaktion nicht mehr')
      expect(request).not.toHaveBeenCalled()
    })

    const entry = { ...screen('ENTRY'), fields: [{ name: 'number', label: 'Nr', type: 'NUMC', value: '' }], messages: [] }
    const order = (note: string) => ({ ...doc(), fields: [
      { name: 'number', label: 'Nr', type: 'CHAR', value: '4711', readonly: true }, { name: 'note', label: 'Notiz', type: 'CHAR', value: note }] })
    const change = async () => {
      await start('t1', entry, 'ME22N')
      request.mockResolvedValueOnce({ screen: order('alt'), step: 1 })
      await store().sendInput('ENTER')
      store().setFieldValue('note', 'meins')
      await lose()
      request.mockClear()
      request.mockResolvedValueOnce({ txn_id: 't2', screen: entry, step: 0 })
    }

    it('öffnet denselben Beleg neu und übernimmt die Eingaben, ohne zu sichern', async () => {
      await change()
      request.mockResolvedValueOnce({ screen: order('alt'), step: 1 })
      await store().reopenTransaction('t1')
      expect(request.mock.calls.map(([op, p]) => [op, p.ok_code])).toEqual([['txn.start', undefined], ['screen.input', 'ENTER']])
      expect(request.mock.calls[1][1].field_values).toEqual({ number: '4711' })
      expect(store()).toMatchObject({ txnId: 't2', fieldValues: { number: '4711', note: 'meins' }, dirtyScreens: ['DOC'] })
      expect(store().tabs.map((tab) => tab.id)).toEqual(['t2'])
    })

    it('überschreibt einen inzwischen geänderten Beleg nicht; der alte Tab bleibt', async () => {
      await change()
      request.mockResolvedValueOnce({ screen: order('von anderen'), step: 1 })
      await store().reopenTransaction('t1')
      expect(store()).toMatchObject({ txnId: 't2', fieldValues: { note: 'von anderen' } })
      expect(store().tabs.find((tab) => tab.id === 't1')).toMatchObject({ lost: 'lost', fieldValues: { note: 'meins' } })
      expect(store().messages.at(-1)?.text).toContain('inzwischen geändert')
    })

    it('stellt auch die Eingaben einer verlassenen Maske wieder her', async () => {
      await start('t1', doc())
      store().setFieldValue('LIFNR', '1')
      request.mockResolvedValueOnce({ screen: { ...screen('PARTNER'), messages: [] }, step: 1 })
      await store().sendInput('PARTNER_NEW')
      await lose()
      await start('unused', doc()).catch(() => {})
      store().closeTab('unused')
      request.mockResolvedValueOnce({ txn_id: 't2', screen: doc(), step: 0 })
      await store().reopenTransaction('t1')
      expect(store()).toMatchObject({ txnId: 't2', fieldValues: { LIFNR: '1' }, dirtyScreens: ['DOC'] })
      expect(store().tabs.map((tab) => tab.id)).toEqual(['t1', 't2'])
    })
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
