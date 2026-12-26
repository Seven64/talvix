import { act } from 'react'
import type { ReactElement } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useTransactionStore } from '../stores/transactionStore'
import { FileInput } from './FileInput'
import { FileList } from './FileList'

const ref = { id: '0b0e8a5e-0000-4000-8000-000000000001', name: 'daten.csv', mime: 'text/csv', size: 2048, sha256: 'ab' }
const reply = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

let host: HTMLDivElement
let root: Root
const render = (el: ReactElement) => act(async () => { root.render(el) })
const choose = (file: File) => act(async () => {
  const input = host.querySelector('input')!
  Object.defineProperty(input, 'files', { value: [file], configurable: true })
  input.dispatchEvent(new Event('change', { bubbles: true }))
})
const alertText = () => host.querySelector('[role=alert]')?.textContent

describe('Dateien', () => {
  beforeEach(() => {
    ;(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
    useTransactionStore.setState({ actionCode: 'FF_5' })
    host = document.body.appendChild(document.createElement('div'))
    root = createRoot(host)
  })
  afterEach(async () => {
    await act(async () => root.unmount())
    host.remove()
    vi.unstubAllGlobals()
  })

  it('lädt die gewählte Datei hoch und meldet ihre ID', async () => {
    const fetch = vi.fn().mockResolvedValue(reply(201, ref))
    vi.stubGlobal('fetch', fetch)
    const onChange = vi.fn()
    await render(<FileInput id="f" value="" onChange={onChange} />)
    await choose(new File(['a;b'], 'daten.csv'))
    expect(onChange).toHaveBeenCalledWith(ref.id)
    expect(String(fetch.mock.calls[0][0])).toContain('/api/v1/files?code=FF_5&name=daten.csv')
  })

  it('zeigt den Fehler des Servers und leert das Feld', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(reply(413, { message: 'Die Datei ist zu groß' })))
    const onChange = vi.fn()
    await render(<FileInput id="f" value="alt" onChange={onChange} />)
    await choose(new File(['x'], 'x.csv'))
    expect(alertText()).toBe('Die Datei ist zu groß')
    expect(onChange).toHaveBeenCalledWith('')
  })

  it('druckt nur PDF-Dateien und lädt sie herunter, wenn der Browser keine anzeigen kann', async () => {
    const pdf = { ...ref, name: 'Etiketten.pdf', mime: 'application/pdf' }
    await render(<FileList files={[ref, pdf]} />)
    const print = [...host.querySelectorAll('button')].filter((b) => b.textContent === 'Drucken')
    expect(print).toHaveLength(1)
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('%PDF')))
    Object.assign(URL, { createObjectURL: () => 'blob:x', revokeObjectURL: () => {} })
    Object.defineProperty(navigator, 'pdfViewerEnabled', { value: false, configurable: true })
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    await act(async () => { print[0].click() })
    await vi.waitFor(() => expect(click).toHaveBeenCalled())
    expect(alertText()).toBeUndefined()
  })

  it('meldet einen fehlgeschlagenen Download', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(reply(404, { message: 'nicht gefunden' })))
    await render(<FileList files={[ref]} />)
    await act(async () => { host.querySelector('button')!.click() })
    expect(alertText()).toBe('nicht gefunden')
  })
})
