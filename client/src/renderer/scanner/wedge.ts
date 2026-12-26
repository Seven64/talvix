// Hand-Scanner (USB, Funk, Bluetooth) melden sich als Tastatur an: Sie tippen den Code sehr schnell
// und schließen mit der Eingabetaste. Daran sind sie zu erkennen, ohne Treiber und für jedes Modell.

/** Schneller tippt niemand mehrere Zeichen hintereinander. */
export const MAX_GAP_MS = 50
/** Erst nach so langer Pause beginnt sicher etwas Neues. Dazwischen kann der Scanner auch nur gestockt haben. */
export const PAUSE_MS = 300
export const MIN_LENGTH = 4

type Editable = HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement
const isEditable = (el: Element | null): el is Editable =>
  el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement || el instanceof HTMLSelectElement

/** Setzt den Wert so, dass React ihn wie eine Eingabe bemerkt. */
function restore(el: Editable, value: string) {
  if (el.value === value) return
  const proto = el instanceof HTMLInputElement ? HTMLInputElement : el instanceof HTMLTextAreaElement ? HTMLTextAreaElement : HTMLSelectElement
  Object.getOwnPropertyDescriptor(proto.prototype, 'value')?.set?.call(el, value)
  el.dispatchEvent(new Event(el instanceof HTMLSelectElement ? 'change' : 'input', { bubbles: true }))
}

/**
 * Hört auf Codes eines Hand-Scanners. onCode entscheidet anhand des Elements, das den Fokus hatte,
 * ob es den Code übernimmt; dann verschwindet er dort wieder und die Eingabetaste wirkt nicht.
 */
export function listenForScanner(onCode: (code: string, target: Element | null) => boolean): () => void {
  let code = ''
  let last = 0
  let target: Element | null = null
  let before = ''
  let text = false // Folge enthält etwas, das in keinem Code steht
  let broken = false // Pause mitten in der Folge: lieber kein Code als ein halber
  const onKey = (e: KeyboardEvent) => {
    if (e.key === 'Shift') return
    const gap = e.timeStamp - last
    last = e.timeStamp
    if (e.repeat || gap > PAUSE_MS || (gap > MAX_GAP_MS && text)) { code = ''; target = null; text = broken = false }
    else if (gap > MAX_GAP_MS && code) broken = true
    if (e.key === 'Enter') {
      const scanned = !text && !broken && code.length >= MIN_LENGTH ? code : ''
      const from = target
      code = ''
      target = null
      text = broken = false
      if (!scanned || !onCode(scanned, from)) return
      e.preventDefault()
      e.stopImmediatePropagation()
      if (isEditable(from)) restore(from, before)
      return
    }
    // Leerzeichen stehen in Sätzen, nicht in Produktcodes
    if (e.key.length !== 1 || e.key === ' ' || e.ctrlKey !== e.altKey || e.metaKey) {
      text = true
      return
    }
    if (!code) {
      target = document.activeElement
      before = isEditable(target) ? target.value : ''
    }
    code += e.key
  }
  window.addEventListener('keydown', onKey, true)
  return () => window.removeEventListener('keydown', onKey, true)
}
