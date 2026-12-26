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

async function load(file: FileRef): Promise<Blob> {
  const res = await apiFetch(`${sessionApiBase()}/api/v1/files/${encodeURIComponent(file.id)}`, { headers: auth() })
  if (!res.ok) throw await responseError(res, 'errDownload')
  return res.blob()
}

function save(content: Blob, file: FileRef) {
  const url = URL.createObjectURL(content)
  const a = document.createElement('a')
  a.href = url
  a.download = file.name
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
}

export async function downloadFile(file: FileRef): Promise<void> {
  save(await load(file), file)
}

let printFrame: HTMLIFrameElement | null = null

/** Öffnet den Druckdialog für ein PDF. Kann der Browser das nicht, wird die Datei heruntergeladen. */
export async function printFile(file: FileRef): Promise<void> {
  const content = await load(file)
  if (navigator.pdfViewerEnabled === false) return save(content, file)
  if (printFrame) {
    URL.revokeObjectURL(printFrame.src)
    printFrame.remove()
  }
  const frame = document.createElement('iframe')
  printFrame = frame // bleibt bis zum nächsten Druck: Der Dialog braucht die Datei
  frame.className = 'sap-print-frame'
  frame.title = file.name
  frame.src = URL.createObjectURL(new Blob([content], { type: 'application/pdf' }))
  await new Promise<void>((done) => {
    frame.onload = () => done()
    document.body.append(frame)
  })
  try {
    frame.contentWindow!.focus()
    frame.contentWindow!.print()
  } catch {
    save(content, file)
  }
}
