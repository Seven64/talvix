// Export: Inhalt von CSV, Zwischenablage und XLSX samt Schutz vor eingeschleusten Formeln.
import { describe, expect, it } from 'vitest'
import type { TableColumn } from '@shared/types'
import { fileName, toCsv, toTsv, toXlsx } from './gridExport'

const columns: TableColumn[] = [
  { field: 'text', header: 'Text', type: 'CHAR' },
  { field: 'amount', header: '=Betrag', type: 'DEC' },
  { field: 'date', header: 'Datum', type: 'DATS' },
  { field: 'key', header: 'Schlüssel', type: 'NUMC' },
  { field: 'state', header: 'Status', type: 'SELECT', options: [{ value: 'A', text: 'Offen; neu' }] },
]
const rows = [
  ['=1+1', '-12,50', '20260131', '007', 'A'],
  ['+49 89', '1234,5', '', '42', ''],
  ['@SUM(A1)', '=2', '18991231', '', ''],
  ['Größe "L"\r\nzwei', '12345678901234567,89', 'morgen', '', ''],
  ['\tx', '', '', '', ''],
  ['-5', '', '', '', ''],
  ['-cmd', '', '', '', ''],
]
const data = { rows, columns, indices: rows.map((_, i) => i), cols: [0, 1, 2, 3, 4] }

describe('CSV', () => {
  it('BOM, Semikolon, Anführungszeichen; Formeln entschärft, negative Zahlen bleiben Zahlen', () => {
    expect(toCsv(data)).toBe('\uFEFF' + [
      `Text;'=Betrag;Datum;Schlüssel;Status`,
      `'=1+1;-12,50;31.01.2026;007;"Offen; neu"`,
      `'+49 89;1234,5;;42;`,
      `'@SUM(A1);'=2;31.12.1899;;`,
      `"Größe ""L""\r\nzwei";12345678901234567,89;morgen;;`,
      `"'\tx";;;;`,
      `-5;;;;`,
      `'-cmd;;;;`,
    ].join('\r\n') + '\r\n')
  })

  it('nennt die Währung aus dem Maskenkopf in der Überschrift der Beträge', () => {
    expect(toCsv({ ...data, indices: [], cols: [0, 1], currency: 'EUR' })).toBe(`\uFEFFText;'=Betrag (EUR)\r\n`)
    expect(unzip(toXlsx({ ...data, indices: [], currency: 'EUR' }, 'x'))['xl/worksheets/sheet1.xml']).toContain('>=Betrag (EUR)</t>')
  })

  it('nur sichtbare Spalten und Zeilen in Anzeigereihenfolge', () => {
    expect(toCsv({ ...data, indices: [1, 0], cols: [3, 0] })).toBe(`\uFEFFSchlüssel;Text\r\n42;'+49 89\r\n007;'=1+1\r\n`)
  })
})

it('Zwischenablage: Tab-getrennt, Umbrüche in Zellen werden Leerzeichen', () => {
  expect(toTsv({ ...data, indices: [3, 0], cols: [0, 1] })).toBe('Größe "L" zwei\t12345678901234567,89\r\n=1+1\t-12,50')
})

/** Liest ein ZIP ohne Kompression über sein Inhaltsverzeichnis. */
function unzip(bytes: Uint8Array): Record<string, string> {
  const view = new DataView(bytes.buffer, bytes.byteOffset)
  const text = (from: number, length: number) => new TextDecoder().decode(bytes.slice(from, from + length))
  const end = bytes.length - 22
  expect(view.getUint32(end, true)).toBe(0x06054b50)
  const files: Record<string, string> = {}
  let at = view.getUint32(end + 16, true)
  for (let i = 0; i < view.getUint16(end + 10, true); i++) {
    const size = view.getUint32(at + 20, true), nameLength = view.getUint16(at + 28, true), local = view.getUint32(at + 42, true)
    files[text(at + 46, nameLength)] = text(local + 30 + view.getUint16(local + 26, true), size)
    at += 46 + nameLength
  }
  return files
}

describe('XLSX', () => {
  const files = unzip(toXlsx(data, 'Salden: [EUR]/Haus & Hof'))
  const parse = (name: string) => new DOMParser().parseFromString(files[name], 'application/xml')
  const sheet = parse('xl/worksheets/sheet1.xml')
  const cell = (ref: string) => sheet.querySelector(`c[r="${ref}"]`)

  it('alle Teile sind wohlgeformt, der Blattname ist zulässig', () => {
    expect(Object.keys(files)).toHaveLength(6)
    for (const name of Object.keys(files)) expect(parse(name).querySelector('parsererror'), name).toBeNull()
    expect(parse('xl/workbook.xml').querySelector('sheet')?.getAttribute('name')).toBe('Salden   EUR  Haus & Hof')
  })

  it('Zahlen und Daten sind echte Werte', () => {
    expect(cell('B2')?.outerHTML).toContain('<v>-12.50</v>')
    expect(cell('B2')?.hasAttribute('t')).toBe(false)
    expect(cell('B3')?.querySelector('v')?.textContent).toBe('1234.5')
    expect(cell('C2')?.querySelector('v')?.textContent).toBe('46053') // 31.01.2026
    expect(cell('D3')?.querySelector('v')?.textContent).toBe('42')
  })

  it('alles andere ist Text: Formeln, Schlüssel mit führender Null, zu lange Zahlen, alte Daten', () => {
    expect(sheet.querySelector('f')).toBeNull()
    for (const [ref, text] of [['A2', '=1+1'], ['D2', '007'], ['B4', '=2'], ['B5', '12345678901234567,89'], ['C4', '31.12.1899'], ['E2', 'Offen; neu'], ['A5', 'Größe "L"\r\nzwei']]) {
      expect(cell(ref)?.getAttribute('t'), ref).toBe('inlineStr')
      expect(cell(ref)?.querySelector('t')?.textContent, ref).toBe(text)
    }
    expect(cell('E3')).toBeNull()
  })

  it('entfernt Zeichen, die XML verbietet', () => {
    const one = unzip(toXlsx({ rows: [['a\u0000\u000Bb\uD800<']], columns, indices: [0], cols: [0] }, ''))
    expect(one['xl/worksheets/sheet1.xml']).toContain('>ab&lt;</t>')
  })
})

it('Dateiname ohne verbotene Zeichen', () => {
  expect(fileName('Offen: a/b', 'csv', new Date(2026, 0, 5))).toBe('Offen a b 2026-01-05.csv')
})
