// authStore: Login, MFA, Logout und Session-Wiederherstellung inkl. Fehlerpfade.
// fetch und WebSocket-Service sind ersetzt — kein Netzwerkzugriff.
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { useAuthStore } from './authStore'
import { useSystemsStore } from './systemsStore'

const ws = vi.hoisted(() => ({
  setToken: vi.fn(),
  reconnect: vi.fn(),
  disconnect: vi.fn(),
}))
// Bewusst keine vi.fn-Factory: resetAllMocks würde sie sonst leeren.
vi.mock('@/services/websocket', () => ({ getWebSocketService: () => ws }))

const fetchMock = vi.fn()
const reply = (status: number, body: unknown) => ({
  ok: status < 400,
  status,
  json: () => Promise.resolve(body),
})
const session = {
  token: 'tok', session_id: 's', user_id: 'u', tenant_id: 't', expires_at: '2030-01-01T00:00:00Z',
}
const credentials = { tenant: 'DEMO', username: 'admin', password: 'geheim' }

const expectLoggedOut = () =>
  expect(useAuthStore.getState()).toMatchObject({
    token: null, sessionId: null, userId: null, tenantId: null, isAuthenticated: false,
  })

describe('authStore Session', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.resetAllMocks()
    ws.reconnect.mockResolvedValue(undefined)
    vi.stubGlobal('fetch', fetchMock)
    vi.spyOn(console, 'warn').mockImplementation(() => {})
    useAuthStore.setState({
      token: null, sessionId: null, userId: null, username: null, tenantName: null, tenantId: null,
      expiresAt: null, isAuthenticated: false, isLoading: false, error: null, demoMode: false, mfaChallenge: null, serverUrl: null,
    })
  })
  afterEach(() => vi.unstubAllGlobals())

  it('meldet an, übergibt das Token dem WebSocket und speichert kein Passwort', async () => {
    fetchMock.mockResolvedValue(reply(200, session))
    await useAuthStore.getState().login(credentials)
    expect(useAuthStore.getState()).toMatchObject({ token: 'tok', isAuthenticated: true, isLoading: false, tenantName: 'DEMO' })
    expect(ws.setToken).toHaveBeenCalledWith('tok')
    expect(localStorage.getItem('talvix-auth')).not.toContain('geheim')
  })

  it('zeigt die Servermeldung bei falschen Zugangsdaten', async () => {
    fetchMock.mockResolvedValue(reply(401, { message: 'ungültige Zugangsdaten' }))
    await expect(useAuthStore.getState().login(credentials)).rejects.toThrow('ungültige Zugangsdaten')
    expect(useAuthStore.getState()).toMatchObject({ error: 'ungültige Zugangsdaten', isLoading: false })
    expectLoggedOut()
  })

  it('macht aus „Failed to fetch" einen verständlichen, übersetzbaren Text', async () => {
    fetchMock.mockRejectedValue(new TypeError('Failed to fetch'))
    await expect(useAuthStore.getState().login(credentials)).rejects.toThrow('Server nicht erreichbar')
    expect(useAuthStore.getState().error).toEqual({ key: 'errServerUnreachable', params: undefined })
  })

  it('bleibt abgemeldet, wenn nach dem Login der WebSocket scheitert', async () => {
    fetchMock.mockResolvedValue(reply(200, session))
    ws.reconnect.mockRejectedValue(new Error('WebSocket connection failed'))
    await expect(useAuthStore.getState().login(credentials)).rejects.toThrow('WebSocket connection failed')
    expect(useAuthStore.getState().isLoading).toBe(false)
    expectLoggedOut()
  })

  it('MFA: Challenge statt Session, danach Anmeldung per Code', async () => {
    fetchMock.mockResolvedValueOnce(reply(200, { mfa_required: true, challenge: 'ch' }))
    await useAuthStore.getState().login(credentials)
    expect(useAuthStore.getState().mfaChallenge).toBe('ch')
    expect(ws.reconnect).not.toHaveBeenCalled()
    expectLoggedOut()

    fetchMock.mockResolvedValueOnce(reply(401, { message: 'ungültiger Code' }))
    await expect(useAuthStore.getState().verifyMfa('000000')).rejects.toThrow('ungültiger Code')
    expect(useAuthStore.getState()).toMatchObject({ mfaChallenge: 'ch', isLoading: false, isAuthenticated: false })

    fetchMock.mockResolvedValueOnce(reply(200, session))
    await useAuthStore.getState().verifyMfa('123456')
    expect(useAuthStore.getState()).toMatchObject({ token: 'tok', mfaChallenge: null, isAuthenticated: true })
  })

  it('verifyMfa ohne Challenge schlägt fehl', async () => {
    await expect(useAuthStore.getState().verifyMfa('123456')).rejects.toThrow('Keine aktive MFA-Challenge')
    expect(fetchMock).not.toHaveBeenCalled()
  })

  it('Logout räumt lokal auf, auch wenn der Server nicht erreichbar ist', async () => {
    useAuthStore.setState({ token: 'tok', isAuthenticated: true })
    fetchMock.mockRejectedValue(new Error('offline'))
    await useAuthStore.getState().logout()
    expect(ws.disconnect).toHaveBeenCalled()
    expectLoggedOut()
    expect(localStorage.getItem('talvix-auth')).not.toContain('"tok"')
  })

  it('sendet das Token nur an das System der Sitzung, auch nach Systemwechsel', async () => {
    fetchMock.mockResolvedValue(reply(200, session))
    await useAuthStore.getState().login(credentials)
    const other = useSystemsStore.getState().addSystem({
      name: 'Fremd', description: '', url: 'https://fremd.example', tenant: 'X', env: 'DEV', folder: '', favorite: false,
    })
    useSystemsStore.getState().select(other.id)
    fetchMock.mockClear()
    await useAuthStore.getState().logout()
    expect(fetchMock.mock.calls.map(([url]) => url)).toEqual(['http://localhost:8080/api/v1/auth/logout'])
    useSystemsStore.getState().removeSystem(other.id)
  })

  it('verifyPassword behält Sitzung und Verbindung und beendet die Prüfsitzung', async () => {
    useAuthStore.setState({ token: 'tok', tenantName: 'DEMO', username: 'admin', isAuthenticated: true })
    fetchMock.mockResolvedValue(reply(200, { ...session, token: 'pruef' }))
    await useAuthStore.getState().verifyPassword('geheim')
    expect(useAuthStore.getState().token).toBe('tok')
    expect(ws.reconnect).not.toHaveBeenCalled()
    expect(fetchMock.mock.calls[1]).toEqual([
      expect.stringContaining('/auth/logout'), expect.objectContaining({ headers: { Authorization: 'Bearer pruef', 'Accept-Language': 'de' } }),
    ])

    fetchMock.mockResolvedValue(reply(401, { message: 'falsch' }))
    await expect(useAuthStore.getState().verifyPassword('x')).rejects.toThrow('falsch')
  })

  describe('restoreSession', () => {
    beforeEach(() => useAuthStore.setState({ token: 'tok', userId: 'u', tenantId: 't', isAuthenticated: true }))

    it('liefert false ohne Token, ohne Netzwerkzugriff', async () => {
      useAuthStore.setState({ token: null })
      expect(await useAuthStore.getState().restoreSession()).toBe(false)
      expect(fetchMock).not.toHaveBeenCalled()
    })

    it('stellt eine gültige Session wieder her', async () => {
      fetchMock.mockResolvedValue(reply(200, { valid: true }))
      expect(await useAuthStore.getState().restoreSession()).toBe(true)
      expect(ws.setToken).toHaveBeenCalledWith('tok')
      expect(useAuthStore.getState().isAuthenticated).toBe(true)
    })

    it('meldet ab, wenn der Server das Token ablehnt', async () => {
      fetchMock.mockResolvedValue(reply(401, {}))
      expect(await useAuthStore.getState().restoreSession()).toBe(false)
      await vi.waitFor(expectLoggedOut)
    })

    it.each([
      ['Netzfehler', () => fetchMock.mockRejectedValue(new TypeError('Failed to fetch'))],
      ['Serverfehler 503', () => fetchMock.mockResolvedValue(reply(503, {}))],
    ])('behält die Sitzung bei %s', async (_name, arrange) => {
      arrange()
      expect(await useAuthStore.getState().restoreSession()).toBe(false)
      expect(useAuthStore.getState()).toMatchObject({ token: 'tok', isAuthenticated: true })
    })

    it('meldet ab, wenn die WebSocket-Anmeldung scheitert', async () => {
      ws.reconnect.mockRejectedValue(new Error('Token ungültig'))
      fetchMock.mockResolvedValue(reply(401, {}))
      expect(await useAuthStore.getState().restoreSession()).toBe(false)
      await vi.waitFor(expectLoggedOut)
    })
  })
})
