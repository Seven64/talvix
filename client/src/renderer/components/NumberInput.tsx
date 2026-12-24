// Eingabefeld, das nur Zahlen annimmt: beim Tippen, Einfügen, Ziehen und nach einer IME-Eingabe.
// Der Wert bleibt eine Zeichenkette; Umwandeln beim Tippen machte aus „12.50" „1250".
import React, { useState } from 'react'
import { filterNumber, isInteger } from './format'

interface NumberInputProps extends Omit<React.InputHTMLAttributes<HTMLInputElement>, 'type' | 'value' | 'onChange' | 'maxLength'> {
  /** Feldtyp des Vertrags; ohne Angabe ganze Zahlen */
  numberType?: string
  decimals?: number
  /** Höchstlänge. Nicht als maxLength am Element: Der Browser kürzte sonst vor dem Filtern. */
  length?: number
  value: string
  onChange: (value: string) => void
}

export const NumberInput: React.FC<NumberInputProps> = ({ numberType = 'INT4', decimals, length, value, onChange, ...rest }) => {
  // Während einer IME-Eingabe muss der Rohtext stehen bleiben, sonst bricht sie ab.
  const [draft, setDraft] = useState<string | null>(null)

  const commit = (input: HTMLInputElement) => {
    const raw = input.value
    const caret = input.selectionStart ?? raw.length
    let text = filterNumber(numberType, raw, decimals)
    let position = Math.min(text.length, filterNumber(numberType, raw.slice(0, caret), decimals).length)
    const excess = length ? text.length - length : 0
    if (excess > 0) {
      // Wie maxLength: Das gerade Eingefügte wird gekürzt, nicht das Ende des Feldes.
      const start = Math.max(0, position - excess)
      text = (text.slice(0, start) + text.slice(position)).slice(0, length)
      position = Math.min(start, text.length)
    }
    // Vor React setzen, sonst springt der Cursor beim Übernehmen ans Ende.
    if (text !== raw) {
      input.value = text
      input.setSelectionRange(position, position)
    }
    setDraft(null)
    if (text !== value) onChange(text)
  }

  return (
    <input
      autoComplete="off"
      {...rest}
      type="text"
      inputMode={isInteger(numberType) ? 'numeric' : 'decimal'}
      value={draft ?? value}
      onChange={(e) => {
        if ((e.nativeEvent as InputEvent).isComposing) setDraft(e.target.value)
        else commit(e.target)
      }}
      onFocus={(e) => {
        // Vorbelegte Null ersetzen statt anhängen: Bei „0,00" sind alle Nachkommastellen schon vergeben.
        const el = e.currentTarget
        if (!el.readOnly && /^0([.,]0*)?$/.test(el.value)) setTimeout(() => { if (document.activeElement === el) el.select() })
      }}
      onCompositionEnd={(e) => commit(e.currentTarget)}
    />
  )
}
