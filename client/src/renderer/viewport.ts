// Erkennt Fenstergröße und Bedienung laufend, auch beim Drehen und Ziehen des Fensters.
// Dieselben Bedingungen stehen in styles/phone.css; beide immer zusammen ändern.
import { useCallback, useSyncExternalStore } from 'react'

/** Smartphone: schmal, oder im Querformat sehr niedrig. Aufgeklappte Foldables ab 700 px zählen als Tablet. */
export const PHONE = 'screen and (max-width: 699.98px), screen and (max-height: 479.98px)'
/** Bedienung mit dem Finger */
export const COARSE = 'screen and (pointer: coarse)'
/** Große Bedienflächen: auf dem Smartphone immer, sonst bei Bedienung mit dem Finger */
export const TOUCH = `${PHONE}, ${COARSE}`

export const matchesMedia = (query: string): boolean => window.matchMedia?.(query).matches ?? false

export function useMedia(query: string): boolean {
  const subscribe = useCallback((onChange: () => void) => {
    const media = window.matchMedia?.(query)
    media?.addEventListener('change', onChange)
    return () => media?.removeEventListener('change', onChange)
  }, [query])
  return useSyncExternalStore(subscribe, () => matchesMedia(query))
}
