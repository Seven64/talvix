// Dateien von Transaktionen: Upload für Felder vom Typ FILE, Download aus der Maske.
import type { FileRef } from '@shared/types'
import { sessionApiBase, useAuthStore } from '../stores/authStore'
import { apiFetch, responseError } from './http'

const auth = () => ({ Authorization: `Bearer ${useAuthStore.getState().token ?? ''}` })

export async function uploadFile(code: string, file: File): Promise<FileRef> {
  const query = new URLSearchParams({ code, name: file.name })
  const res = await apiFetch(`${sessionApiBase()}/api/v1/files?${query}`, {
    method: 'POST', headers: { ...auth(), 'Content-Type': 'application/octet-stream' }, body: file,
  })
  if (!res.ok) throw await responseError(res, 'errUpload')
  return await res.json() as FileRef
}

export async function downloadFile(file: FileRef): Promise<void> {
  const res = await apiFetch(`${sessionApiBase()}/api/v1/files/${encodeURIComponent(file.id)}`, { headers: auth() })
  if (!res.ok) throw await responseError(res, 'errDownload')
  const url = URL.createObjectURL(await res.blob())
  const a = document.createElement('a')
  a.href = url
  a.download = file.name
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
}
