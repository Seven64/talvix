// Breite von Easy Access: ziehen, Tastatur, Grenzen, Zurücksetzen und Speichern.
import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { useUiStore } from '../stores/uiStore'
import { EasyAccess } from './EasyAccess'

let host: HTMLElement
let root: Root
const tree = () => host.querySelector<HTMLElement>('.sap-easyaccess')!
const handle = () => host.querySelector<HTMLElement>('[role="separator"]')!
const fire = (e: Event) => act(() => { handle().dispatchEvent(e) })
const pointer = (type: string, clientX: number) => fire(new MouseEvent(type, { bubbles: true, cancelable: true, clientX }))

beforeEach(() => {
  vi.stubGlobal('IS_REACT_ACT_ENVIRONMENT', true)
  localStorage.clear()
  useUiStore.setState({ language: 'de', treeWidth: null })
  host = document.createElement('div')
  document.body.append(host)
  root = createRoot(host)
  act(() => root.render(<EasyAccess activeCode={null} onStart={vi.fn()} />))
  // jsdom kennt weder Layout noch Pointer Capture
  tree().getBoundingClientRect = () => ({ width: parseFloat(tree().style.width) || 280 }) as DOMRect
  handle().setPointerCapture = vi.fn()
})
afterEach(() => {
  act(() => root.unmount())
  host.remove()
  vi.unstubAllGlobals()
})

it('Ziehen ändert die Breite in Grenzen und speichert sie; Doppelklick stellt sie zurück', () => {
  pointer('pointermove', 500)
  expect(tree().style.width).toBe('')
  pointer('pointerdown', 280)
  pointer('pointermove', 350)
  expect(tree().style.width).toBe('350px')
  pointer('pointermove', 5000)
  expect(tree().style.width).toBe('600px')
  pointer('pointermove', 0)
  expect(tree().style.width).toBe('180px')
  pointer('pointermove', 400)
  pointer('lostpointercapture', 400)
  pointer('pointermove', 300)
  expect(tree().style.width).toBe('400px')
  expect(JSON.parse(localStorage.getItem('talvix-ui')!).state.treeWidth).toBe(400)
  fire(new MouseEvent('dblclick', { bubbles: true }))
  expect(tree().style.width).toBe('')
})

it('Pfeiltasten ändern die Breite', () => {
  fire(new KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true }))
  expect(tree().style.width).toBe('290px')
  fire(new KeyboardEvent('keydown', { key: 'ArrowLeft', bubbles: true }))
  expect(tree().style.width).toBe('280px')
})
