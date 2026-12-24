// WebSocket connection service for TALVIX protocol
import type { Operations } from '@shared/types'
import { OperationChannels } from '@shared/types'
import { UiError } from '../i18n'
import { useOptionsStore } from '../stores/optionsStore'
import { useUiStore } from '../stores/uiStore'
import { ServerError } from './http'

type OperationKey = keyof Operations
type RequestPayload<Op extends OperationKey> = Operations[Op] extends { request: infer R } ? R : never
type ResponsePayload<Op extends OperationKey> = Operations[Op] extends { response: infer R } ? R : never
type EventPayload<Op extends OperationKey> = Operations[Op] extends { event: infer R } ? R : never

type EventHandler<Op extends OperationKey> = (payload: EventPayload<Op>) => void
type ErrorHandler = (error: WSError) => void

interface PendingRequest<Op extends OperationKey> {
  resolve: (value: ResponsePayload<Op>) => void
  reject: (error: Error) => void
  timeout: ReturnType<typeof setTimeout>
}

interface WSMessage {
  op: string
  req_id?: string
  channel?: string
  payload?: unknown
  error?: WSError
  event?: boolean
}

interface WSError {
  code: string
  message: string
  details?: unknown
}

export class WebSocketService {
  private ws: WebSocket | null = null
  private url: string
  private _token: string | null = null
  private reconnectAttempts = 0
  private quickReconnects = 5 // danach melden und im längsten Abstand weiter versuchen
  private reconnectDelay = 1000
  private requestId = 0
  private pendingRequests = new Map<string, PendingRequest<OperationKey>>()
  private eventHandlers = new Map<string, Set<EventHandler<any>>>()
  private errorHandlers = new Set<ErrorHandler>()
  private connectHandlers = new Set<() => void>()
  private connecting: Promise<void> | null = null
  private reconnectTimer: ReturnType<typeof setTimeout> | undefined
  private shouldReconnect = false
  private authResolve: (() => void) | null = null
  private authReject: ((err: Error) => void) | null = null

  constructor(url: string, _tenant?: string) {
    this.url = url
  }

  // Anderes Zielsystem: alte Verbindung trennen, Event-Handler bleiben erhalten.
  setUrl(url: string) {
    if (url === this.url) return
    this.disconnect()
    this.url = url
  }

  setToken(token: string) {
    this._token = token
  }

  // Bestehende Verbindung trennen und mit ( ggf. neuem) Token wieder verbinden.
  async reconnect(): Promise<void> {
    this.disconnect()
    return this.connect()
  }

  connect(): Promise<void> {
    // Während des Aufbaus teilen sich alle Aufrufer dasselbe Promise — so
    // endet auch der zweite Aufruf, wenn die Verbindung scheitert.
    if (this.connecting) return this.connecting
    if (this.ws?.readyState === WebSocket.OPEN) return Promise.resolve()

    this.clearReconnectTimer()
    this.shouldReconnect = true

    let ws: WebSocket
    try {
      // Das Token wird NICHT in der URL transportiert (Log-Leak), sondern
      // als erste Nachricht (auth.login) direkt nach dem Upgrade gesendet.
      ws = new WebSocket(this.url)
    } catch (error) {
      return Promise.reject(error instanceof Error ? error : new Error(String(error)))
    }
    ws.binaryType = 'arraybuffer'
    this.ws = ws

    const attempt = new Promise<void>((resolve, reject) => {
      let timer: ReturnType<typeof setTimeout> | undefined
      const settle = () => {
        clearTimeout(timer)
        this.connecting = null
        this.authResolve = null
        this.authReject = null
      }
      this.authResolve = () => {
        settle()
        this.reconnectAttempts = 0
        resolve()
      }
      this.authReject = (err) => {
        settle()
        reject(err)
      }

      // Ereignisse einer bereits ersetzten Verbindung (this.ws !== ws) werden
      // ignoriert: onclose trifft im Browser erst nach dem neuen connect() ein.
      ws.onopen = () => {
        if (this.ws !== ws) return
        if (!this._token) {
          this.authResolve?.()
          return
        }
        ws.send(JSON.stringify({
          op: 'auth.login',
          req_id: 'auth-1',
          channel: 'dialog',
          payload: { token: this._token, language: useUiStore.getState().language },
        }))
        timer = setTimeout(() => {
          if (this.ws !== ws) return
          this.authReject?.(new UiError('errAuthTimeout'))
          ws.close()
        }, 10000)
      }

      ws.onclose = () => {
        if (this.ws === ws) this.connectionLost()
      }

      ws.onerror = (error) => {
        if (this.ws !== ws) return
        console.error('[WS] Error:', error)
        if (ws.readyState !== WebSocket.OPEN) {
          this.authReject?.(new UiError('errServerUnreachable'))
        }
      }

      ws.onmessage = (event) => {
        if (this.ws === ws) this.handleMessage(event.data)
      }
    })
    this.connecting = attempt
    return attempt
  }

  private connectionLost() {
    this.ws = null
    this.authReject?.(new UiError('errAuthClosed'))
    this.rejectPending('errConnectionLost')
    this.handleReconnect()
  }

  private clearReconnectTimer() {
    clearTimeout(this.reconnectTimer)
    this.reconnectTimer = undefined
  }

  private rejectPending(reason: ConstructorParameters<typeof UiError>[0]) {
    this.pendingRequests.forEach(({ reject, timeout }) => {
      clearTimeout(timeout)
      reject(new UiError(reason))
    })
    this.pendingRequests.clear()
  }

  private handleReconnect() {
    if (!this.shouldReconnect) return
    if (this.reconnectAttempts === this.quickReconnects) {
      this.errorHandlers.forEach(handler => handler({ code: 'RECONNECT_FAILED', message: 'Server unreachable, still trying' }))
    }

    this.reconnectAttempts++
    const delay = this.reconnectDelay * Math.pow(2, Math.min(this.reconnectAttempts, this.quickReconnects) - 1)
    // Scheitert der Versuch, plant onclose den nächsten — hier nur abfangen.
    this.reconnectTimer = setTimeout(() => { this.connect().catch(() => {}) }, delay)
  }

  private handleMessage(data: string | ArrayBuffer) {
    let message: WSMessage
    try {
      const text = typeof data === 'string' ? data : new TextDecoder().decode(data)
      const parsed: unknown = JSON.parse(text)
      if (typeof parsed !== 'object' || parsed === null) return
      message = parsed as WSMessage
    } catch (error) {
      console.error('[WS] Failed to parse message:', error)
      return
    }

    // Authentication handshake (first server message after auth.login)
    if (message.op === 'auth.ok') {
      useOptionsStore.getState().setScriptingAllowed((message.payload as { scripting?: unknown } | undefined)?.scripting === true)
      this.authResolve?.()
      // Sofort, damit nichts vor der Fortsetzung offener Transaktionen beim Server ankommt.
      this.connectHandlers.forEach(handler => handler())
      return
    }
    if (message.op === 'error' && message.req_id === 'auth-1') {
      // Abgelehntes Token: weitere Versuche mit demselben Token sind zwecklos.
      if (message.error?.code?.startsWith('AUTHN')) {
        this.shouldReconnect = false
        this.errorHandlers.forEach(handler => handler({ code: 'SESSION_REJECTED', message: message.error!.message }))
      }
      this.authReject?.(message.error?.message ? new Error(message.error.message) : new UiError('errLogin'))
      return
    }

    // Handle response to pending request
    if (message.op === 'response' && message.req_id) {
      const pending = this.pendingRequests.get(message.req_id)
      if (pending) {
        clearTimeout(pending.timeout)
        this.pendingRequests.delete(message.req_id)
        pending.resolve(message.payload as ResponsePayload<OperationKey>)
      }
      return
    }

    // Handle error response
    if (message.op === 'error' && message.req_id) {
      const pending = this.pendingRequests.get(message.req_id)
      if (pending) {
        clearTimeout(pending.timeout)
        this.pendingRequests.delete(message.req_id)
        pending.reject(message.error?.message ? new ServerError(message.error.code, message.error.message) : new UiError('errUnknown'))
      }
      if (message.error) {
        this.errorHandlers.forEach(handler => handler(message.error!))
      }
      return
    }

    // Handle server-initiated events
    if (message.event && message.op) {
      const handlers = this.eventHandlers.get(message.op)
      if (handlers) {
        handlers.forEach(handler => handler(message.payload))
      }
    }
  }

  // Send a request and wait for response
  async request<Op extends OperationKey>(
    op: Op,
    payload: RequestPayload<Op>,
    timeoutMs = 30000
  ): Promise<ResponsePayload<Op>> {
    const ws = this.ws
    if (!ws || ws.readyState !== WebSocket.OPEN) {
      throw new UiError('errNotConnected')
    }

    const id = `${Date.now()}-${++this.requestId}`
    const envelope: WSMessage = {
      op,
      req_id: id,
      channel: OperationChannels[op],
      payload,
    }

    return new Promise((resolve, reject) => {
      const timeout = setTimeout(() => {
        this.pendingRequests.delete(id)
        reject(new UiError('errTimeout'))
        // Der Server antwortet innerhalb dieser Frist immer: Die Verbindung ist tot,
        // auch wenn der Browser es noch nicht gemerkt hat.
        if (this.ws === ws) {
          ws.close()
          this.connectionLost()
        }
      }, timeoutMs)

      this.pendingRequests.set(id, { resolve: resolve as any, reject, timeout })

      ws.send(JSON.stringify(envelope))
    })
  }

  // Send a notification (no response expected); false: not sent
  notify<Op extends OperationKey>(op: Op, payload: RequestPayload<Op>): boolean {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) {
      return false
    }

    const envelope: WSMessage = {
      op,
      req_id: `${Date.now()}-${++this.requestId}`,
      channel: OperationChannels[op],
      payload,
    }

    this.ws.send(JSON.stringify(envelope))
    return true
  }

  // Subscribe to server events
  onEvent<Op extends OperationKey>(op: Op, handler: EventHandler<Op>): () => void {
    if (!this.eventHandlers.has(op)) {
      this.eventHandlers.set(op, new Set())
    }
    this.eventHandlers.get(op)!.add(handler as any)
    return () => this.offEvent(op, handler)
  }

  offEvent<Op extends OperationKey>(op: Op, handler: EventHandler<Op>) {
    this.eventHandlers.get(op)?.delete(handler as any)
  }

  onError(handler: ErrorHandler): () => void {
    this.errorHandlers.add(handler)
    return () => this.errorHandlers.delete(handler)
  }

  /** Nach jeder erfolgreichen Anmeldung am WebSocket, auch beim Wiederverbinden. */
  onConnect(handler: () => void): () => void {
    this.connectHandlers.add(handler)
    return () => this.connectHandlers.delete(handler)
  }

  disconnect() {
    useOptionsStore.getState().setScriptingAllowed(false)
    this.shouldReconnect = false
    this.clearReconnectTimer()
    this.reconnectAttempts = 0
    this.rejectPending('errConnectionClosed')
    const ws = this.ws
    this.ws = null
    ws?.close(1000, 'Client disconnect')
    this.authReject?.(new UiError('errAuthClosed'))
  }

  get connected(): boolean {
    return this.ws?.readyState === WebSocket.OPEN
  }
}

// Singleton instance
let wsInstance: WebSocketService | null = null

export function getWebSocketService(url?: string, tenant?: string): WebSocketService {
  // Nur die URL ist Pflicht: Der Tenant wird im Konstruktor (noch) nicht
  // verwendet — eine Bedingung auf `tenant` hat dazu geführt, dass Aufrufer
  // mit leerem Tenant (authStore) nie eine Instanz erzeugen konnten.
  if (!wsInstance && url) {
    wsInstance = new WebSocketService(url, tenant)
  } else if (wsInstance && url) {
    wsInstance.setUrl(url)
  }
  if (!wsInstance) {
    throw new UiError('errNotConnected')
  }
  return wsInstance
}

export function resetWebSocketService() {
  wsInstance?.disconnect()
  wsInstance = null
}