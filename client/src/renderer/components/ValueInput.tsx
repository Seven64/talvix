// Eingabeelement je Feldtyp, gemeinsam für Maskenfelder und Tabellenzellen.
// Werte sind immer Zeichenketten im Format des Vertrags (Datum JJJJMMTT).
import React from 'react'
import type { ValueOption } from '@shared/types'
import { useT } from '../i18n'
import { matches } from '../shortcuts'
import { asText, displayText, isNumeric } from './format'
import { DateInput } from './DateInput'
import { NumberInput } from './NumberInput'
import { FileInput } from './FileInput'

interface ValueInputProps extends React.AriaAttributes {
  id: string
  name?: string
  role?: React.AriaRole
  type: string
  value: unknown
  options?: ValueOption[]
  length?: number
  decimals?: number
  required?: boolean
  readOnly?: boolean
  /** Anfrage läuft: nicht änderbar, behält aber Aussehen und Fokus. */
  busy?: boolean
  secret?: boolean
  className?: string
  onChange: (value: string) => void
  onEnter?: () => void
  onHelp?: () => void
}

const MULTILINE = ['LCHR', 'RAW', 'XSTRING']

export const ValueInput: React.FC<ValueInputProps> = ({
  type, value, options, length, decimals, required, readOnly = false, busy = false, secret, onChange, onEnter, onHelp, ...rest
}) => {
  const t = useT()
  const text = asText(value)
  const multiline = MULTILINE.includes(type)

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (matches('valueHelp', e) && onHelp && !readOnly) {
      e.preventDefault()
      onHelp()
    } else if (matches('check', e) && !multiline && !e.nativeEvent.isComposing) {
      e.preventDefault()
      onEnter?.()
    }
  }
  const common = { ...rest, onKeyDown, 'aria-required': required || undefined, 'data-value-input': readOnly ? undefined : '' }

  if (options?.length && !readOnly) {
    const known = options.some((o) => o.value === text)
    return (
      <select {...common} value={text} aria-disabled={busy || undefined} onChange={(e) => { if (!busy) onChange(e.target.value) }}>
        {/* Leere Auswahl nur anbieten, wo sie zulässig oder der aktuelle Stand ist */}
        {!options.some((o) => o.value === '') && (!required || text === '') && <option value="">{t('choose')}</option>}
        {!known && text !== '' && <option value={text}>{text}</option>}
        {options.map((o) => <option key={o.value} value={o.value}>{o.text}</option>)}
      </select>
    )
  }

  if (type === 'FILE') {
    return <FileInput {...rest} value={text} busy={busy} readOnly={readOnly} aria-required={required || undefined} onChange={onChange} />
  }

  const field = { ...common, readOnly: readOnly || busy, maxLength: length || undefined }
  if (multiline) {
    return <textarea {...field} value={text} rows={3} onChange={(e) => onChange(e.target.value)} />
  }
  if (readOnly) {
    return <input {...field} type={secret ? 'password' : 'text'} maxLength={undefined} value={displayText(type, value, options)} />
  }
  if (secret) {
    return <input {...field} type="password" autoComplete="new-password" value={text} onChange={(e) => onChange(e.target.value)} />
  }
  if (type === 'DATS') {
    return <DateInput {...common} readOnly={busy} value={value} onChange={onChange} />
  }
  if (isNumeric(type)) {
    const { maxLength, ...rest } = field
    return <NumberInput {...rest} numberType={type} decimals={decimals} length={maxLength} value={text} onChange={onChange} />
  }
  return <input {...field} type="text" autoComplete="off" value={text} onChange={(e) => onChange(e.target.value)} />
}
