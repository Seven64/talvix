// Kopfzeile auf dem Smartphone: ersetzt Titel-, Menü- und Symbolleiste.
// Alle Menüs stehen in einem Dialog, denn nebeneinander passen sie nicht auf den Schirm.
import React, { useState } from 'react'
import { flushSync } from 'react-dom'
import { useT } from '../i18n'
import type { SystemEntry } from '../stores/systemsStore'
import { Icon } from './Icon'
import { TalvixLogo } from './Logo'
import { Modal } from './Modal'
import { SystemTag } from './SystemTag'

export interface ShellMenu {
  label: string
  items: Array<{ label: string; shortcut?: string; disabled?: boolean; action: () => void }>
}

export const PhoneBar: React.FC<{
  system: Pick<SystemEntry, 'name'> & Partial<SystemEntry>
  menus: ShellMenu[]
  listOpen: boolean
  onToggleList: () => void
  onSearch: () => void
}> = ({ system, menus, listOpen, onToggleList, onSearch }) => {
  const t = useT()
  const [open, setOpen] = useState(false)

  // Was in mehreren Menüs steht, etwa „Abmelden“, erscheint in der langen Liste nur einmal.
  const seen = new Set<string>()
  const groups = menus.map((menu) => ({
    ...menu,
    items: menu.items.filter((item) => !seen.has(item.label) && seen.add(item.label)),
  }))

  // Erst schließen, dann ausführen: Ein Dialog, den der Eintrag öffnet, gibt den Fokus sonst an den verschwundenen Eintrag zurück.
  const choose = (action: () => void) => { flushSync(() => setOpen(false)); action() }

  return (
    <>
    <div className="sap-titlebar sap-phonebar">
      <button type="button" className="sap-tbtn" aria-label={t('easyAccess')} aria-expanded={listOpen} onClick={onToggleList}><Icon name="sidebar" size={20} /></button>
      <TalvixLogo size={16} />
      <span className="sap-spacer" />
      <SystemTag system={system} />
      <button type="button" className="sap-tbtn" aria-label={t('searchVerb')} onClick={onSearch}><Icon name="search" size={20} /></button>
      <button type="button" className="sap-tbtn" aria-label={t('menu')} aria-haspopup="dialog" onClick={() => setOpen(true)}><Icon name="more" size={20} /></button>
    </div>
      {open && (
        <Modal title={t('menu')} onClose={() => setOpen(false)} wide>
          {groups.map((menu) => (
            <section key={menu.label}>
              <h3 className="sap-table-title">{menu.label}</h3>
              {menu.items.map((item) => (
                <button key={item.label} type="button" className="sap-list-row" disabled={item.disabled} onClick={() => choose(item.action)}>
                  <span className="sap-list-main">{item.label}</span>
                </button>
              ))}
            </section>
          ))}
        </Modal>
      )}
    </>
  )
}
