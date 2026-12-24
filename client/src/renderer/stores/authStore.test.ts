// Auth store tests
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { useAuthStore } from './authStore'

// Mock WebSocket service
vi.mock('@/services/websocket', () => ({
  getWebSocketService: vi.fn(() => ({
    connect: vi.fn().mockResolvedValue(undefined),
    setToken: vi.fn(),
    onEvent: vi.fn().mockReturnValue(() => {}),
  })),
}))

describe('authStore', () => {
  beforeEach(() => {
    // Reset store state before each test
    useAuthStore.setState({
      token: null,
      sessionId: null,
      userId: null,
      tenantId: null,
      expiresAt: null,
      isAuthenticated: false,
      isLoading: false,
      error: null,
    })
    localStorage.clear()
  })

  it('should have correct initial state', () => {
    const state = useAuthStore.getState()
    expect(state.token).toBeNull()
    expect(state.sessionId).toBeNull()
    expect(state.userId).toBeNull()
    expect(state.tenantId).toBeNull()
    expect(state.isAuthenticated).toBe(false)
    expect(state.isLoading).toBe(false)
    expect(state.error).toBeNull()
  })

  it('should have login, logout, restoreSession, clearError actions', () => {
    const state = useAuthStore.getState()
    expect(typeof state.login).toBe('function')
    expect(typeof state.logout).toBe('function')
    expect(typeof state.restoreSession).toBe('function')
    expect(typeof state.clearError).toBe('function')
  })

  it('should clear error when clearError is called', () => {
    useAuthStore.setState({ error: 'Some error' })
    useAuthStore.getState().clearError()
    expect(useAuthStore.getState().error).toBeNull()
  })
})