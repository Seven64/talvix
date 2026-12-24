// Verbindungslogik des WebSocketService: Anmeldung, Reconnect, Timeouts,
// defekte Nachrichten. Ohne Netzwerk — FakeWebSocket ersetzt den Browser-Socket.
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { WebSocketService } from './websocket'
import { useUiStore } from '../stores/uiStore'

class FakeWebSocket {
  static readonly CONNECTING = 0
  static readonly OPEN = 1
  static readonly CLOSING = 2
  static readonly CLOSED = 3
  static instances: FakeWebSocket[] = []

  readyState = FakeWebSocket.CONNECTING
  binaryType = ''
  sent: Array<Record<string, unknown>> = []
  onopen: (() => void) | null = null
  onclose: (() => void) | null = null
  onerror: ((e: unknown) => void) | null = null
  onmessage: ((e: { data: unknown }) => void) | null = null

  constructor(public url: string) {
    FakeWebSocket.instances.push(this)
  }
  send(data: string) {
    this.sent.push(JSON.parse(data))
  }
  // Wie im Browser: close() leitet nur ein, onclose folgt später (serverClose).
  close() {
    this.readyState = FakeWebSocket.CLOSING
  }
  open() {
    this.readyState = FakeWebSocket.OPEN
    this.onopen?.()
  }
  receive(msg: unknown) {
    this.onmessage?.({ data: typeof msg === 'string' ? msg : JSON.stringify(msg) })
  }
  serverClose() {
    this.readyState = FakeWebSocket.CLOSED
    this.onclose?.()
  }
}

const sockets = () => FakeWebSocket.instances
const last = () => sockets()[sockets().length - 1]

async function connected(): Promise<WebSocketService> {
  const svc = new WebSocketService('ws://test/ws')
  svc.setToken('tok')
  const p = svc.connect()
  last().open()
  last().receive({ op: 'auth.ok', req_id: 'auth-1' })
  await p
  return svc
}

describe('WebSocketService Verbindung', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    FakeWebSocket.instances = []
    vi.stubGlobal('WebSocket', FakeWebSocket)
    vi.spyOn(console, 'error').mockImplementation(() => {})
    vi.spyOn(console, 'warn').mockImplementation(() => {})
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  describe('Anmeldung', () => {
    it('sendet das Token als erste Nachricht und nie in der URL', async () => {
      await connected()
      expect(last().url).toBe('ws://test/ws')
      expect(last().sent[0]).toMatchObject({ op: 'auth.login', payload: { token: 'tok', language: 'de' } })
    })

    it('ist erst nach auth.ok verbunden', async () => {
      const svc = new WebSocketService('ws://test/ws')
      svc.setToken('tok')
      let done = false
      const p = svc.connect().then(() => { done = true })
      last().open()
      await vi.advanceTimersByTimeAsync(100)
      expect(done).toBe(false)
      last().receive({ op: 'auth.ok' })
      await p
      expect(done).toBe(true)
    })

    it('lehnt bei Serverfehler mit dessen Meldung ab', async () => {
      const svc = new WebSocketService('ws://test/ws')
      svc.setToken('alt')
      const p = svc.connect()
      last().open()
      last().receive({ op: 'error', req_id: 'auth-1', error: { code: 'AUTHN_INVALID_TOKEN', message: 'Token ungültig' } })
      await expect(p).rejects.toThrow('Token ungültig')
    })

    it('bricht nach 10 s ohne Antwort ab', async () => {
      const svc = new WebSocketService('ws://test/ws')
      svc.setToken('tok')
      const p = expect(svc.connect()).rejects.toThrow('nicht rechtzeitig bestätigt')
      last().open()
      await vi.advanceTimersByTimeAsync(10_000)
      await p
      expect(last().readyState).toBe(FakeWebSocket.CLOSING)
    })

    it('lehnt ab, wenn die Verbindung während der Anmeldung schließt', async () => {
      const svc = new WebSocketService('ws://test/ws')
      svc.setToken('tok')
      const p = svc.connect()
      last().open()
      svc.disconnect()
      last().serverClose()
      await expect(p).rejects.toThrow('während der Anmeldung getrennt')
    })

    it('wartender zweiter connect()-Aufruf endet, wenn die Verbindung scheitert', async () => {
      const svc = new WebSocketService('ws://test/ws')
      svc.setToken('tok')
      const first = svc.connect().catch(() => 'abgelehnt')
      let second = 'offen'
      svc.connect().then(() => { second = 'verbunden' }, () => { second = 'abgelehnt' })
      svc.disconnect() // keine automatischen Neuversuche
      last().serverClose()
      expect(await first).toBe('abgelehnt')
      await vi.advanceTimersByTimeAsync(60_000)
      expect(second).toBe('abgelehnt')
    })
  })

  describe('Reconnect', () => {
    it('verbindet nach Abbruch mit exponentieller Wartezeit, meldet sich nach 5 Versuchen einmal und versucht es weiter', async () => {
      const svc = await connected()
      const onError = vi.fn()
      svc.onError(onError)
      // Spion beobachtet die Promises der Neuversuche (sonst unhandled rejection).
      vi.spyOn(svc, 'connect')
      last().serverClose()
      for (const delay of [1000, 2000, 4000, 8000, 16000]) {
        const before = sockets().length
        await vi.advanceTimersByTimeAsync(delay - 1)
        expect(sockets().length).toBe(before)
        await vi.advanceTimersByTimeAsync(1)
        expect(sockets().length).toBe(before + 1)
        last().serverClose()
      }
      expect(onError).toHaveBeenCalledWith(expect.objectContaining({ code: 'RECONNECT_FAILED' }))
      for (let i = 0; i < 3; i++) {
        await vi.advanceTimersByTimeAsync(16_000)
        expect(sockets().length).toBe(7 + i)
        last().serverClose()
      }
      expect(onError).toHaveBeenCalledTimes(1)
    })

    it('meldet sich neu an und setzt den Zähler nach Erfolg zurück', async () => {
      const svc = await connected()
      for (let i = 0; i < 7; i++) { // mehr als maxReconnectAttempts
        last().serverClose()
        await vi.advanceTimersByTimeAsync(1000)
        last().open()
        expect(last().sent[0]).toMatchObject({ op: 'auth.login', payload: { token: 'tok' } })
        last().receive({ op: 'auth.ok' })
        expect(svc.connected).toBe(true)
      }
      expect(sockets().length).toBe(8)
    })

    it('nennt beim Neuverbinden die inzwischen gewählte Sprache', async () => {
      await connected()
      last().serverClose()
      useUiStore.getState().setLanguage('en')
      await vi.advanceTimersByTimeAsync(1000)
      last().open()
      expect(last().sent[0]).toMatchObject({ op: 'auth.login', payload: { token: 'tok', language: 'en' } })
      useUiStore.getState().setLanguage('de')
    })

    it('verbindet nach abgelehntem Token nicht endlos neu und meldet es', async () => {
      const svc = await connected()
      const onError = vi.fn()
      svc.onError(onError)
      last().serverClose()
      await vi.advanceTimersByTimeAsync(1000)
      last().open()
      last().receive({ op: 'error', req_id: 'auth-1', error: { code: 'AUTHN_INVALID_TOKEN', message: 'abgelaufen' } })
      last().serverClose()
      await vi.advanceTimersByTimeAsync(60_000)
      expect(sockets().length).toBe(2)
      expect(onError).toHaveBeenCalledWith({ code: 'SESSION_REJECTED', message: 'abgelaufen' })
    })

    it('setUrl trennt die alte Verbindung und nutzt die neue Adresse', async () => {
      const svc = await connected()
      const old = last()
      svc.setUrl('wss://neu/ws')
      expect(old.readyState).toBe(FakeWebSocket.CLOSING)
      svc.connect().catch(() => {})
      expect(last().url).toBe('wss://neu/ws')
    })

    it('ruft onConnect nach jeder Anmeldung, bevor etwas anderes gesendet werden kann', async () => {
      const svc = await connected()
      const onConnect = vi.fn(() => { void svc.request('txn.resume', { txn_ids: ['t'] }).catch(() => {}) })
      const off = svc.onConnect(onConnect)
      last().serverClose()
      await vi.advanceTimersByTimeAsync(1000)
      last().open()
      expect(onConnect).not.toHaveBeenCalled()
      last().receive({ op: 'auth.ok' })
      expect(last().sent.map((m) => m.op)).toEqual(['auth.login', 'txn.resume'])
      off()
    })

    it('verwirft eine Verbindung, auf der eine Anfrage ohne Antwort bleibt', async () => {
      const svc = await connected()
      const p = expect(svc.request('txn.start', { action_code: 'A' })).rejects.toThrow('nicht rechtzeitig')
      await vi.advanceTimersByTimeAsync(30_000)
      await p
      expect(svc.connected).toBe(false)
      await vi.advanceTimersByTimeAsync(1000)
      expect(sockets().length).toBe(2)
    })

    it('verbindet nach disconnect() nicht neu', async () => {
      const svc = await connected()
      svc.disconnect()
      last().serverClose()
      await vi.advanceTimersByTimeAsync(60_000)
      expect(sockets().length).toBe(1)
      expect(svc.connected).toBe(false)
    })

    it('behandelt Fehler eines automatischen Neuversuchs (keine unhandled rejection)', async () => {
      const svc = await connected()
      const attempt = Promise.reject(new Error('Server weg'))
      attempt.catch(() => {}) // hält den Testlauf selbst sauber
      const then = vi.spyOn(attempt, 'then')
      // Kein vi.spyOn auf connect: der Spion hängt selbst einen
      // Rejection-Handler an und würde den Test fälschlich bestehen lassen.
      let calls = 0
      svc.connect = () => { calls++; return attempt }
      last().serverClose()
      await vi.advanceTimersByTimeAsync(1000)
      expect(calls).toBe(1)
      const handlesRejection = then.mock.calls.some(([, onRejected]) => typeof onRejected === 'function')
      expect(handlesRejection).toBe(true)
    })

    it('spätes close der alten Verbindung stört reconnect() nicht', async () => {
      const svc = await connected()
      const old = last()
      const result = svc.reconnect().then(() => 'verbunden', (e: Error) => e.message)
      expect(sockets().length).toBe(2)
      old.serverClose() // trifft im Browser erst nach dem neuen connect() ein
      last().open()
      last().receive({ op: 'auth.ok' })
      expect(await result).toBe('verbunden')
      await vi.advanceTimersByTimeAsync(60_000)
      expect(sockets().length).toBe(2)
    })
  })

  describe('Anfragen', () => {
    it('ordnet Antworten der req_id zu, auch in vertauschter Reihenfolge', async () => {
      const svc = await connected()
      const a = svc.request('txn.start', { action_code: 'A' })
      const b = svc.request('txn.start', { action_code: 'B' })
      const [, reqA, reqB] = last().sent
      expect(reqA.req_id).not.toBe(reqB.req_id)
      last().receive({ op: 'response', req_id: reqB.req_id, payload: { txn_id: 'b' } })
      last().receive({ op: 'response', req_id: reqA.req_id, payload: { txn_id: 'a' } })
      expect(await a).toEqual({ txn_id: 'a' })
      expect(await b).toEqual({ txn_id: 'b' })
    })

    it('läuft in den Timeout und ignoriert die verspätete Antwort', async () => {
      const svc = await connected()
      const p = expect(svc.request('txn.start', { action_code: 'A' }, 500)).rejects.toThrow('nicht rechtzeitig geantwortet')
      await vi.advanceTimersByTimeAsync(500)
      await p
      expect(() => last().receive({ op: 'response', req_id: last().sent[1].req_id, payload: {} })).not.toThrow()
    })

    it('lehnt bei Fehlerantwort ab und informiert onError', async () => {
      const svc = await connected()
      const onError = vi.fn()
      const off = svc.onError(onError)
      const p = svc.request('txn.start', { action_code: 'A' })
      const error = { code: 'LOCK_CONFLICT', message: 'gesperrt' }
      last().receive({ op: 'error', req_id: last().sent[1].req_id, error })
      await expect(p).rejects.toMatchObject({ code: 'LOCK_CONFLICT', message: 'gesperrt' })
      expect(onError).toHaveBeenCalledWith(error)
      off()
      last().receive({ op: 'error', req_id: 'x', error })
      expect(onError).toHaveBeenCalledTimes(1)
    })

    it('lehnt offene Anfragen bei disconnect() sofort ab', async () => {
      const svc = await connected()
      const p = svc.request('txn.start', { action_code: 'A' })
      svc.disconnect()
      await expect(p).rejects.toThrow('Verbindung zum Server getrennt')
    })

    it('lehnt offene Anfragen bei Verbindungsabbruch sofort ab', async () => {
      const svc = await connected()
      const p = svc.request('txn.start', { action_code: 'A' })
      last().serverClose()
      await expect(p).rejects.toThrow('unterbrochen')
    })

    it('lehnt ohne Verbindung sofort ab', async () => {
      const svc = new WebSocketService('ws://test/ws')
      await expect(svc.request('txn.start', { action_code: 'A' })).rejects.toThrow('Keine Verbindung')
      expect(() => svc.notify('txn.start', { action_code: 'A' })).not.toThrow()
    })
  })

  describe('Defekte Nachrichten', () => {
    it.each(['{kaputt', '', 'null', '42', '[]', '{}'])('ignoriert %j und bleibt benutzbar', async (raw) => {
      const svc = await connected()
      expect(() => last().receive(raw)).not.toThrow()
      const p = svc.request('txn.start', { action_code: 'A' })
      last().receive({ op: 'response', req_id: last().sent[1].req_id, payload: { ok: true } })
      expect(await p).toEqual({ ok: true })
    })

    it('verteilt Server-Events nur an angemeldete Handler', async () => {
      const svc = await connected()
      const handler = vi.fn()
      const off = svc.onEvent('msg.show', handler)
      const payload = { message: { type: 'I', text: 'Hallo' } }
      last().receive({ op: 'msg.show', event: true, payload })
      last().receive({ op: 'screen.delta', event: true, payload: {} })
      off()
      last().receive({ op: 'msg.show', event: true, payload })
      expect(handler).toHaveBeenCalledTimes(1)
      expect(handler).toHaveBeenCalledWith(payload)
    })
  })
})
