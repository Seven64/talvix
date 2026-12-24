// Command-Palette (Strg+K): Transaktionen, Systeme und Shell-Aktionen suchen & ausführen.
import React, { useEffect, useMemo, useRef, useState } from 'react'
import { useT } from '../i18n'

export interface PaletteAction {
  id: string
  label: string
  hint?: string
  /** Weitere Suchwörter, werden nicht angezeigt */
  keywords?: string
  group: string
  run: () => void
}

export function CommandPalette({ open, onClose, actions }: {
  open: boolean
  onClose: () => void
  actions: PaletteAction[]
}) {
  const t = useT()
  const [query, setQuery] = useState('')
  const [active, setActive] = useState(0)
  const inputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    if (open) {
      setQuery('')
      setActive(0)
      setTimeout(() => inputRef.current?.focus(), 30)
    }
  }, [open])

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    if (!q) return actions.slice(0, 30)
    return actions.filter((a) => `${a.label} ${a.hint ?? ''} ${a.group} ${a.keywords ?? ''}`.toLowerCase().includes(q)).slice(0, 30)
  }, [actions, query])

  useEffect(() => { setActive(0) }, [query])

  if (!open) return null

  const runActive = () => {
    const item = filtered[active]
    if (item) {
      onClose()
      item.run()
    }
  }

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'Escape') { e.preventDefault(); onClose() }
    else if (e.key === 'ArrowDown') { e.preventDefault(); setActive((a) => Math.min(a + 1, filtered.length - 1)) }
    else if (e.key === 'ArrowUp') { e.preventDefault(); setActive((a) => Math.max(a - 1, 0)) }
    else if (e.key === 'Enter') { e.preventDefault(); runActive() }
  }

  return (
    <div className="sap-palette-backdrop" onClick={onClose}>
      <div className="sap-palette" onClick={(e) => e.stopPropagation()} role="dialog" aria-modal="true" aria-label={t('palette')}>
        <input
          ref={inputRef}
          placeholder={t('palettePlaceholder')}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={onKeyDown}
          aria-label={t('paletteSearch')}
        />
        <div className="sap-palette-list">
          {filtered.length === 0 && <div className="sap-palette-empty">{t('paletteEmpty')}</div>}
          {filtered.map((item, i) => (
            <button
              key={item.id}
              type="button"
              className="sap-palette-item"
              data-active={i === active}
              onMouseEnter={() => setActive(i)}
              onClick={() => { onClose(); item.run() }}
            >
              <span className="sap-palette-group">{item.group}</span>
              <span>{item.label}</span>
              {item.hint && <span className="sap-palette-hint">{item.hint}</span>}
            </button>
          ))}
        </div>
      </div>
    </div>
  )
}
