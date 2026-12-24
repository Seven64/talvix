import { describe, expect, it } from 'vitest'
import { ACCENTS, nextOf, useUiStore } from './uiStore'

describe('uiStore', () => {
  it.each([['violet', 'teal'], ['blue', 'teal'], ['', 'teal'], ['orange', 'orange']])(
    'übernimmt den alten Akzent „%s“ als „%s“ und behält die übrigen Einstellungen', async (saved, expected) => {
      localStorage.setItem('talvix-ui', JSON.stringify({ state: { theme: 'dark', accent: saved, autoLockMinutes: 5 }, version: 0 }))
      await useUiStore.persist.rehydrate()
      expect(useUiStore.getState()).toMatchObject({ theme: 'dark', accent: expected, autoLockMinutes: 5, toasts: [] })
    })

  it('beginnt nach der letzten Auswahl wieder von vorn', () => {
    expect(nextOf(ACCENTS, 'graphite')).toBe('teal')
  })
})
