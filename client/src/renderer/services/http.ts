// fetch mit Sprache der Oberfläche und verständlichen Netzwerkfehlern.
import { UiError } from '../i18n'
import { useUiStore } from '../stores/uiStore'

/** Vom Server gemeldeter Fehler mit seinem Code (Vertrag, siehe docs/PROTOCOL.md). */
export class ServerError extends Error {
  constructor(readonly code: string, message: string) {
    super(message)
  }
}

export async function apiFetch(url: string, init: RequestInit & { headers?: Record<string, string> } = {}): Promise<Response> {
  try {
    return await fetch(url, { ...init, headers: { ...init.headers, 'Accept-Language': useUiStore.getState().language } })
  } catch (err) {
    // Der Browser meldet hier nur „Failed to fetch" oder einen Abbruch durch das Zeitlimit.
    console.warn('Request failed:', url, err)
    throw new UiError(err instanceof DOMException ? 'errTimeout' : 'errServerUnreachable')
  }
}

/** Fehler aus einer abgelehnten Antwort: Text des Servers, sonst der eigene. */
export async function responseError(response: Response, fallback: ConstructorParameters<typeof UiError>[0]): Promise<Error> {
  const body = await response.json().catch(() => null) as { message?: string } | null
  return body?.message ? new Error(body.message) : new UiError(fallback)
}
