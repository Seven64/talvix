// Tasten und Befehle: eine Quelle für Verhalten, Anzeige und Hilfe.
import { afterEach, describe, expect, it } from 'vitest'
import { COMMAND_HELP, parseCommand } from './commands'
import { t } from './i18n'
import { SHORTCUTS, functionKey, keyText, modeNumber, shortcutOf, type ShortcutId } from './shortcuts'
import { useUiStore } from './stores/uiStore'

const event = (over: Partial<KeyboardEvent>) => ({ key: '', code: '', ctrlKey: false, metaKey: false, shiftKey: false, altKey: false, ...over })

describe('Tasten', () => {
  afterEach(() => useUiStore.setState({ language: 'de' }))

  it('jede Belegung ist eindeutig', () => {
    const all = (Object.keys(SHORTCUTS) as ShortcutId[]).map((id) => keyText(id, t))
    expect(new Set(all).size).toBe(all.length)
  })

  it('erkennt Tasten nur mit genau ihren Zusatztasten', () => {
    expect(shortcutOf(event({ key: 'F3' }))).toBe('back')
    expect(shortcutOf(event({ key: 'F3', shiftKey: true }))).toBe('exit')
    expect(shortcutOf(event({ key: 'S', metaKey: true }))).toBe('save')
    expect(shortcutOf(event({ key: 'F4', altKey: true }))).toBeUndefined() // schließt das Fenster
    expect(shortcutOf(event({ key: 's' }))).toBeUndefined()
    expect(modeNumber(event({ code: 'Digit3', altKey: true }))).toBe(3)
    expect(modeNumber(event({ code: 'Digit3', altKey: true, ctrlKey: true }))).toBeNull() // AltGr+3 ist ein Zeichen
  })

  it('zeigt Tasten in der Sprache der Oberfläche; Texte mit F4 bleiben richtig', () => {
    expect(keyText('save', t)).toBe('Strg+S')
    useUiStore.setState({ language: 'en' })
    expect(keyText('save', t)).toBe('Ctrl+S')
    for (const key of ['valueHelpKey', 'valueHelpFor', 'openCalendar'] as const) expect(t(key)).toContain(`(${keyText('valueHelp', t)})`)
  })

  it('F8 gehört „Ausführen“, sonst „Suchen“', () => {
    expect(functionKey('SEARCH', ['EXECUTE', 'SEARCH'])).toBeUndefined()
    expect(functionKey('SEARCH', ['SEARCH'])).toBe('execute')
    expect(functionKey('FLOW', ['FLOW'])).toBeUndefined()
  })
})

describe('Befehle', () => {
  it.each([
    ['', null], ['  ', null], ['me21n', { kind: 'code', code: 'ME21N' }], ['mm.mat.010', { kind: 'code', code: 'MM.MAT.010' }],
    ['/n', { kind: 'leave' }], ['/nva01', { kind: 'leave', code: 'VA01' }], ['/N VA01', { kind: 'leave', code: 'VA01' }],
    ['/o', { kind: 'modes' }], ['/oVA01', { kind: 'open', code: 'VA01' }], ['/i', { kind: 'closeMode' }],
    ['/nend', { kind: 'logoff', ask: true }], ['/nex', { kind: 'logoff', ask: false }], ['/h', { kind: 'debug' }],
    ['/x', { kind: 'unknown' }], ['/', { kind: 'unknown' }], ['mit leerzeichen', { kind: 'unknown' }], ['/n§', { kind: 'unknown' }],
  ])('%s', (text, command) => expect(parseCommand(text)).toEqual(command))

  it('die Hilfe nennt nur Befehle, die es gibt', () => {
    for (const [text] of COMMAND_HELP) expect(parseCommand(text)?.kind, text).not.toBe('unknown')
  })
})
