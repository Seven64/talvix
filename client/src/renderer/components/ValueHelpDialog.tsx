// Wertehilfe (F4): Suche am Server, Auswahl per Klick oder Tastatur.
import React, { useEffect, useId, useRef, useState } from 'react'
import type { ValueOption } from '@shared/types'
import { errorText, tx, useT, type UiText } from '../i18n'
import { Modal } from './Modal'

const DEBOUNCE_MS = 250
const MAX_HITS = 100 // Obergrenze des Servers (maxHelpRows)

export const ValueHelpDialog: React.FC<{
  title: string
  fieldId: string
  query: (text: string) => Promise<ValueOption[]>
  onPick: (value: string) => void
  onClose: () => void
}> = ({ title, fieldId, query, onPick, onClose }) => {
  const t = useT()
  const listId = useId()
  const [text, setText] = useState('')
  const [values, setValues] = useState<ValueOption[]>([])
  const [active, setActive] = useState(0)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<UiText>('')
  const queryRef = useRef(query)
  queryRef.current = query
  const first = useRef(true)

  useEffect(() => {
    let stale = false // eine neuere Suche oder das Schließen verwirft die Antwort
    const run = async () => {
      try {
        const found = await queryRef.current(text)
        if (stale) return
        setValues(found)
        setError('')
      } catch (err) {
        if (stale) return
        setValues([])
        setError(errorText(err, 'errValueHelp'))
      }
      setActive(0)
      setLoading(false)
    }
    const timer = setTimeout(() => void run(), first.current ? 0 : DEBOUNCE_MS)
    first.current = false
    return () => { stale = true; clearTimeout(timer) }
  }, [text])

  useEffect(() => {
    document.getElementById(`${listId}-${active}`)?.scrollIntoView?.({ block: 'nearest' })
  }, [active, listId])

  const pick = (value: string) => { onPick(value); onClose() }

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'ArrowDown') { e.preventDefault(); setActive((a) => Math.max(0, Math.min(a + 1, values.length - 1))) }
    else if (e.key === 'ArrowUp') { e.preventDefault(); setActive((a) => Math.max(a - 1, 0)) }
    else if (e.key === 'Enter') {
      e.preventDefault()
      // Während der Suche zeigt die Liste noch alte Treffer
      if (!loading && values[active]) pick(values[active].value)
    }
  }

  return (
    <Modal title={t('valueHelp', { name: title })} onClose={onClose} returnFocusId={fieldId}>
      <input
        className="sap-field"
        type="text"
        role="combobox"
        aria-label={t('search')}
        aria-expanded="true"
        aria-controls={listId}
        aria-activedescendant={values.length > 0 ? `${listId}-${active}` : undefined}
        placeholder={t('searchVerb')}
        autoComplete="off"
        maxLength={100}
        value={text}
        onChange={(e) => { setText(e.target.value); setLoading(true) }}
        onKeyDown={onKeyDown}
      />
      <div className="sap-help-list" id={listId} role="listbox" aria-label={title} aria-busy={loading}>
        {values.map((o, i) => (
          <div
            key={o.value}
            id={`${listId}-${i}`}
            role="option"
            aria-selected={i === active}
            className="sap-help-item"
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => pick(o.value)}
          >
            <span className="sap-tree-code">{o.value}</span>
            <span>{o.text}</span>
          </div>
        ))}
      </div>
      {error
        ? <div className="sap-field-error-text" role="alert">{tx(error)}</div>
        : (
          <div className="sap-help-info" role="status">
            {loading ? t('searching')
              : values.length === 0 ? t('nothingFound')
                : values.length >= MAX_HITS ? t('tooManyHits', { n: MAX_HITS })
                  : t('hits', { n: values.length })}
          </div>
        )}
      <div className="sap-modal-buttons">
        <button type="button" className="sap-btn" onClick={onClose}>{t('cancel')}</button>
      </div>
    </Modal>
  )
}
