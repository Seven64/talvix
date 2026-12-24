// Diagnosepaket: Geheimnisse, die an allen Quellen untergeschoben werden, gelangen nicht in die Datei.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { cleanDiagnostics, formatDiagnostics, serverAddress } from '@shared/diagnostics'
import { useAuthStore } from '../stores/authStore'
import { useOptionsStore } from '../stores/optionsStore'
import { useTransactionStore } from '../stores/transactionStore'
import { useUiStore } from '../stores/uiStore'
import { collectDiagnostics, saveDiagnostics } from './diagnostics'

const SECRET = 'GEHEIM4711'
const PATH = `C:\\Users\\${SECRET}\\AppData`

vi.mock('./websocket', () => ({ getWebSocketService: () => ({ connected: true, url: 'ws://GEHEIM4711' }) }))

const values = (v: unknown): unknown[] => (typeof v === 'object' && v !== null ? Object.values(v).flatMap(values) : [v])

describe('Diagnosepaket', () => {
  const fetchMock = vi.fn()

  beforeEach(() => {
    localStorage.clear()
    fetchMock.mockReset().mockResolvedValue({ status: 200, statusText: SECRET, headers: new Headers({ 'x-token': SECRET }), text: async () => SECRET })
    vi.stubGlobal('fetch', fetchMock)
    useAuthStore.setState({
      isAuthenticated: true, demoMode: false, token: SECRET, sessionId: SECRET, userId: SECRET, username: SECRET, tenantName: SECRET, tenantId: SECRET,
      mfaChallenge: SECRET, error: SECRET, serverUrl: `https://${SECRET}:${SECRET}@erp.example.com:8443/?token=${SECRET}#${SECRET}`,
    })
    useTransactionStore.setState({ txnId: SECRET, actionCode: SECRET, fieldValues: { password: SECRET }, error: SECRET })
    useUiStore.setState({ theme: SECRET as never, accent: SECRET as never, language: 'de', autoLockMinutes: SECRET as never, fieldHistory: SECRET as never, log: [] })
    useOptionsStore.setState({ textSize: SECRET as never, startView: SECRET as never, scripting: SECRET as never, scriptingAllowed: SECRET as never })
    const { logMessage } = useUiStore.getState()
    logMessage({ type: 'E', text: `Benutzer ${SECRET} fehlt`, code: SECRET, txn: SECRET })
    logMessage({ type: 'E', text: `${PATH} a`, code: `TXN_${SECRET}` })
    logMessage({ type: 'E', text: `Beleg ${SECRET}`, code: 'LOCK_CONFLICT', txn: SECRET })
    logMessage({ type: 'W', text: { key: 'errTimeout', params: { name: SECRET } } })
    logMessage({ type: 'S', text: `Beleg ${SECRET} gebucht` })
    window.talvixDiagnostics = {
      system: async () => ({ version: '0.1.0', electron: '45.8.2', platform: 'win32', osVersion: '10.0.26200', arch: 'x64', userData: PATH, hostname: SECRET, [SECRET]: SECRET }),
      save: vi.fn(async () => 'saved' as const),
    }
  })
  afterEach(() => {
    delete window.talvixDiagnostics
    useAuthStore.setState({ isAuthenticated: false, serverUrl: null, token: null, username: null })
    useTransactionStore.getState().clearTransaction()
    vi.unstubAllGlobals()
  })

  it('enthält die vorgesehenen Angaben und kein untergeschobenes Geheimnis', async () => {
    const data = await collectDiagnostics()
    expect(formatDiagnostics(data)).not.toMatch(new RegExp(SECRET, 'i'))
    expect(data).toMatchObject({
      app: { version: '0.1.0', electron: '45.8.2', platform: 'win32', osVersion: '10.0.26200', arch: 'x64' },
      server: { address: 'https://erp.example.com:8443', connection: 'connected', scriptingAllowed: null, healthStatus: 200 },
      settings: { theme: null, accent: null, language: 'de', textSize: null, autoLockMinutes: null },
    })
    expect(data.server.healthMs).toHaveLength(3)
    expect(data.errors.map((e) => `${e.type} ${e.code}`)).toEqual(['W errTimeout', 'E LOCK_CONFLICT', 'E OTHER', 'E OTHER'])
  })

  it('misst /healthz ohne Zugangsdaten', async () => {
    await collectDiagnostics()
    for (const [url, init] of fetchMock.mock.calls) {
      expect(url).toBe('https://erp.example.com:8443/healthz')
      expect(init).toMatchObject({ credentials: 'omit' })
      expect(init.headers).toBeUndefined()
    }
  })

  it('gelingt auch ohne Server', async () => {
    fetchMock.mockRejectedValue(new Error(SECRET))
    window.talvixDiagnostics!.system = () => Promise.reject(new Error(PATH))
    const data = await collectDiagnostics()
    expect(data.server).toMatchObject({ healthStatus: null, healthMs: [] })
    expect(formatDiagnostics(data)).not.toContain(SECRET)
  })

  // Der Hauptprozess prüft mit derselben Funktion, was der Renderer schickt.
  it('jede Stelle der Struktur weist fremden Text ab', () => {
    const poisoned = (shape: unknown): unknown => (Array.isArray(shape) ? [poisoned({ time: 1, type: 1, code: 1 }), SECRET]
      : typeof shape === 'object' && shape !== null ? { ...Object.fromEntries(Object.entries(shape).map(([key, v]) => [key, poisoned(v)])), [SECRET]: SECRET } : SECRET)
    const clean = cleanDiagnostics(poisoned(cleanDiagnostics(null)))
    expect(values(clean).filter((v) => v !== null)).toEqual(['talvix-diagnostics', 1])
    expect(JSON.stringify(clean)).not.toContain(SECRET)
    const error = { time: '2026-12-24T10:00:00.000Z', type: 'E', code: SECRET, text: SECRET }
    expect(cleanDiagnostics({ errors: Array(50).fill(error) }).errors).toEqual(Array(20).fill({ time: error.time, type: 'E', code: 'OTHER' }))
  })

  it.each([
    ['http://u:p@host:8080/pfad?x=1#y', 'http://host:8080'], ['file:///C:/Users/x', null], ['javascript:alert(1)', null], ['unsinn', null], [7, null],
  ])('Serveradresse %s', (url, expected) => {
    expect(serverAddress(url)).toBe(expected)
  })

  it('speichert in der Desktop-App über den Hauptprozess, im Browser als Download', async () => {
    const data = await collectDiagnostics()
    expect(await saveDiagnostics(data)).toBe('saved')
    expect(window.talvixDiagnostics!.save).toHaveBeenCalledWith(data)
    delete window.talvixDiagnostics
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      expect(this.download).toBe('talvix-diagnose.json')
    })
    URL.createObjectURL = vi.fn(() => 'blob:x')
    expect(await saveDiagnostics(data)).toBe('saved')
    expect(click).toHaveBeenCalledOnce()
  })
})
