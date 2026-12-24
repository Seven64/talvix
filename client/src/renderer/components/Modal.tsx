// Modaler Dialog: hält den Fokus, schließt mit Escape und gibt den Fokus zurück.
import React, { useEffect, useId, useRef, useState } from 'react'
import { useT } from '../i18n'
import { Icon } from './Icon'

const FOCUSABLE = 'input:not(:disabled):not([hidden]), select:not(:disabled), textarea:not(:disabled), button:not(:disabled):not([tabindex="-1"])'

export const Modal: React.FC<{
  title: string
  onClose: () => void
  /** Element-ID für die Fokusrückgabe; ohne Angabe das zuvor fokussierte Element. */
  returnFocusId?: string
  role?: 'dialog' | 'alertdialog'
  /** Breiter, scrollender Dialog mit Schließen-Knopf im Kopf */
  wide?: boolean
  children: React.ReactNode
}> = ({ title, onClose, returnFocusId, role = 'dialog', wide = false, children }) => {
  const t = useT()
  const titleId = useId()
  const box = useRef<HTMLDivElement>(null)
  const [previous] = useState(() => document.activeElement as HTMLElement | null)

  useEffect(() => {
    box.current?.querySelector('.sap-modal-body')?.querySelector<HTMLElement>(FOCUSABLE)?.focus()
    return () => {
      const target = (returnFocusId ? document.getElementById(returnFocusId) : null) ?? previous
      target?.focus()
    }
  }, [previous, returnFocusId])

  // Am Dokument, denn der Fokus kann auf dem Körper der Seite landen, etwa nach
  // einem Klick auf Text oder wenn der fokussierte Knopf verschwindet.
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const layers = document.querySelectorAll('.sap-modal, .sap-lock-overlay')
      if (e.defaultPrevented || !box.current || layers[layers.length - 1] !== box.current) return
      if (e.key === 'Escape') {
        e.preventDefault()
        onClose()
      } else if (e.key === 'Tab') {
        const items = [...box.current.querySelectorAll<HTMLElement>(FOCUSABLE)]
        const active = document.activeElement
        const edge = e.shiftKey ? items[0] : items[items.length - 1]
        if (active === edge || active === box.current || !box.current.contains(active)) {
          e.preventDefault()
          items[e.shiftKey ? items.length - 1 : 0]?.focus()
        }
      }
    }
    document.addEventListener('keydown', onKeyDown)
    return () => document.removeEventListener('keydown', onKeyDown)
  }, [onClose])

  return (
    <div className="sap-modal-backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose() }}>
      <div ref={box} className={`sap-modal${wide ? ' sap-modal-wide' : ''}`} role={role} aria-modal="true" aria-labelledby={titleId}>
        {wide ? (
          <div className="sap-titlebar">
            <span id={titleId}>{title}</span>
            <button type="button" className="sap-f4-btn" onClick={onClose} aria-label={t('close')}><Icon name="close" /></button>
          </div>
        ) : <div className="sap-screen-title" id={titleId}>{title}</div>}
        <div className="sap-modal-body">{children}</div>
      </div>
    </div>
  )
}
