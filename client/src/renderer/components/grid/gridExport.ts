// Ausgabe der sichtbaren Daten: CSV, XLSX (kleiner eigener Schreiber) und Zwischenablage.
import type { TableColumn } from '@shared/types'
import { asText, displayText, isNumeric, isoDate, realDate } from '../format'
import { defaultWidth, exportHeader, type Rows } from './gridModel'
import { formatDecimal, parseDecimal } from './decimal'

export interface ExportData {
  rows: Rows
  /** Serverindizes der Zeilen in Anzeigereihenfolge */
  indices: number[]
  columns: TableColumn[]
  /** Sichtbare Spalten in Anzeigereihenfolge */
  cols: number[]
  /** Währung aus dem Maskenkopf, falls sie für die Tabelle gilt */
  currency?: string
}

/** Texte, die eine Tabellenkalkulation als Formel lesen würde. */
const RISKY = /^[=+\-@\t\r\n]/
const NEGATIVE = /^-(\d+|\d{1,3}(\.\d{3})+)([.,]\d+)?$/

const isNumberCell = (c: TableColumn, v: unknown) => isNumeric(c.type) && !c.options?.length && parseDecimal(v) !== null

// --- CSV ---

const quoted = (text: string) => (/[;"\r\n\t]/.test(text) ? `"${text.replace(/"/g, '""')}"` : text)
const safeText = (text: string) => (RISKY.test(text) && !NEGATIVE.test(text) ? `'${text}` : text)

/** UTF-8 mit BOM und Semikolon, damit Excel die Datei per Doppelklick richtig öffnet. */
export function toCsv({ rows, indices, columns, cols, currency = '' }: ExportData): string {
  const lines = [
    cols.map((col) => quoted(safeText(exportHeader(columns[col], currency)))),
    ...indices.map((index) => cols.map((col) => {
      const c = columns[col], value = rows[index][col]
      return quoted(isNumberCell(c, value) ? asText(value).trim() : safeText(displayText(c.type, value, c.options)))
    })),
  ]
  return '\uFEFF' + lines.map((line) => line.join(';') + '\r\n').join('')
}

// --- Zwischenablage ---

/** Tab-getrennter Text; Tabs und Umbrüche in Zellen würden das Raster verschieben. */
export const toTsv = ({ rows, indices, columns, cols }: ExportData): string =>
  indices.map((index) => cols.map((col) =>
    displayText(columns[col].type, rows[index][col], columns[col].options).replace(/[\t\r\n]+/g, ' ')).join('\t')).join('\r\n')

/**
 * Kopiert über das copy-Ereignis: Das geht ohne Berechtigung, die Desktop-App lehnt alle Berechtigungen ab.
 */
export async function copyText(text: string): Promise<boolean> {
  let done = false
  const onCopy = (e: ClipboardEvent) => {
    e.clipboardData?.setData('text/plain', text)
    e.preventDefault()
    e.stopImmediatePropagation()
    done = !!e.clipboardData
  }
  document.addEventListener('copy', onCopy, true)
  try { document.execCommand?.('copy') } finally { document.removeEventListener('copy', onCopy, true) }
  if (done) return true
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    return false
  }
}

// --- XLSX ---

const encoder = new TextEncoder()

const CRC = Uint32Array.from({ length: 256 }, (_, n) => {
  let c = n
  for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
  return c
})
function crc32(data: Uint8Array): number {
  let c = 0xffffffff
  for (const byte of data) c = CRC[(c ^ byte) & 0xff] ^ (c >>> 8)
  return (c ^ 0xffffffff) >>> 0
}

/** ZIP ohne Kompression. */
export function zip(files: Record<string, string>): Uint8Array<ArrayBuffer> {
  const parts: Uint8Array[] = []
  const directory: Uint8Array[] = []
  let offset = 0
  const record = (length: number, fields: [number, number, 2 | 4][], name: Uint8Array) => {
    const bytes = new Uint8Array(length + name.length)
    const view = new DataView(bytes.buffer)
    for (const [at, value, size] of fields) {
      if (size === 2) view.setUint16(at, value, true)
      else view.setUint32(at, value, true)
    }
    bytes.set(name, length)
    return bytes
  }
  for (const [path, content] of Object.entries(files)) {
    const name = encoder.encode(path), data = encoder.encode(content), crc = crc32(data)
    // Version 2.0, UTF-8-Namen, gespeichert, festes Datum 1.1.1980
    const common = (at: number): [number, number, 2 | 4][] => [
      [at, 20, 2], [at + 2, 0x0800, 2], [at + 4, 0, 2], [at + 6, 0, 2], [at + 8, 0x21, 2],
      [at + 10, crc, 4], [at + 14, data.length, 4], [at + 18, data.length, 4], [at + 22, name.length, 2],
    ]
    const local = record(30, [[0, 0x04034b50, 4], ...common(4)], name)
    directory.push(record(46, [[0, 0x02014b50, 4], [4, 20, 2], ...common(6), [42, offset, 4]], name))
    parts.push(local, data)
    offset += local.length + data.length
  }
  const size = directory.reduce((sum, d) => sum + d.length, 0)
  const end = record(22, [[0, 0x06054b50, 4], [8, directory.length, 2], [10, directory.length, 2], [12, size, 4], [16, offset, 4]], new Uint8Array())
  const out = new Uint8Array(offset + size + end.length)
  let at = 0
  for (const part of [...parts, ...directory, end]) { out.set(part, at); at += part.length }
  return out
}

const ENTITIES: Record<string, string> = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', '\r': '&#13;' }
const xml = (text: string) => text
  // In XML 1.0 verbotene Zeichen, auch einzelne Surrogate
  .replace(/[^\t\n\r\u0020-\uD7FF\uE000-\uFFFD\u{10000}-\u{10FFFF}]/gu, '')
  .replace(/[&<>"\r]/g, (ch) => ENTITIES[ch])

function columnName(i: number): string {
  let name = ''
  for (let n = i + 1; n > 0; n = Math.floor((n - 1) / 26)) name = String.fromCharCode(65 + ((n - 1) % 26)) + name
  return name
}

/** Tage seit dem 30.12.1899; vor dem 1.3.1900 zählt Excel falsch, dort bleibt das Datum Text. */
function serialDate(iso: string): number | null {
  const days = (Date.parse(`${iso}T00:00:00Z`) - Date.UTC(1899, 11, 30)) / 86_400_000
  return days >= 61 ? days : null
}

const MAX_TEXT = 32_767 // Obergrenze einer Excel-Zelle
const MAX_DIGITS = 15 // genauer rechnet Excel nicht, längere Zahlen bleiben Text
const MAX_SCALE = 15
// Formatnummern in styles.xml: 0 Text, 1 Kopf, 2 Datum, 3 Text mit Formelzeichen, ab 4 Zahlen mit 0…15 Nachkommastellen
const STYLE = { text: 0, head: 1, date: 2, literal: 3, number: 4 }

function sheetName(title: string): string {
  const name = title.replace(/[[\]:*?/\\]/g, ' ').replace(/\p{Cc}/gu, '').trim().slice(0, 31).replace(/^'+|'+$/g, '').trim()
  return name || 'TALVIX'
}

const HEAD = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>\n'
const MAIN = 'http://schemas.openxmlformats.org/spreadsheetml/2006/main'
const RELS = 'http://schemas.openxmlformats.org/officeDocument/2006/relationships'
const PACKAGE = 'http://schemas.openxmlformats.org/package/2006'
const TYPES = 'application/vnd.openxmlformats-officedocument.spreadsheetml'
export const XLSX_MIME = `${TYPES}.sheet`

function stylesXml(): string {
  const scales = Array.from({ length: MAX_SCALE + 1 }, (_, i) => i)
  const formats = scales.map((s) => `<numFmt numFmtId="${200 + s}" formatCode="#,##0${s ? '.' + '0'.repeat(s) : ''}"/>`).join('')
  const xf = (attributes: string) => `<xf borderId="0" fillId="0" xfId="0" ${attributes}/>`
  return `${HEAD}<styleSheet xmlns="${MAIN}"><numFmts count="${scales.length + 1}"><numFmt numFmtId="199" formatCode="dd\\.mm\\.yyyy"/>${formats}</numFmts>`
    + '<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>'
    + '<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>'
    + '<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>'
    + '<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>'
    + `<cellXfs count="${STYLE.number + scales.length}">`
    + xf('numFmtId="0" fontId="0"') + xf('numFmtId="0" fontId="1" applyFont="1"')
    + xf('numFmtId="199" fontId="0" applyNumberFormat="1"') + xf('numFmtId="0" fontId="0" quotePrefix="1"')
    + scales.map((s) => xf(`numFmtId="${200 + s}" fontId="0" applyNumberFormat="1"`)).join('')
    + '</cellXfs><cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>'
}

/** Eine Tabelle mit Kopfzeile; Zahlen und Daten sind echte Zellwerte, alles andere ist Text und nie Formel. */
export function toXlsx({ rows, indices, columns, cols, currency = '' }: ExportData, title: string): Uint8Array<ArrayBuffer> {
  const textCell = (ref: string, text: string, style: number) =>
    `<c r="${ref}" s="${style}" t="inlineStr"><is><t xml:space="preserve">${xml(text.slice(0, MAX_TEXT))}</t></is></c>`
  const cell = (ref: string, c: TableColumn, value: unknown): string => {
    const text = displayText(c.type, value, c.options)
    if (text === '') return ''
    if (isNumberCell(c, value)) {
      const d = parseDecimal(value)!
      const digits = String(d.n < 0n ? -d.n : d.n)
      // Führende Nullen gehören zu Schlüsseln (NUMC), nicht zu Zahlen.
      if (digits.length <= MAX_DIGITS && d.scale <= MAX_SCALE && !/^0\d/.test(asText(value).trim())) {
        return `<c r="${ref}" s="${STYLE.number + d.scale}"><v>${formatDecimal(d, '.')}</v></c>`
      }
    }
    const iso = c.type === 'DATS' && !c.options?.length ? isoDate(value) : ''
    const days = realDate(iso) ? serialDate(iso) : null
    if (days !== null) return `<c r="${ref}" s="${STYLE.date}"><v>${days}</v></c>`
    return textCell(ref, text, RISKY.test(text) ? STYLE.literal : STYLE.text)
  }
  const range = `A1:${columnName(cols.length - 1)}${indices.length + 1}`
  const name = sheetName(title)
  const sheet = [
    `${HEAD}<worksheet xmlns="${MAIN}"><dimension ref="${range}"/>`,
    '<sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>',
    `<cols>${cols.map((col, i) => `<col min="${i + 1}" max="${i + 1}" width="${Math.max(8, Math.round(defaultWidth(columns[col]) / 7))}" customWidth="1"/>`).join('')}</cols>`,
    `<sheetData><row r="1">${cols.map((col, i) => textCell(`${columnName(i)}1`, exportHeader(columns[col], currency), STYLE.head)).join('')}</row>`,
    ...indices.map((index, r) => `<row r="${r + 2}">${cols.map((col, i) => cell(`${columnName(i)}${r + 2}`, columns[col], rows[index][col])).join('')}</row>`),
    `</sheetData><autoFilter ref="${range}"/></worksheet>`,
  ].join('')
  return zip({
    '[Content_Types].xml': `${HEAD}<Types xmlns="${PACKAGE}/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>`
      + `<Override PartName="/xl/workbook.xml" ContentType="${TYPES}.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="${TYPES}.worksheet+xml"/>`
      + `<Override PartName="/xl/styles.xml" ContentType="${TYPES}.styles+xml"/></Types>`,
    '_rels/.rels': `${HEAD}<Relationships xmlns="${PACKAGE}/relationships"><Relationship Id="rId1" Type="${RELS}/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
    'xl/workbook.xml': `${HEAD}<workbook xmlns="${MAIN}" xmlns:r="${RELS}"><sheets><sheet name="${xml(name)}" sheetId="1" r:id="rId1"/></sheets></workbook>`,
    'xl/_rels/workbook.xml.rels': `${HEAD}<Relationships xmlns="${PACKAGE}/relationships"><Relationship Id="rId1" Type="${RELS}/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="${RELS}/styles" Target="styles.xml"/></Relationships>`,
    'xl/styles.xml': stylesXml(),
    'xl/worksheets/sheet1.xml': sheet,
  })
}

// --- Datei ---

export function fileName(title: string, extension: string, now = new Date()): string {
  const day = [now.getFullYear(), now.getMonth() + 1, now.getDate()].map((n) => String(n).padStart(2, '0')).join('-')
  const base = title.replace(/[<>:"/\\|?*]/g, ' ').replace(/\p{Cc}/gu, '').replace(/\s+/g, ' ').trim().slice(0, 80)
  return `${base || 'TALVIX'} ${day}.${extension}`
}

export function downloadFile(name: string, content: BlobPart, mime: string): void {
  const url = URL.createObjectURL(new Blob([content], { type: mime }))
  const a = document.createElement('a')
  a.href = url
  a.download = name
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
}
