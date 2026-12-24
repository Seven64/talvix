// Tabellenlayouts: speichern, laden, Standard, getrennte Bereiche und beschädigter Speicher.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Layout } from '../components/grid/gridModel'
import { layoutKey, layoutsOf, standardLayout, useLayoutStore } from './layoutStore'

const layout = (over: Partial<Layout> = {}): Layout => ({
  order: ['a', 'b'], hidden: [], fixed: [], widths: { a: 120 }, sort: [{ field: 'a', dir: 'desc' }], filters: { b: { kind: 'text', text: 'x' } }, sums: [], group: null, ...over,
})
const scope = { tenant: 't1', user: 'u1', transaction: 'MB51', screen: 'MB51.1', table: 'movements' }
const key = layoutKey(scope)
const store = () => useLayoutStore.getState()
const names = (k = key) => layoutsOf(store().all, k).items.map((i) => i.name)

describe('layoutStore', () => {
  beforeEach(() => { localStorage.clear(); store().reload() })
  afterEach(() => vi.restoreAllMocks())

  it('speichert, überschreibt, setzt als Standard und löscht', () => {
    expect(store().save(key, 'Monat', layout())).toBe(true)
    store().save(key, 'Alle', layout({ group: 'b' }))
    store().save(key, 'Monat', layout({ hidden: ['b'] }))
    expect(names()).toEqual(['Alle', 'Monat'])
    expect(standardLayout(key)).toBeNull()
    store().setStandard(key, 'Monat')
    store().reload()
    expect(standardLayout(key)).toEqual(layout({ hidden: ['b'] }))
    store().remove(key, 'Monat')
    expect(names()).toEqual(['Alle'])
    expect(standardLayout(key)).toBeNull()
  })

  it.each(Object.keys(scope))('trennt nach %s', (part) => {
    store().save(key, 'Monat', layout())
    expect(names(layoutKey({ ...scope, [part]: 'anders' }))).toEqual([])
  })

  it.each(['kein json', 'null', '[]', '"x"', '{"k":1}'])('beschädigter Speicher %s zählt als leer', (raw) => {
    localStorage.setItem('talvix-layouts', raw)
    store().reload()
    expect(store().all).toEqual({})
    expect(store().save(key, 'Neu', layout())).toBe(true)
    expect(names()).toEqual(['Neu'])
  })

  it('übernimmt aus halb kaputten Einträgen nur, was die richtige Form hat', () => {
    localStorage.setItem('talvix-layouts', JSON.stringify({ [key]: {
      standard: 'fehlt',
      items: [5, { name: '' }, { name: 'ohne' }, { name: 'Rest', layout: {
        order: ['a', 3], widths: { a: 'breit', b: 1e9 }, sort: [{ field: 'a', dir: 'quer' }, null], filters: { a: { kind: 'range', from: 1 }, b: { kind: 'list', values: ['x', 1] } }, group: 7,
      } }],
    } }))
    store().reload()
    expect(layoutsOf(store().all, key)).toEqual({ standard: null, items: [{ name: 'Rest', layout: {
      order: ['a'], hidden: [], fixed: [], widths: { b: 1000 }, sort: [], filters: { b: { kind: 'list', values: ['x'] } }, sums: [], group: null,
    } }] })
  })

  it('meldet, wenn der Speicher voll ist, und behält den alten Stand', () => {
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new DOMException('voll', 'QuotaExceededError') })
    expect(store().save(key, 'Monat', layout())).toBe(false)
    expect(names()).toEqual([])
  })
})
