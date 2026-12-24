// Anordnung des Belegflusses: Reihenfolge, Verzweigungen, Stornos, mehrere Vorgänger.
import { describe, expect, it } from 'vitest'
import { layoutFlow } from './DocFlow'

const FIELDS = ['KIND', 'NUMBER', 'TITLE', 'DATE', 'STATUS', 'AMOUNT', 'CURRENCY']
const control = (docs: [string, string][]) => ({
  name: 'DOC_FLOW',
  columns: FIELDS.map((field) => ({ field, header: field, type: 'CHAR' })),
  rows: docs.map(([kind, number]) => [kind, number, 'Muster', '20260131', 'Status', '1,00', 'EUR']),
})
const show = (docs: ReturnType<typeof layoutFlow>) => docs.map((d) => `${'  '.repeat(d.depth)}${d.number}`)

describe('layoutFlow', () => {
  // Bestellung, Wareneingang mit Storno, zweiter und dritter Wareneingang, gemeinsame Rechnung, Buchungen
  const table = control([['Bestellung', '45'], ['Wareneingang', '50'], ['Wareneingang', '51'], ['Wareneingang', '52'], ['Wareneingang', '53'],
    ['Eingangsrechnung', '60'], ['Buchungsbeleg', '1/2026'], ['Buchungsbeleg', '2/2026'], ['Buchungsbeleg', '3/2026']])
  const flow = {
    current: 0,
    edges: [[0, 1], [1, 2], [0, 3], [0, 4], [3, 5], [4, 5], [1, 6], [2, 7], [6, 7], [5, 8]] as [number, number][],
    tones: ['W', 'E', '', 'S', 'S', 'S', 'E', '', 'S'],
  }
  const docs = layoutFlow(table, flow)

  it('stellt jeden Beleg genau einmal unter seinen Vorgänger, Buchungen zuerst', () => {
    expect(show(docs)).toEqual(['45', '  50', '    1/2026', '    51', '      2/2026', '  52', '  53', '    60', '      3/2026'])
  })

  it('benennt Stornos und weitere Vorgänger', () => {
    expect(docs.filter((d) => d.reverses !== null).map((d) => [d.row, d.reverses])).toEqual([[2, 1], [7, 6]])
    expect(docs.find((d) => d.row === 5)).toMatchObject({ also: [3], amount: '1,00 EUR', date: '31.01.2026' })
  })

  it('zeichnet Linien nur, wo es weitergeht', () => {
    expect(docs.map((d) => d.rails)).toEqual([[], ['branch'], ['through', 'branch'], ['through', 'end'], ['through', '', 'end'],
      ['branch'], ['end'], ['', 'end'], ['', '', 'end']])
  })

  it('verkraftet unbekannte Zeilen, Kreise und fehlende Töne', () => {
    expect(show(layoutFlow(control([['A', '1'], ['B', '2']]), { current: 9, edges: [[1, 0], [0, 7], [1, 1]], tones: [] }))).toEqual(['1', '2'])
  })
})
