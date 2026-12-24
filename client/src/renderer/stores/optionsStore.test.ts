// Optionen: kaputte oder fremde Werte im Speicher fallen auf den Standard zurück.
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { resetOptions, scriptingOn, useOptionsStore } from './optionsStore'
import { UI_DEFAULTS, useUiStore } from './uiStore'

const load = async (name: string, content: string) => {
  localStorage.setItem(name, content)
  await useOptionsStore.persist.rehydrate()
  await useUiStore.persist.rehydrate()
}
const OPTIONS = { textSize: 'normal', startView: 'home', scripting: false }

describe('Optionen', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.spyOn(console, 'error').mockImplementation(() => {})
    resetOptions()
    useOptionsStore.setState({ scriptingAllowed: false })
    localStorage.clear()
  })

  it.each([
    ['kein JSON', '{kaputt'], ['null', 'null'], ['leerer Zustand', '{"state":null,"version":1}'], ['Liste', '{"state":[1],"version":1}'],
    ['alte Version ohne Zustand', '{"state":null,"version":0}'],
    ['falsche Typen', JSON.stringify({ state: { textSize: 7, startView: {}, scripting: 'true', theme: 1, accent: [], language: 'xx', autoLockMinutes: '5', fieldHistory: 'ja', rememberPassword: 1, treeWidth: '300' }, version: 1 })],
    ['geerbte Namen', JSON.stringify({ state: { textSize: 'constructor', startView: 'toString', theme: 'valueOf', accent: '__proto__', autoLockMinutes: 1e9, treeWidth: 1e9 }, version: 1 })],
  ])('beschädigter Speicher ergibt den Standard: %s', async (_name, content) => {
    await load('talvix-options', content)
    await load('talvix-ui', content)
    expect(useOptionsStore.getState()).toMatchObject(OPTIONS)
    expect(useUiStore.getState()).toMatchObject({ ...UI_DEFAULTS, toasts: [], log: [] })
  })

  it('gültige Werte bleiben, auch neben ungültigen', async () => {
    await load('talvix-options', JSON.stringify({ state: { textSize: 'large', startView: 'x', scripting: true }, version: 1 }))
    await load('talvix-ui', JSON.stringify({ state: { theme: 'dark', accent: 'violet', language: 'en' }, version: 1 }))
    expect(useOptionsStore.getState()).toMatchObject({ textSize: 'large', startView: 'home', scripting: true })
    expect(useUiStore.getState()).toMatchObject({ theme: 'dark', accent: 'teal', language: 'en' })
  })

  it('die Freigabe des Servers lässt sich nicht über den Speicher erschleichen', async () => {
    await load('talvix-options', JSON.stringify({ state: { scripting: true, scriptingAllowed: true }, version: 1 }))
    expect(useOptionsStore.getState().scriptingAllowed).toBe(false)
    expect(scriptingOn()).toBe(false)
    useOptionsStore.getState().setScriptingAllowed(true)
    expect(scriptingOn()).toBe(true)
    expect(localStorage.getItem('talvix-options')).not.toContain('scriptingAllowed')
  })

  it('Zurücksetzen lässt Sprache und gespeichertes Passwort stehen', () => {
    useUiStore.setState({ theme: 'dark', accent: 'blue', language: 'en', autoLockMinutes: 5, fieldHistory: false, rememberPassword: true, treeWidth: 400 })
    useOptionsStore.setState({ textSize: 'xlarge', startView: 'admin', scripting: true })
    resetOptions()
    expect(useOptionsStore.getState()).toMatchObject(OPTIONS)
    expect(useUiStore.getState()).toMatchObject({ ...UI_DEFAULTS, language: 'en', rememberPassword: true })
  })
})
