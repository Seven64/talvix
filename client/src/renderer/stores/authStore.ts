// Auth store for managing authentication state
import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import type { AuthLoginResponse, AuthLoginRequest } from '@shared/types'
import { getWebSocketService } from '@/services/websocket'
import { getMockWebSocketService } from '@/services/websocket.mock'
import { apiFetch, responseError } from '@/services/http'
import { UiError, errorText, type UiText } from '../i18n'
import { useSystemsStore } from './systemsStore'

interface AuthState {
  token: string | null
  sessionId: string | null
  userId: string | null
  username: string | null
  tenantName: string | null
  tenantId: string | null
  expiresAt: string | null
  isAuthenticated: boolean
  isLoading: boolean
  error: UiText | null
  demoMode: boolean
  mfaChallenge: string | null
  // System, an dem die Sitzung angemeldet ist. Das Token darf nur dorthin,
  // auch wenn inzwischen ein anderes System ausgewählt wurde.
  serverUrl: string | null

  login: (credentials: AuthLoginRequest) => Promise<void>
  verifyMfa: (code: string) => Promise<void>
  verifyPassword: (password: string) => Promise<void>
  changePassword: (current: string, next: string) => Promise<void>
  logout: () => Promise<void>
  restoreSession: () => Promise<boolean>
  clearError: () => void
  setDemoMode: (enabled: boolean) => void
}

// Basis-URL aus der gewählten Verbindung (SAP-Logon-System) oder Env-Fallback.
function apiBase(): string {
  const sel = useSystemsStore.getState().selected()
  if (sel?.url) return sel.url.replace(/\/$/, '')
  return import.meta.env.VITE_API_BASE || 'http://localhost:8080'
}
function wsUrl(base: string): string {
  const envWs = import.meta.env.VITE_WS_BASE
  if (envWs && !useSystemsStore.getState().selected()) return `${envWs}/ws`
  return `${base.replace(/^http/, 'ws')}/ws`
}
// Demo-Modus ist explizit opt-in (VITE_DEMO_MODE=true). Kein Auto-Demo im
// Development-Modus: sonst läuft jede lokale Nicht-Demo-Nutzung gegen den
// Mock statt gegen den echten Server.
const DEMO_MODE = import.meta.env.VITE_DEMO_MODE === 'true'

export const useAuthStore = create<AuthState>()(
  persist(
    (set, get) => ({
      token: null,
      sessionId: null,
      userId: null,
      username: null,
      tenantName: null,
      tenantId: null,
      expiresAt: null,
      isAuthenticated: false,
      isLoading: false,
      error: null,
      demoMode: DEMO_MODE,
      mfaChallenge: null,
      serverUrl: null,

      clearError: () => set({ error: null }),

      setDemoMode: (enabled: boolean) => set({ demoMode: enabled }),

      login: async (credentials: AuthLoginRequest) => {
        set({ isLoading: true, error: null })
        
        const isDemo = get().demoMode
        const base = apiBase()

        try {
          let data: AuthLoginResponse
          
          if (isDemo) {
            // Demo mode: simulate successful login
            await new Promise(resolve => setTimeout(resolve, 500))
            data = {
              token: 'demo-token-' + Date.now(),
              session_id: '33333333-3333-3333-3333-333333333333',
              user_id: '22222222-2222-2222-2222-222222222222',
              tenant_id: '11111111-1111-1111-1111-111111111111',
              expires_at: new Date(Date.now() + 8 * 60 * 60 * 1000).toISOString(),
            }
            
            // Initialize Mock WebSocket connection
            const ws = getMockWebSocketService(wsUrl(base), credentials.tenant)
            await ws.connect()
          } else {
            // Call REST API for login
            const response = await apiFetch(`${base}/api/v1/auth/login`, {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify(credentials),
            })

            if (!response.ok) {
              throw await responseError(response, 'errLogin')
            }

            data = await response.json()

            // TOTP-2FA aktiv: keine Session, sondern Challenge (Code-Feld in der UI)
            if (data.mfa_required) {
              set({
                mfaChallenge: data.challenge ?? null,
                username: credentials.username,
                tenantName: credentials.tenant,
                serverUrl: base,
                isLoading: false,
              })
              return
            }

            // Initialize WebSocket connection (reconnect schließt eine Alt-Verbindung)
            const ws = getWebSocketService(wsUrl(base), credentials.tenant)
            ws.setToken(data.token)
            await ws.reconnect()
          }
          
          set({
            token: data.token,
            sessionId: data.session_id,
            userId: data.user_id,
            username: credentials.username,
            tenantName: credentials.tenant,
            tenantId: data.tenant_id,
            expiresAt: data.expires_at,
            serverUrl: base,
            isAuthenticated: true,
            isLoading: false,
            error: null,
          })
        } catch (error) {
          set({
            isLoading: false,
            error: errorText(error, 'errLogin'),
          })
          throw error
        }
      },

      verifyMfa: async (code: string) => {
        const challenge = get().mfaChallenge
        if (!challenge) throw new UiError('errNoChallenge')
        const base = sessionApiBase()
        set({ isLoading: true, error: null })
        try {
          const response = await apiFetch(`${base}/api/v1/auth/mfa/verify`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ challenge, code }),
          })
          if (!response.ok) {
            throw await responseError(response, 'errCode')
          }
          const data: AuthLoginResponse = await response.json()
          const ws = getWebSocketService(wsUrl(base), get().tenantName ?? '')
          ws.setToken(data.token)
          await ws.reconnect()
          set({
            token: data.token,
            sessionId: data.session_id,
            userId: data.user_id,
            tenantId: data.tenant_id,
            expiresAt: data.expires_at,
            isAuthenticated: true,
            isLoading: false,
            mfaChallenge: null,
            error: null,
          })
        } catch (error) {
          set({ isLoading: false })
          throw error
        }
      },

      // Bildschirmsperre aufheben: prüft nur das Passwort. Die laufende Sitzung
      // samt WebSocket (und damit offenen Transaktionen) bleibt bestehen.
      verifyPassword: async (password: string) => {
        const { demoMode, tenantName, username } = get()
        if (demoMode) return
        const base = sessionApiBase()
        const response = await apiFetch(`${base}/api/v1/auth/login`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ tenant: tenantName ?? '', username: username ?? '', password }),
        })
        if (!response.ok) throw await responseError(response, 'errUnlock')
        const data: AuthLoginResponse = await response.json()
        if (data.token) {
          // Die nur zur Prüfung erzeugte Sitzung gleich wieder beenden.
          await apiFetch(`${base}/api/v1/auth/logout`, {
            method: 'POST',
            headers: { Authorization: `Bearer ${data.token}` },
          }).catch(() => {})
        }
      },

      changePassword: async (current: string, next: string) => {
        const { token, tenantName, username, serverUrl } = get()
        const response = await apiFetch(`${sessionApiBase()}/api/v1/auth/password`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${token}` },
          body: JSON.stringify({ current_password: current, new_password: next }),
        })
        if (!response.ok) throw await responseError(response, 'errPasswordChange')
        // Ein in der Desktop-App gespeichertes Passwort mitziehen, sonst scheitert die nächste Anmeldung.
        const system = useSystemsStore.getState().systems.find((s) => s.url.replace(/\/$/, '') === serverUrl)
        if (!window.talvixSecrets || !system) return
        const key = credentialKey(system.id, tenantName ?? '', username ?? '')
        try {
          if (await window.talvixSecrets.load(key)) await window.talvixSecrets.save(key, next)
        } catch { /* optional */ }
      },

      logout: async () => {
        const { token, demoMode } = get()
        if (token && !demoMode) {
          try {
            await apiFetch(`${sessionApiBase()}/api/v1/auth/logout`, {
              signal: AbortSignal.timeout(5000), // Abmelden darf nicht am Server hängen
              method: 'POST',
              headers: { 
                'Content-Type': 'application/json',
                'Authorization': `Bearer ${token}`,
              },
            })
          } catch (error) {
            console.warn('Logout API call failed:', error)
          }
        }

        try {
          if (demoMode) {
            getMockWebSocketService().disconnect()
          } else {
            getWebSocketService().disconnect()
          }
        } catch {
          // Kein WS-Service initialisiert (z. B. Login vorher fehlgeschlagen) — Logout trotzdem fortsetzen
        }
        set({
          token: null,
          sessionId: null,
          userId: null,
          username: null,
          tenantName: null,
          tenantId: null,
          expiresAt: null,
          isAuthenticated: false,
          error: null,
          mfaChallenge: null,
          serverUrl: null,
        })
      },

      restoreSession: async () => {
        const { token, demoMode } = get()
        if (!token) return false
        const base = sessionApiBase()

        try {
          if (demoMode) {
            // Demo mode: simulate session restore
            const ws = getMockWebSocketService(wsUrl(base), 'DEMO')
            await ws.connect()
            return true
          }

          // Dienst zuerst anlegen, damit er bei einem Netzfehler selbst weiter verbindet
          const ws = getWebSocketService(wsUrl(base), get().tenantId ?? '')
          ws.setToken(token)
          const connected = ws.reconnect().then(() => true, () => false)

          const response = await apiFetch(`${base}/api/v1/auth/verify`, {
            headers: { 'Authorization': `Bearer ${token}` },
          })

          // Nur eine echte Ablehnung beendet die Sitzung, nicht ein 5xx.
          if (response.status === 401 || response.status === 403) {
            void get().logout()
            return false
          }

          return response.ok && await connected
        } catch (error) {
          // Server nicht erreichbar: Sitzung behalten, sie kann noch gültig sein.
          console.warn('Session restore failed:', error)
          return false
        }
      },
    }),
    {
      name: 'talvix-auth',
      partialize: (state) => ({
        token: state.token,
        sessionId: state.sessionId,
        userId: state.userId,
        username: state.username,
        tenantName: state.tenantName,
        tenantId: state.tenantId,
        expiresAt: state.expiresAt,
        serverUrl: state.serverUrl,
        isAuthenticated: state.isAuthenticated,
      }),
    }
  )
)

// Schlüssel des gespeicherten Passworts (nur Desktop-App)
export const credentialKey = (systemId: string, tenant: string, user: string) =>
  `conn:${systemId}|${tenant.trim().toUpperCase()}|${user.trim()}`

// Basis-URL der laufenden Sitzung (vor der Anmeldung: das gewählte System).
export function sessionApiBase(): string {
  return useAuthStore.getState().serverUrl ?? apiBase()
}
