// Menü an einer Bildschirmposition: Rechtsklick auf die Tabelle und Aufklappknöpfe der Werkzeugleiste.
import React, { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { Icon, type IconName } from '../Icon'

export interface MenuItem {
  key: string
  label: string
  icon?: IconName
  onSelect: () => void
}
/** null trennt Gruppen. */
export type MenuEntries = (MenuItem | null)[]

export const GridMenu: React.FC<{
  label: string
  x: number
  y: number
  entries: MenuEntries
  onClose: () => void
}> = ({ label, x, y, entries, onClose }) => {
  const box = useRef<HTMLDivElement>(null)
  const [previous] = useState(() => document.activeElement as HTMLElement | null)
  const closeRef = useRef(onClose)
  closeRef.current = onClose

  useLayoutEffect(() => {
    const el = box.current
    if (!el) return
    const { width, height } = el.getBoundingClientRect()
    el.style.left = `${Math.max(8, Math.min(x, window.innerWidth - width - 8))}px`
    el.style.top = `${Math.max(8, Math.min(y, window.innerHeight - height - 8))}px`
    el.querySelector<HTMLElement>('button')?.focus({ preventScroll: true })
  }, [x, y])

  useEffect(() => {
    const onDown = (e: MouseEvent) => { if (!box.current?.contains(e.target as Node)) closeRef.current() }
    const onResize = () => closeRef.current()
    document.addEventListener('mousedown', onDown, true)
    window.addEventListener('resize', onResize)
    return () => {
      document.removeEventListener('mousedown', onDown, true)
      window.removeEventListener('resize', onResize)
    }
  }, [])

  // Erst den Fokus zurückgeben: Ein Dialog, den der Eintrag öffnet, merkt sich diese Stelle.
  const leave = () => { previous?.focus(); onClose() }

  const onKeyDown = (e: React.KeyboardEvent) => {
    e.stopPropagation()
    const buttons = [...(box.current?.querySelectorAll<HTMLElement>('button') ?? [])]
    const at = buttons.indexOf(document.activeElement as HTMLElement)
    const target = { ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: buttons.length - 1 }[e.key]
    if (target !== undefined) {
      e.preventDefault()
      buttons[(target + buttons.length) % buttons.length]?.focus()
    } else if (e.key === 'Escape' || e.key === 'Tab') {
      e.preventDefault()
      leave()
    }
  }

  return (
    <div ref={box} className="sap-menu-dropdown sap-grid-menu" role="menu" aria-label={label} onKeyDown={onKeyDown} onContextMenu={(e) => e.preventDefault()}>
      {entries.map((entry, i) => (entry === null
        ? <hr key={`line-${i}`} />
        : (
          <button key={entry.key} type="button" role="menuitem" tabIndex={-1} onClick={() => { leave(); entry.onSelect() }}>
            {entry.icon && <Icon name={entry.icon} />}<span>{entry.label}</span>
          </button>
        )))}
    </div>
  )
}
