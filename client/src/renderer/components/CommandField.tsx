// Befehlsfeld: OK-Codes und Transaktionscodes mit Verlauf je Benutzer.
// Pfeil hoch/runter blättert im Verlauf, F4 oder der Knopf zeigt ihn als Liste.
import React, { useId, useRef, useState } from 'react'
import { parseCommand, type Command } from '../commands'
import { useT } from '../i18n'
import { matches, withKey } from '../shortcuts'
import { isCode, useCatalogStore } from '../stores/catalogStore'
import { rememberCommand, usePersonal } from '../stores/personalStore'
import { Icon } from './Icon'

const MAX_SHOWN = 10

export const CommandField: React.FC<{
  /** remember erst aufrufen, wenn der Befehl ausgeführt wurde: So gelangt kein Vertipper in den Verlauf. */
  onCommand: (command: Command, remember: () => void) => void
}> = ({ onCommand }) => {
  const t = useT()
  const listId = useId()
  const { commands } = usePersonal()
  const items = useCatalogStore((s) => s.items)
  const [value, setValue] = useState('')
  const [typed, setTyped] = useState('')
  const [list, setList] = useState<string[] | null>(null)
  const [active, setActive] = useState(-1)
  const input = useRef<HTMLInputElement>(null)

  const close = () => { setList(null); setActive(-1) }
  const toggleList = () => {
    if (list) return close()
    setTyped(value)
    setActive(-1)
    setList(commands.slice(0, MAX_SHOWN))
  }
  const submit = (text: string) => {
    const command = parseCommand(text)
    if (!command) return
    setValue('')
    setTyped('')
    close()
    onCommand(command, () => rememberCommand(text))
  }
  const go = (step: number) => {
    const from = list ?? commands
    const next = Math.max(-1, Math.min(active + step, from.length - 1))
    setActive(next)
    setValue(next < 0 ? typed : from[next])
  }

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (matches('check', e)) {
      e.preventDefault()
      submit(value)
    } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      if (e.altKey) return toggleList()
      // In der Liste steht der neueste Befehl oben; ohne Liste führt „hoch“ wie gewohnt zum älteren.
      go((e.key === 'ArrowDown') === (list !== null) ? 1 : -1)
    } else if (e.key === 'Escape' && list) {
      e.preventDefault()
      setValue(typed)
      close()
    } else if (matches('valueHelp', e)) {
      e.preventDefault()
      toggleList()
    }
  }

  const onChange = (text: string) => {
    const q = text.trim().toUpperCase()
    const found = q ? commands.filter((c) => c.includes(q) && c !== q).slice(0, MAX_SHOWN) : []
    setValue(text)
    setTyped(text)
    setActive(-1)
    setList(found.length > 0 ? found : null)
  }

  const titleOf = (command: string) => {
    const parsed = parseCommand(command)
    const code = parsed && 'code' in parsed ? parsed.code : undefined
    return code && items.find((item) => isCode(item, code))?.title
  }

  return (
    <div className="sap-command">
      <label htmlFor="command-field" className="sr-only">{t('commandLabel')}</label>
      <input
        ref={input}
        id="command-field"
        type="text"
        role="combobox"
        aria-expanded={list !== null}
        aria-controls={listId}
        aria-activedescendant={list && active >= 0 ? `${listId}-${active}` : undefined}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={onKeyDown}
        onBlur={close}
        placeholder={t('commandPlaceholder')}
        maxLength={60}
        autoComplete="off"
        spellCheck={false}
        className="sap-field sap-command-input"
      />
      <button
        type="button"
        className="sap-f4-btn"
        aria-label={t('commandHistory')}
        title={withKey(t('commandHistory'), 'valueHelp', t)}
        disabled={commands.length === 0}
        onMouseDown={(e) => e.preventDefault()}
        onClick={() => { input.current?.focus(); toggleList() }}
      >
        <Icon name="chevron-down" />
      </button>

      <div id={listId} role="listbox" aria-label={t('commandHistory')} className="sap-command-history" hidden={!list || list.length === 0}>
        {list?.map((command, i) => (
          <div
            key={command}
            id={`${listId}-${i}`}
            role="option"
            aria-selected={i === active}
            className="sap-command-entry"
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => { setValue(command); setTyped(command); close() }}
          >
            <span className="sap-tree-code">{command}</span>
            <span className="sap-tree-desc">{titleOf(command)}</span>
          </div>
        ))}
      </div>
    </div>
  )
}
