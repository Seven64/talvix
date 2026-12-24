// Talvix-Logo (Portal + Knoten-Schlüsselloch), Geometrie aus client/branding/logo/icon.svg.
// In der Oberfläche immer einfarbig (Mono-Variante): Der Akzent gehört der Bedienung.

interface MarkProps {
  size?: number
}

/** Reines Zeichen (Portalbogen + Knoten-Schlüsselloch) */
export function TalvixMark({ size = 24 }: MarkProps) {
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" role="img" aria-label="Talvix" style={{ display: 'block', flex: 'none' }}>
      <path d="M15 53 V29 a17 17 0 0 1 34 0 V53" fill="none" stroke="currentColor" strokeWidth="6" />
      <circle cx="32" cy="30" r="6" fill="currentColor" />
      <path d="M32 36 V45" stroke="currentColor" strokeWidth="5" strokeLinecap="round" fill="none" />
    </svg>
  )
}

// Wortmarke daneben
export function TalvixLogo({ size = 24, wordmark = true }: MarkProps & { wordmark?: boolean }) {
  return (
    <span style={{ display: 'inline-flex', alignItems: 'center', gap: Math.round(size * 0.35), lineHeight: 1 }}>
      <TalvixMark size={size} />
      {wordmark && (
        <span style={{
          fontWeight: 700,
          fontSize: Math.round(size * 0.94),
          letterSpacing: '-0.5px',
        }}>
          Talvix
        </span>
      )}
    </span>
  )
}
