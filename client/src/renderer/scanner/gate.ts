// Entscheidet, wann ein im Bild gesehener Code zählt.

/** So lange muss ein Code aus dem Bild sein, bis er wieder zählt. Kürzer zählte Unschärfe beim Halten doppelt. */
export const GAP_MS = 1200

/** Ein Code zählt nach zwei gleichen Lesungen und erst wieder, wenn er kurz aus dem Bild war. */
export function scanGate(gap = GAP_MS) {
  let candidate = ''
  let counted = ''
  let seenAt = 0
  return {
    see(code: string | null, now: number): string | null {
      if (counted && now - seenAt > gap) counted = ''
      if (!code) return null
      if (code === counted) {
        seenAt = now
        return null
      }
      if (code !== candidate) {
        candidate = code
        return null
      }
      candidate = ''
      counted = code
      seenAt = now
      return code
    },
    /** Während einer Buchung wird nicht gelesen; die Pause gilt nicht als „aus dem Bild“. */
    hold(now: number) { seenAt = now },
  }
}
