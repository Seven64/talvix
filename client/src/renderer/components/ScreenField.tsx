// ScreenField component for rendering individual fields (Dynpro-Felder)
import React from 'react'
import type { Message, ScreenField as ScreenFieldType } from '@shared/types'
import { useT } from '../i18n'
import { Icon } from './Icon'
import { ValueInput } from './ValueInput'

interface ScreenFieldProps {
  field: ScreenFieldType
  value: unknown
  onChange: (name: string, value: unknown) => void
  onF4?: (name: string) => void
  onEnter?: () => void
  busy?: boolean
  /** Meldung des Servers zu diesem Feld */
  message?: Message
}

export const fieldId = (name: string) => `fld-${name}`

export const ScreenField: React.FC<ScreenFieldProps> = ({ field, value, onChange, onF4, onEnter, busy, message }) => {
  const t = useT()
  const id = fieldId(field.name)
  const label = field.label || field.name
  const readOnly = !!field.readonly
  const isError = !!message && 'EAX'.includes(message.type)
  const help = field.value_help && !readOnly && onF4 ? () => onF4(field.name) : undefined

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
      <div className="sap-field-control">
        <ValueInput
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
          onChange={(v) => onChange(field.name, v)}
          onEnter={onEnter}
          onHelp={help}
        />
        {help && (
          <button type="button" className="sap-f4-btn" onClick={help} aria-label={t('valueHelpFor', { name: label })} title={t('valueHelpKey')}>
            <Icon name="chevron-down" />
          </button>
        )}
      </div>
      {message && (
        <span id={`${id}-message`} className={isError ? 'sap-field-error-text' : 'sap-help-info'}>{message.text}</span>
      )}
    </div>
  )
}
