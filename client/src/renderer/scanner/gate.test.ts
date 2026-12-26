import { expect, it } from 'vitest'
import { GAP_MS, scanGate } from './gate'

it('zählt nach zwei gleichen Lesungen, unleserliche Bilder dazwischen stören nicht', () => {
  const gate = scanGate()
  expect(gate.see('A', 0)).toBeNull()
  expect(gate.see(null, 100)).toBeNull()
  expect(gate.see('A', 200)).toBe('A')
})

it('eine einzelne Fehllesung zählt nicht', () => {
  const gate = scanGate()
  gate.see('A', 0)
  expect(gate.see('B', 100)).toBeNull()
  expect(gate.see('A', 200)).toBeNull()
  expect(gate.see('A', 300)).toBe('A')
})

it('derselbe Code zählt erst wieder, wenn er aus dem Bild war', () => {
  const gate = scanGate()
  gate.see('A', 0)
  expect(gate.see('A', 100)).toBe('A')
  for (let now = 200; now < 10_000; now += 100) expect(gate.see('A', now)).toBeNull()
  // kurz unscharf
  expect(gate.see(null, 10_500)).toBeNull()
  expect(gate.see('A', 10_900)).toBeNull()
  expect(gate.see('A', 11_000)).toBeNull()
  // wirklich weg
  const back = 11_000 + GAP_MS + 1
  expect(gate.see('A', back)).toBeNull()
  expect(gate.see('A', back + 100)).toBe('A')
})

it('ein anderer Code zählt sofort danach', () => {
  const gate = scanGate()
  gate.see('A', 0)
  gate.see('A', 100)
  expect(gate.see('B', 200)).toBeNull()
  expect(gate.see('B', 300)).toBe('B')
})

it('eine langsame Antwort des Servers zählt nicht als Pause', () => {
  const gate = scanGate()
  gate.see('A', 0)
  gate.see('A', 100)
  gate.hold(9_000)
  expect(gate.see('A', 9_100)).toBeNull()
  expect(gate.see('A', 9_200)).toBeNull()
})
