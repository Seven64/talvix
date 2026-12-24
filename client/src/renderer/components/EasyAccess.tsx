// Easy-Access-Baum aus dem Transaktionskatalog des Servers, oben die Favoriten des Benutzers.
// Ein Tabstopp für den ganzen Baum: Pfeil hoch/runter wandert, links/rechts klappt auf und zu,
// rechts auf einer Transaktion erreicht ihren Stern.
import React, { useRef, useState } from 'react'
import type { CatalogItem } from '@shared/types'
import { tx, useT } from '../i18n'
import { groupItems, isCode, stableCode, useCatalogStore, useFavorites } from '../stores/catalogStore'
import { TREE_WIDTH, useUiStore } from '../stores/uiStore'
import { Icon } from './Icon'

const WIDTH_STEP = 10

/** Ladezustand, Fehler oder leerer Katalog; null, wenn es Transaktionen gibt. */
export function CatalogNote() {
  const t = useT()
  const { items, status, error, load } = useCatalogStore()
  if (items.length > 0) return null
  if (status === 'error') {
    return (
      <div className="sap-ea-note" role="alert">
        <p className="sap-field-error-text">{tx(error)}</p>
        <button type="button" className="sap-btn" onClick={() => void load()}>{t('retry')}</button>
      </div>
    )
  }
  return <p className="sap-ea-note sap-muted" role="status">{t(status === 'loading' ? 'busy' : 'catalogEmpty')}</p>
}

export function EasyAccess({ activeCode, onStart }: { activeCode: string | null; onStart: (code: string) => void }) {
  const t = useT()
  const items = useCatalogStore((s) => s.items)
  const { favorites, toggle } = useFavorites()
  const [closed, setClosed] = useState<ReadonlySet<string>>(new Set())
  const [stop, setStop] = useState('')
  const box = useRef<HTMLElement>(null)
  const treeWidth = useUiStore((s) => s.treeWidth)
  const setTreeWidth = useUiStore((s) => s.setTreeWidth)
  const drag = useRef<{ x: number; width: number } | null>(null)
  const shownWidth = () => box.current!.getBoundingClientRect().width

  const onResizeKey = (e: React.KeyboardEvent) => {
    const step = e.key === 'ArrowLeft' ? -WIDTH_STEP : e.key === 'ArrowRight' ? WIDTH_STEP : 0
    if (step === 0 || e.ctrlKey || e.altKey || e.metaKey) return
    e.preventDefault()
    setTreeWidth(shownWidth() + step)
  }

  // Schlüssel ohne Text, damit der Zustand einen Sprachwechsel übersteht
  const folders = items.length === 0 ? [] : [
    { key: 'favorites', title: t('favorites'), items: favorites },
    ...groupItems(items).map(([title, list]) => ({ key: stableCode(list[0]).split('.').slice(0, 2).join('.'), title, items: list })),
  ]
  const nodeKey = (folder: string, item: CatalogItem) => `${folder}/${stableCode(item)}`
  const visible = folders.flatMap((f) => [f.key, ...(closed.has(f.key) ? [] : f.items.map((item) => nodeKey(f.key, item)))])
  const tabStop = visible.includes(stop) ? stop : visible[0]

  const setOpen = (key: string, open: boolean) => setClosed((cur) => {
    const next = new Set(cur)
    if (open) next.delete(key)
    else next.add(key)
    return next
  })

  const onKeyDown = (e: React.KeyboardEvent) => {
    const target = e.target as HTMLElement
    const key = target.closest<HTMLElement>('[data-row]')?.dataset.row
    if (!key || e.ctrlKey || e.altKey || e.metaKey) return
    const nodes = [...box.current!.querySelectorAll<HTMLElement>('[data-node]')]
    const node = nodes.find((n) => n.dataset.node === key)!
    const at = nodes.indexOf(node)
    const folder = key.split('/')[0]
    const isFolder = key === folder
    const moves: Record<string, () => void> = {
      ArrowDown: () => nodes[at + 1]?.focus(),
      ArrowUp: () => nodes[at - 1]?.focus(),
      Home: () => nodes[0].focus(),
      End: () => nodes[nodes.length - 1].focus(),
      ArrowRight: () => {
        if (!isFolder) node.parentElement!.querySelector<HTMLElement>('.sap-tree-star')?.focus()
        else if (closed.has(key)) setOpen(key, true)
        else nodes[at + 1]?.focus()
      },
      ArrowLeft: () => {
        if (target !== node) node.focus()
        else if (isFolder) setOpen(key, false)
        else nodes.find((n) => n.dataset.node === folder)?.focus()
      },
    }
    if (!Object.hasOwn(moves, e.key)) return
    e.preventDefault()
    moves[e.key]()
  }

  return (
    <>
    <aside className="sap-easyaccess" ref={box} style={treeWidth === null ? undefined : { width: treeWidth }} onKeyDown={onKeyDown} aria-label={t('easyAccess')}>
      <div className="sap-ea-title">{t('easyAccess')}</div>
      <CatalogNote />
      {folders.map((folder) => {
        const open = !closed.has(folder.key)
        return (
          <div key={folder.key}>
            <div data-row={folder.key}>
              <button
                type="button"
                className="sap-tree-node-btn sap-tree-folder"
                aria-expanded={open}
                data-node={folder.key}
                tabIndex={folder.key === tabStop ? 0 : -1}
                onFocus={() => setStop(folder.key)}
                onClick={() => setOpen(folder.key, !open)}
              >
                <span className="sap-tree-caret"><Icon name={open ? 'chevron-down' : 'chevron-right'} /></span>
                <span>{folder.title}</span>
              </button>
            </div>
            {open && (
              <div className="sap-tree-children">
                {folder.items.length === 0 && <p className="sap-ea-note sap-muted">{t('favoritesEmpty')}</p>}
                {folder.items.map((item) => {
                  const key = nodeKey(folder.key, item)
                  const favorite = favorites.includes(item)
                  const label = t(favorite ? 'favoriteRemove' : 'favoriteAdd', { name: item.title })
                  return (
                    <div key={key} className="sap-tree-row" data-row={key}>
                      <button
                        type="button"
                        className={`sap-tree-node-btn sap-tree-leaf${isCode(item, activeCode) ? ' sap-tree-active' : ''}`}
                        title={item.title}
                        data-node={key}
                        tabIndex={key === tabStop ? 0 : -1}
                        onFocus={() => setStop(key)}
                        onClick={() => onStart(item.code)}
                      >
                        <span className="sap-tree-code">{item.code}</span>
                        <span className="sap-tree-desc">{item.title}</span>
                      </button>
                      <button type="button" className="sap-f4-btn sap-tree-star" tabIndex={-1} aria-pressed={favorite} aria-label={label} title={label} onClick={() => toggle(item)}>
                        <Icon name="star" size={12} filled={favorite} />
                      </button>
                    </div>
                  )
                })}
              </div>
            )}
          </div>
        )
      })}
    </aside>
    <div
      className="sap-ea-resize"
      role="separator"
      aria-orientation="vertical"
      aria-label={t('resizeEasyAccess')}
      aria-valuemin={TREE_WIDTH.min}
      aria-valuemax={TREE_WIDTH.max}
      aria-valuenow={treeWidth ?? 280}
      title={t('resizeEasyAccess')}
      tabIndex={0}
      onKeyDown={onResizeKey}
      onDoubleClick={() => setTreeWidth(null)}
      onPointerDown={(e) => {
        if (e.button !== 0) return
        e.preventDefault() // sonst markiert das Ziehen Text
        e.currentTarget.setPointerCapture(e.pointerId)
        drag.current = { x: e.clientX, width: shownWidth() }
      }}
      onPointerMove={(e) => {
        if (drag.current && e.clientX !== drag.current.x) setTreeWidth(drag.current.width + e.clientX - drag.current.x)
      }}
      onLostPointerCapture={() => { drag.current = null }}
    />
    </>
  )
}
