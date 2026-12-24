// Werkzeugleiste der Tabelle: nur Symbole, ein Tabstopp, Pfeiltasten wechseln den Knopf.
import React, { useState } from 'react'
import { Icon, type IconName } from '../Icon'

export interface Tool {
  key: string
  label: string
  icon: IconName
  /** Umschalter: gedrückt oder nicht */
  pressed?: boolean
  /** Knopf öffnet ein Menü */
  menu?: boolean
  onPress: (button: HTMLElement) => void
}

export const GridToolbar: React.FC<{ label: string; tools: Tool[] }> = ({ label, tools }) => {
  const [active, setActive] = useState('')
  const current = tools.some((tool) => tool.key === active) ? active : tools[0]?.key

  const onKeyDown = (e: React.KeyboardEvent<HTMLDivElement>) => {
    const at = tools.findIndex((tool) => tool.key === current)
    const target = { ArrowRight: at + 1, ArrowLeft: at - 1, Home: 0, End: tools.length - 1 }[e.key]
    if (target === undefined) return
    e.preventDefault()
    e.currentTarget.querySelectorAll<HTMLElement>('button')[(target + tools.length) % tools.length]?.focus()
  }

  return (
    <div className="sap-grid-tools" role="toolbar" aria-label={label} onKeyDown={onKeyDown}>
      {tools.map((tool) => (
        <button
          key={tool.key}
          type="button"
          className="sap-f4-btn"
          tabIndex={tool.key === current ? 0 : -1}
          aria-label={tool.label}
          aria-pressed={tool.pressed}
          aria-haspopup={tool.menu ? 'menu' : undefined}
          title={tool.label}
          onFocus={() => setActive(tool.key)}
          onClick={(e) => tool.onPress(e.currentTarget)}
        >
          <Icon name={tool.icon} />
        </button>
      ))}
    </div>
  )
}
