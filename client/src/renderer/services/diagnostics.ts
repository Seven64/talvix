// Sammelt das Diagnosepaket und speichert es auf Wunsch. Es wird nie versendet.
import { DIAGNOSTICS_FILE, cleanDiagnostics, formatDiagnostics, type Diagnostics } from '@shared/diagnostics'
import { downloadFile } from '../components/grid/gridExport'
import { sessionApiBase, useAuthStore } from '../stores/authStore'
import { useOptionsStore } from '../stores/optionsStore'
import { useUiStore } from '../stores/uiStore'
import { getWebSocketService } from './websocket'

const HEALTH_TIMEOUT_MS = 5000
const HEALTH_TRIES = 3

/** Antwortzeiten von /healthz, ohne Anmeldung und ohne Cookies */
async function measureHealth(base: string): Promise<{ healthStatus: number | null; healthMs: number[] }> {
  const healthMs: number[] = []
  let healthStatus: number | null = null
  try {
    const { origin, pathname } = new URL(base)
    for (let i = 0; i < HEALTH_TRIES; i++) {
      const start = performance.now()
      const response = await fetch(`${origin}${pathname.replace(/\/+$/, '')}/healthz`, {
        cache: 'no-store', credentials: 'omit', signal: AbortSignal.timeout(HEALTH_TIMEOUT_MS),
      })
      healthMs.push(Math.round(performance.now() - start))
      healthStatus = response.status
    }
  } catch {
    // Nicht erreichbar: Genau das zeigen die fehlenden Werte.
  }
  return { healthStatus, healthMs }
}

function connection(): string {
  if (useAuthStore.getState().demoMode) return 'demo'
  try {
    return getWebSocketService().connected ? 'connected' : 'disconnected'
  } catch {
    return 'disconnected'
  }
}

export async function collectDiagnostics(): Promise<Diagnostics> {
  const { theme, accent, language, fieldHistory, autoLockMinutes, log } = useUiStore.getState()
  const { textSize, startView, scripting, scriptingAllowed } = useOptionsStore.getState()
  const address = sessionApiBase()
  const [app, health] = await Promise.all([
    window.talvixDiagnostics?.system().catch(() => null) ?? { platform: 'browser' },
    measureHealth(address),
  ])
  return cleanDiagnostics({
    created: new Date().toISOString(),
    app,
    server: { address, connection: connection(), scriptingAllowed, ...health },
    settings: { theme, accent, language, textSize, startView, fieldHistory, autoLockMinutes, scripting },
    errors: log.filter((e) => 'EWAX'.includes(e.type))
      .map((e) => ({ time: e.time, type: e.type, code: e.code ?? (typeof e.text === 'object' ? e.text.key : undefined) })),
  })
}

export async function saveDiagnostics(data: Diagnostics): Promise<'saved' | 'canceled' | 'failed'> {
  if (window.talvixDiagnostics) return window.talvixDiagnostics.save(data).catch(() => 'failed' as const)
  downloadFile(DIAGNOSTICS_FILE, formatDiagnostics(cleanDiagnostics(data)), 'application/json')
  return 'saved'
}
