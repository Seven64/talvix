// Umwandlung zwischen Vertragswerten (Text, JJJJMMTT, Dezimalkomma) und Anzeige.
import type { ValueOption } from '@shared/types'

export const asText = (v: unknown): string => (v == null ? '' : String(v))

export const isNumeric = (type: string): boolean => /^(NUMC|DEC|CURR|QUAN|INT[1248]|FLTP|DF(16|34)_DEC)$/.test(type)

/** Zahlentypen, die nur aus Ziffern bestehen. */
export const isInteger = (type: string): boolean => /^(NUMC|INT[1248])$/.test(type)

/**
 * Behält aus einer Eingabe nur, was der Server als Zahl annimmt: 1234,5 / 1234.5 / 1.234,50, ohne Vorzeichen.
 * Liest von links nach rechts, damit auch halb getippte Zahlen und die Cursorposition stimmen.
 */
export function filterNumber(type: string, input: string, decimals = 0): string {
  if (isInteger(type)) return input.replace(/\D/g, '')
  // Eingefügtes „1,234.50" ist eindeutig; ohne diesen Schritt würde daraus 1,23.
  const text = /^\D*\d{1,3}(,\d{3})+\.\d+\D*$/.test(input) ? input.replace(/,/g, '') : input
  const max = decimals > 0 ? decimals : Infinity
  let out = ''
  for (const ch of text) {
    const [whole, fraction] = out.split(',')
    const groups = whole.split('.')
    const last = groups[groups.length - 1].length
    const thousands = /^[1-9]\d{0,2}(\.\d{3})+$/.test(whole)
    if (ch >= '0' && ch <= '9') {
      // Ein einzelner Punkt kann noch zum Tausenderpunkt werden (1.234,50): dort sind drei Ziffern möglich.
      const room = fraction !== undefined ? max - fraction.length
        : groups.length === 1 ? 1
          : groups.length > 2 ? 3 - last
            : Math.max(max, /^[1-9]\d{0,2}$/.test(groups[0]) ? 3 : 0) - last
      if (room > 0) out += ch
    } else if (fraction === undefined && (ch === ',' || ch === '.') && (groups.length === 1 || thousands)) {
      out += ch
    }
  }
  return out
}

/** JJJJMMTT, JJJJ-MM-TT oder TT.MM.JJJJ → JJJJ-MM-TT; alles andere → ''. */
export function isoDate(v: unknown): string {
  const text = asText(v).trim()
  const ymd = /^(\d{4})-?(\d{2})-?(\d{2})$/.exec(text)
  if (ymd) return ymd[1] === '0000' ? '' : `${ymd[1]}-${ymd[2]}-${ymd[3]}`
  const dmy = /^(\d{2})\.(\d{2})\.(\d{4})$/.exec(text)
  return dmy ? `${dmy[3]}-${dmy[2]}-${dmy[1]}` : ''
}

/** Anzeigetext für schreibgeschützte Felder und Zellen. */
export function displayText(type: string, v: unknown, options?: ValueOption[]): string {
  const text = asText(v)
  const option = options?.find((o) => o.value === text)
  if (option) return option.text
  if (type === 'DATS') {
    const iso = isoDate(text)
    if (iso) return iso.split('-').reverse().join('.')
  }
  return text
}

/** Liest „1.234,50", „1234,5" und „1234.5"; sonst null. */
export function parseNumber(v: unknown): number | null {
  const text = asText(v).trim()
  const n = Number(text.includes(',') ? text.replace(/\./g, '').replace(',', '.') : text)
  return text === '' || Number.isNaN(n) ? null : n
}

/** JJJJ-MM-TT → TT.MM.JJJJ */
export const dateText = (iso: string): string => iso.split('-').reverse().join('.')

/** Prüft, ob es das Datum (JJJJ-MM-TT) im Kalender gibt. */
export function realDate(iso: string): boolean {
  const d = new Date(`${iso}T00:00:00Z`)
  return iso !== '' && !Number.isNaN(d.getTime()) && d.toISOString().slice(0, 10) === iso
}

/** Eingabe eines Datumsfelds: nur Ziffern und Punkte, Punkte werden beim Tippen ergänzt. */
export function filterDate(input: string, before = ''): string {
  const pasted = isoDate(input)
  if (realDate(pasted)) return dateText(pasted)
  const text = input.replace(/[/\-,]/g, '.').replace(/[^\d.]/g, '').replace(/\.{2,}/g, '.').replace(/^\./, '')
  if (text.length <= before.length) return text // beim Löschen nichts ergänzen
  return text.replace(/^(\d{2})(\d)/, '$1.$2').replace(/^(\d{1,2}\.\d{2})(\d)/, '$1.$2')
    .replace(/^(\d{1,2}\.\d{1,2}\.\d{4}).*$/, '$1').replace(/^(\d)\.(?=\d{1,2}\.\d{4}$)/, '0$1.').replace(/^(\d{2})\.(\d)\.(?=\d{4}$)/, '$1.0$2.')
}
