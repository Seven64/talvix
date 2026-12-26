// Belegfluss: zeichnet doc_flow mit den Zeilen der Tabelle DOC_FLOW als ruhige, verbundene Folge von Belegen.
// Jeder Beleg hängt an seinem letzten Vorgänger; weitere Vorgänger und Stornos nennt der Text.
// Zeilennummern bleiben die des Servers, Öffnen sendet PICK. Die Tabelle ist die gleichwertige Alternative.
import React, { useMemo, useRef, useState } from 'react'
import type { DocFlow, TableControl } from '@shared/types'
import { useT } from '../i18n'
import { asText, displayText } from './format'
import { Icon, type IconName } from './Icon'

export const FLOW_TABLE = 'DOC_FLOW'

export interface FlowDoc {
  row: number
  kind: string
  number: string
  title: string
  date: string
  status: string
  amount: string
  tone: string
  depth: number
  /** Je Ebene über dem Beleg: läuft die Linie weiter, zweigt sie hier ab oder endet sie hier? */
  rails: ('' | 'through' | 'branch' | 'end')[]
  hasChildren: boolean
  /** Zeile des Belegs, den dieser storniert */
  reverses: number | null
  /** Weitere Vorgänger neben dem, an dem er hängt */
  also: number[]
}

/** Reihenfolge zum Anzeigen: jeder Beleg unter seinem Vorgänger, Buchungsbelege vor den Folgebelegen. */
export function layoutFlow(control: TableControl, flow: DocFlow): FlowDoc[] {
  const col = (field: string) => control.columns.findIndex((c) => c.field === field)
  const [kind, number, title, date, status, amount, currency] = ['KIND', 'NUMBER', 'TITLE', 'DATE', 'STATUS', 'AMOUNT', 'CURRENCY'].map(col)
  const cell = (row: number, at: number) => (at < 0 ? '' : asText(control.rows[row][at]))
  const count = control.rows.length
  const isPosting = (row: number) => cell(row, number).includes('/') // „Nummer/Jahr“ tragen nur Buchungsbelege

  // Vorgänger stehen beim Server immer weiter oben; anderes wäre ein Kreis und würde nie gezeichnet.
  const before: number[][] = Array.from({ length: count }, () => [])
  for (const [from, to] of flow.edges) if (from >= 0 && from < to && to < count) before[to].push(from)

  const parent = before.map((list) => {
    const documents = list.filter((row) => !isPosting(row))
    return list.length === 0 ? null : Math.max(...(documents.length > 0 ? documents : list))
  })
  const childrenOf = (row: number | null) => parent.flatMap((p, i) => (p === row ? [i] : []))
    .sort((a, b) => Number(isPosting(b)) - Number(isPosting(a)) || a - b)

  const docs: FlowDoc[] = []
  const place = (row: number, depth: number, rails: FlowDoc['rails']) => {
    const children = childrenOf(row)
    const tone = flow.tones[row] ?? ''
    const reverses = before[row].find((p) => tone === '' && flow.tones[p] === 'E' && cell(p, kind) === cell(row, kind)) ?? null
    docs.push({
      row, depth, rails, tone, reverses,
      kind: cell(row, kind), number: cell(row, number), title: cell(row, title), status: cell(row, status),
      date: displayText('DATS', cell(row, date)), amount: `${cell(row, amount)} ${cell(row, currency)}`.trim(),
      hasChildren: children.length > 0,
      also: before[row].filter((p) => p !== parent[row] && p !== reverses),
    })
    children.forEach((child, i) => {
      const last = i === children.length - 1
      // Die eigene Verzweigung wird für die Zeilen darunter zur durchgehenden oder leeren Linie.
      const above = rails.map((r): FlowDoc['rails'][number] => (r === 'branch' || r === 'through' ? 'through' : ''))
      place(child, depth + 1, [...above, last ? 'end' : 'branch'])
    })
  }
  childrenOf(null).forEach((root) => place(root, 0, []))
  return docs
}

const TONE_ICON: Record<string, IconName> = { S: 'check', W: 'circle', E: 'close' }

export const DocFlowView: React.FC<{
  control: TableControl
  flow: DocFlow
  busy: boolean
  onPick: (row: number) => void
}> = ({ control, flow, busy, onPick }) => {
  const t = useT()
  const docs = useMemo(() => layoutFlow(control, flow), [control, flow])
  const [active, setActive] = useState(() => Math.max(0, docs.findIndex((d) => d.row === flow.current)))
  const list = useRef<HTMLUListElement>(null)
  const current = docs.find((d) => d.row === flow.current)
  const cellNumber = (row: number) => docs.find((d) => d.row === row)?.number ?? ''
  const nameOf = (row: number) => { const d = docs.find((x) => x.row === row); return d ? `${d.kind} ${d.number}` : '' }
  const stop = Math.min(active, docs.length - 1)

  const onKeyDown = (e: React.KeyboardEvent, at: number) => {
    if (e.ctrlKey || e.altKey || e.metaKey) return
    const steps: Record<string, number> = { ArrowDown: at + 1, ArrowUp: at - 1, Home: 0, End: docs.length - 1 }
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault()
      if (!busy) onPick(docs[at].row)
    } else if (Object.hasOwn(steps, e.key)) {
      e.preventDefault()
      list.current?.querySelectorAll<HTMLElement>('[role="treeitem"]')[steps[e.key]]?.focus()
    }
  }

  return (
    <div className="sap-flow">
      {current && (
        <div className="sap-flow-hero">
          <div className="sap-flow-value">{current.amount}</div>
          <div className="sap-muted">{[current.title, `${current.kind} ${current.number}`].filter(Boolean).join(' · ')}</div>
        </div>
      )}
      <ul ref={list} role="tree" aria-label={t('flowSteps')} aria-describedby="flow-hint" className="sap-flow-list">
        {docs.map((d, i) => {
          const isCurrent = d.row === flow.current
          const notes = [
            d.title !== current?.title && d.title,
            d.reverses !== null && !d.title.includes(cellNumber(d.reverses)) && t('flowReverses', { document: nameOf(d.reverses) }),
            d.also.length > 0 && t('flowAlso', { documents: d.also.map(nameOf).join(', ') }),
          ].filter(Boolean)
          return (
            <li
              key={d.row}
              role="treeitem"
              aria-level={d.depth + 1}
              aria-current={isCurrent || undefined}
              aria-selected={i === stop}
              tabIndex={i === stop ? 0 : -1}
              className="sap-flow-row"
              data-tone={d.tone || 'none'}
              style={{ '--i': Math.min(i, 12) } as React.CSSProperties}
              onFocus={() => setActive(i)}
              onKeyDown={(e) => onKeyDown(e, i)}
              onClick={() => { if (!busy) onPick(d.row) }}
            >
              {d.rails.map((rail, level) => <span key={level} className="sap-flow-rail" data-rail={rail} aria-hidden="true" />)}
              <span className="sap-flow-mark" data-open={d.hasChildren || undefined} aria-hidden="true">
                <Icon name={d.reverses !== null ? 'undo' : TONE_ICON[d.tone] ?? 'circle'} size={14} />
              </span>
              <span className="sap-flow-body">
                <span className="sap-flow-main">
                  <span className="sap-flow-name">
                    <span>{d.kind}</span> <span className="sap-mono">{d.number}</span>
                    {isCurrent && <span className="sap-flow-here">{t('flowCurrent')}</span>}
                  </span>
                  {notes.length > 0 && <span className="sap-flow-note">{notes.join(' · ')}</span>}
                </span>
                <span className="sap-flow-date">{d.date}</span>
                <span className="sap-flow-status">{d.status}</span>
                <span className="sap-flow-amount">{d.amount}</span>
              </span>
            </li>
          )
        })}
      </ul>
      <p id="flow-hint" className="sap-help-info sap-no-print">{t('flowHint')}</p>
    </div>
  )
}
