// Exakte Dezimalzahlen für Beträge und Mengen: ganzzahliges Vielfaches von 10^-scale, nie Gleitkomma.
import { asText } from '../format'

export interface Decimal { n: bigint; scale: number }

/**
 * Liest die Schreibweisen des Servers: 1234,5 / 1234.5 / 1.234,50 / 1.234.567, mit Vorzeichen.
 * Ein einzelner Punkt ist wie am Server immer das Dezimalzeichen. Alles andere ergibt null.
 */
export function parseDecimal(v: unknown): Decimal | null {
  const text = asText(v).trim().replace(/^\u2212/, '-')
  const m = /^([+-]?)(\d*|\d{1,3}(?:\.\d{3})+),(\d*)$/.exec(text)
    ?? /^([+-]?)(\d*)(?:\.(\d*))?$/.exec(text)
    ?? /^([+-]?)(\d{1,3}(?:\.\d{3}){2,})$/.exec(text)
  if (!m) return null
  const fraction = m[3] ?? ''
  const digits = m[2].replace(/\./g, '') + fraction
  if (digits === '') return null
  const n = BigInt(digits)
  return { n: m[1] === '-' ? -n : n, scale: fraction.length }
}

export const atScale = (d: Decimal, scale: number): bigint => d.n * 10n ** BigInt(scale - d.scale)

export function compareDecimal(a: Decimal, b: Decimal): number {
  const scale = Math.max(a.scale, b.scale)
  const x = atScale(a, scale), y = atScale(b, scale)
  return x < y ? -1 : x > y ? 1 : 0
}

export function addDecimal(a: Decimal, b: Decimal): Decimal {
  const scale = Math.max(a.scale, b.scale)
  return { n: atScale(a, scale) + atScale(b, scale), scale }
}

/** Schreibweise wie in den Zellen: ohne Tausenderpunkte, Dezimalkomma (für Dateien mit Punkt). */
export function formatDecimal({ n, scale }: Decimal, separator = ','): string {
  const digits = String(n < 0n ? -n : n).padStart(scale + 1, '0')
  const cut = digits.length - scale
  return (n < 0n ? '-' : '') + digits.slice(0, cut) + (scale > 0 ? separator + digits.slice(cut) : '')
}
