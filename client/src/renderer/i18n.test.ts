// Vollständigkeit der Übersetzung: kein sichtbarer Text darf fest im Quelltext stehen.
import { readFileSync, readdirSync } from 'node:fs'
import { join, relative } from 'node:path'
import ts from 'typescript'
import { describe, expect, it } from 'vitest'
import { dictionary, type UiKey } from './i18n'
import { DEMO_DE } from './services/demoTexts'

const SRC = join(process.cwd(), 'src')
const DICTIONARIES = ['renderer/i18n.ts', 'main/i18n.ts', 'renderer/services/demoTexts.ts']
const files = readdirSync(SRC, { recursive: true, encoding: 'utf8' })
  .map((f) => f.replaceAll('\\', '/'))
  .filter((f) => /\.tsx?$/.test(f) && !/\.(test|d)\.tsx?$/.test(f) && !DICTIONARIES.includes(f))

// Eigennamen, Codes und Eingabebeispiele, die in jeder Sprache gleich sind
const NEUTRAL = new Set(['Talvix', 'DEV', 'QA', 'PROD', 'URL', 'DEMO', 'VIEWER', 'execute', 'admin, scim, pos', 'https://…',
  'http://host:8080', 'TALVIX_CONN_WEBHOOK_SECRET', 'user.created'])
const VISIBLE_ATTRIBUTES = ['aria-label', 'aria-description', 'aria-placeholder', 'title', 'placeholder', 'alt', 'label']
const GERMAN = new RegExp(`[äöüßÄÖÜ„]|\\b(${[
  'abbrechen', 'abmelden', 'aktion', 'aktiv', 'anlegen', 'anmelden', 'anmeldung', 'auswahl', 'bearbeiten', 'beenden', 'befehl', 'beleg',
  'benutzer', 'bereit', 'bestellung', 'bitte', 'das', 'daten', 'der', 'die', 'drucken', 'ein', 'eine', 'fehler', 'fehlgeschlagen', 'gesperrt',
  'hell', 'dunkel', 'hilfe', 'ist', 'kein', 'keine', 'laden', 'mandant', 'meldung', 'mit', 'nicht', 'nur', 'oder', 'ordner', 'passwort', 'rolle',
  'sichern', 'sitzung', 'speichern', 'sprache', 'strg', 'suche', 'suchen', 'treffer', 'umgebung', 'und', 'verbindung', 'verwaltung', 'wechseln',
  'zeile', 'zuletzt',
].join('|')})\\b`, 'i')
// Suchwörter der Palette: absichtlich in beiden Sprachen
const ALLOWED_LITERALS = new Set(['Sprache Deutsch Language English'])

function hardcoded(file: string, code = readFileSync(join(SRC, file), 'utf8')): string[] {
  const source = ts.createSourceFile(file, code, ts.ScriptTarget.Latest, true, file.endsWith('x') ? ts.ScriptKind.TSX : ts.ScriptKind.TS)
  const found: string[] = []
  const report = (node: ts.Node, text: string) =>
    found.push(`${file}:${source.getLineAndCharacterOfPosition(node.getStart()).line + 1} ${text.trim()}`)
  const visit = (node: ts.Node) => {
    if (ts.isJsxText(node)) {
      if (/\p{L}{2}/u.test(node.text) && !NEUTRAL.has(node.text.trim())) report(node, node.text)
    } else if (ts.isStringLiteralLike(node) || ts.isTemplateHead(node) || ts.isTemplateMiddleOrTemplateTail(node)) {
      const attribute = ts.isJsxAttribute(node.parent) && VISIBLE_ATTRIBUTES.includes(node.parent.name.getText())
      if (attribute ? /\p{L}{2}/u.test(node.text) && !NEUTRAL.has(node.text) : GERMAN.test(node.text) && !ALLOWED_LITERALS.has(node.text)) {
        report(node, node.text)
      }
    }
    ts.forEachChild(node, visit)
  }
  visit(source)
  return found
}

describe('Übersetzung', () => {
  it('die Prüfung erkennt feste Texte in JSX, Attributen, Zeichenketten und Vorlagen', () => {
    const code = '<p title="Close">Hello<b>{`Zeile ${n}`}</b>{f("Löschen")}{t("save")}</p>'
    expect(hardcoded('x.tsx', code).map((f) => f.split(' ').slice(1).join(' '))).toEqual(['Close', 'Hello', 'Zeile', 'Löschen'])
  })

  it('findet die Quelldateien von Oberfläche und Hauptprozess', () => {
    expect(files).toEqual(expect.arrayContaining(['renderer/App.tsx', 'renderer/components/AdminPanel.tsx', 'main/main.ts', 'main/menu.ts']))
  })

  it.each(files)('%s enthält keine festen Texte', (file) => {
    expect(hardcoded(file)).toEqual([])
  })

  it('Stylesheets enthalten keine Texte', () => {
    for (const f of readdirSync(join(SRC, 'renderer/styles'))) {
      const css = readFileSync(join(SRC, 'renderer/styles', f), 'utf8')
      expect([...css.matchAll(/\bcontent:\s*["'][^"']*\p{L}[^"']*["']/gu)].map((m) => `${relative(SRC, f)} ${m[0]}`)).toEqual([])
    }
  })

  it('jeder Schlüssel hat in beiden Sprachen Text und dieselben Platzhalter', () => {
    const holes = (text: string) => [...text.matchAll(/\{(\w+)\}/g)].map((m) => m[1]).sort()
    for (const key of Object.keys(dictionary.de) as UiKey[]) {
      expect(dictionary.en[key], key).toBeTruthy()
      expect(holes(dictionary.en[key]), key).toEqual(holes(dictionary.de[key]))
    }
  })

  it('englische Texte enthalten kein Deutsch', () => {
    const words = new RegExp(GERMAN.source.replace('|die|', '|'), 'i')
    expect(Object.entries(dictionary.en).filter(([, text]) => words.test(text))).toEqual([])
  })

  it('Demo-Masken sind vollständig übersetzt', () => {
    const code = readFileSync(join(SRC, 'renderer/services/websocket.mock.ts'), 'utf8')
    const demo = code.slice(code.indexOf('const DEMO_SCREENS'), code.indexOf('export class')).replace(/toolbar: \[[\s\S]*?\n {10}\]/g, '')
    const same = ['EUR', 'USD', 'GBP', 'KG', 'M', 'CPIC', 'BDE'] // Einheiten, Währungen, Kürzel
    const texts = [...demo.matchAll(/\b(?:title|label|header|text): '([^']+)'/g)].map((m) => m[1])
    expect(texts.length).toBeGreaterThan(50)
    expect(texts.filter((text) => !(text in DEMO_DE) && !same.includes(text))).toEqual([])
  })
})
