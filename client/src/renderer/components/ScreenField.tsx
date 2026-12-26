// ScreenField component for rendering individual fields (Dynpro-Felder)
import React, { useId, useState } from 'react'
import type { Message, ScreenField as ScreenFieldType } from '@shared/types'
import { useT } from '../i18n'
import { matches } from '../shortcuts'
import { hasHistory, usePersonal } from '../stores/personalStore'
import { useUiStore } from '../stores/uiStore'
import { Icon } from './Icon'
import { ValueInput } from './ValueInput'

interface ScreenFieldProps {
  field: ScreenFieldType
  value: unknown
  onChange: (name: string, value: unknown) => void
  onF4?: (name: string) => void
  /** Kamera für dieses Feld öffnen oder schließen */
  onScan?: (name: string) => void
  scanning?: boolean
  onEnter?: () => void
  busy?: boolean
  /** Meldung des Servers zu diesem Feld */
  message?: Message
}

export const fieldId = (name: string) => `fld-${name}`

const MAX_SUGGESTIONS = 6
const NONE: string[] = []

/** Frühere Eingaben als Vorschlag beim Tippen. Ohne Auswahl bleiben Enter, F4 und alle anderen Tasten beim Feld. */
function useSuggestions(field: ScreenFieldType, value: unknown, onPick: (value: string) => void) {
  const listId = useId()
  const values = usePersonal().values
  const enabled = useUiStore((s) => s.fieldHistory) && hasHistory(field)
  const known = enabled && Object.hasOwn(values, field.name) ? values[field.name] : NONE
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(-1)
  const text = String(value ?? '').trim().toLowerCase()
  const shown = open && text ? known.filter((v) => v.toLowerCase().startsWith(text) && v.toLowerCase() !== text).slice(0, MAX_SUGGESTIONS) : NONE

  const show = (on: boolean) => { setOpen(on); setActive(-1) }
  const onKeyDownCapture = (e: React.KeyboardEvent) => {
    if (shown.length === 0) return
    const step = e.altKey ? 0 : e.key === 'ArrowDown' ? 1 : e.key === 'ArrowUp' ? -1 : 0
    if (step) setActive((a) => Math.max(-1, Math.min(a + step, shown.length - 1)))
    else if (matches('check', e) && active >= 0) { onPick(shown[active]); show(false) }
    else if (e.key === 'Escape') show(false)
    else {
      if (matches('valueHelp', e)) show(false)
      return
    }
    e.preventDefault()
    e.stopPropagation()
  }
  const isOpen = shown.length > 0
  return {
    show,
    onKeyDownCapture,
    aria: known.length === 0 ? {} : {
      role: 'combobox', 'aria-expanded': isOpen, 'aria-controls': listId, 'aria-autocomplete': 'list' as const,
      'aria-activedescendant': isOpen && active >= 0 ? `${listId}-${active}` : undefined,
    },
    list: (label: string) => known.length > 0 && (
      <div id={listId} role="listbox" aria-label={label} className="sap-command-history" hidden={!isOpen}>
        {shown.map((v, i) => (
          <div
            key={v}
            id={`${listId}-${i}`}
            role="option"
            aria-selected={i === active}
            className="sap-command-entry"
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => { onPick(v); show(false) }}
          >
            {v}
          </div>
        ))}
      </div>
    ),
  }
}

export const ScreenField: React.FC<ScreenFieldProps> = ({ field, value, onChange, onF4, onScan, scanning = false, onEnter, busy, message }) => {
  const t = useT()
  const id = fieldId(field.name)
  const label = field.label || field.name
  const readOnly = !!field.readonly
  const isError = !!message && 'EAX'.includes(message.type)
  const help = field.value_help && !readOnly && onF4 ? () => onF4(field.name) : undefined

  const suggestions = useSuggestions(field, value, (v) => onChange(field.name, v))

  const className = [
    'sap-field',
    field.required && !readOnly ? 'sap-field-required' : '',
    readOnly ? 'sap-field-readonly' : '',
    isError ? 'sap-field-error' : '',
  ].filter(Boolean).join(' ')

  return (
    <div className="sap-field-row">
      <label htmlFor={id} className="sap-field-label">
        {label}
        {field.required && <span className="sap-field-required-mark" aria-hidden="true">*</span>}
      </label>
      <div className="sap-field-control" onKeyDownCapture={suggestions.onKeyDownCapture} onBlur={() => suggestions.show(false)}>
        <ValueInput
          {...suggestions.aria}
          id={id}
          name={field.name}
          type={field.type}
          value={value}
          options={field.options}
          length={field.length}
          decimals={field.decimals}
          required={field.required}
          readOnly={readOnly}
          busy={busy}
          secret={field.secret}
          className={className}
          aria-invalid={isError}
          aria-describedby={message ? `${id}-message` : undefined}
          onChange={(v) => { onChange(field.name, v); suggestions.show(true) }}
          onEnter={onEnter}
          onHelp={help}
        />
        {help && (
          <button type="button" className="sap-f4-btn" onClick={help} aria-label={t('valueHelpFor', { name: label })} title={t('valueHelpKey')}>
            <Icon name="chevron-down" />
          </button>
        )}
        {field.scan && !readOnly && onScan && (field.scan === 'series' ? (
          <button type="button" className="sap-btn sap-btn-primary" aria-pressed={scanning} onClick={() => onScan(field.name)}>
            <Icon name="scan" />{t('scan')}
          </button>
        ) : (
          <button type="button" className="sap-f4-btn" aria-pressed={scanning} onClick={() => onScan(field.name)} aria-label={t('scanFor', { name: label })} title={t('scanFor', { name: label })}>
            <Icon name="scan" />
          </button>
        ))}
        {suggestions.list(t('suggestions'))}
      </div>
      {message && (
        <span id={`${id}-message`} className={isError ? 'sap-field-error-text' : 'sap-help-info'}>{message.text}</span>
      )}
    </div>
  )
}
