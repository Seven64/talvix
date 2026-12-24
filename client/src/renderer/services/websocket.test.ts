// Regressionstests für die Singleton-Factories:
// getWebSocketService(url, '') muss eine Instanz erzeugen (authStore übergibt
// historisch einen leeren Tenant) — sonst schlägt jeder Real-Login fehl.
import { describe, it, expect, beforeEach } from 'vitest'
import { getWebSocketService, resetWebSocketService } from './websocket'
import { getMockWebSocketService, resetMockWebSocketService } from './websocket.mock'

describe('WebSocketService factory', () => {
  beforeEach(() => {
    resetWebSocketService()
    resetMockWebSocketService()
  })

  it('throws when called without url before initialization', () => {
    expect(() => getWebSocketService()).toThrow('Keine Verbindung zum Server')
  })

  it('initializes with url and empty tenant (regression)', () => {
    const ws = getWebSocketService('ws://localhost:8080/ws', '')
    expect(ws).toBeDefined()
    // Bare call afterwards returns the same singleton
    expect(getWebSocketService()).toBe(ws)
  })

  it('mock factory initializes with url only', () => {
    const mock = getMockWebSocketService('ws://localhost:8080/ws')
    expect(mock).toBeDefined()
    expect(getMockWebSocketService()).toBe(mock)
  })
})
