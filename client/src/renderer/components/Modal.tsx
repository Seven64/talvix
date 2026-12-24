// Modaler Dialog: hält den Fokus, schließt mit Escape und gibt den Fokus zurück.
import React, { useEffect, useId, useRef, useState } from 'react'

const FOCUSABLE = 'input, select, textarea, button:not(:disabled):not([tabindex="-1"])'

export const Modal: React.FC<{
  title: string
  onClose: () => void
  /** Element-ID für die Fokusrückgabe; ohne Angabe das zuvor fokussierte Element. */
  returnFocusId?: string
  role?: 'dialog' | 'alertdialog'
  children: React.ReactNode
}> = ({ title, onClose, returnFocusId, role = 'dialog', children }) => {
  const titleId = useId()
  const box = useRef<HTMLDivElement>(null)
  const [previous] = useState(() => document.activeElement as HTMLElement | null)

  useEffect(() => {
    box.current?.querySelector<HTMLElement>(FOCUSABLE)?.focus()
    return () => {
      const target = (returnFocusId ? document.getElementById(returnFocusId) : null) ?? previous
      target?.focus()
    }
  }, [previous, returnFocusId])

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'Escape') {
      e.preventDefault()
      onClose()
    } else if (e.key === 'Tab') {
      const items = [...(box.current?.querySelectorAll<HTMLElement>(FOCUSABLE) ?? [])]
      const edge = e.shiftKey ? items[0] : items[items.length - 1]
      if (document.activeElement === edge) {
        e.preventDefault()
        items[e.shiftKey ? items.length - 1 : 0]?.focus()
      }
    }
  }

  return (
    <div className="sap-modal-backdrop" onMouseDown={(e) => { if (e.target === e.currentTarget) onClose() }}>
      <div ref={box} className="sap-modal" role={role} aria-modal="true" aria-labelledby={titleId} onKeyDown={onKeyDown}>
        <div className="sap-screen-title" id={titleId}>{title}</div>
        <div className="sap-modal-body">{children}</div>
      </div>
    </div>
  )
}
