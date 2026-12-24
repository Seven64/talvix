// Tests für System-Import/Export (JSON/XML/CSV-Roundtrip)
import { describe, it, expect } from 'vitest'
import { exportSystems, parseSystemsImport, type SystemEntry } from './systemsStore'

const sample: SystemEntry[] = [
  {
    id: 'a', name: 'TALVIX-01', description: 'Lokal, mit Komma: Test', url: 'http://localhost:8080',
    tenant: 'DEMO', env: 'DEV', folder: 'Lokale Systeme', favorite: true, lastUsedAt: null,
  },
  {
    id: 'b', name: 'TALVIX-QAS', description: 'Qualität', url: 'https://qas.example.com',
    tenant: 'QAS', env: 'QA', folder: 'Externe', favorite: false, lastUsedAt: '2026-12-18T10:00:00Z',
  },
]

describe('systems export/import', () => {
  it('JSON roundtrip', () => {
    const text = exportSystems(sample, 'json')
    const parsed = parseSystemsImport(text, 'json')
    expect(parsed).toHaveLength(2)
    expect(parsed[0]).toMatchObject({ name: 'TALVIX-01', url: 'http://localhost:8080', tenant: 'DEMO', env: 'DEV', favorite: true })
    expect(parsed[1].env).toBe('QA')
  })

  it('CSV roundtrip with quoted commas', () => {
    const text = exportSystems(sample, 'csv')
    const parsed = parseSystemsImport(text, 'csv')
    expect(parsed).toHaveLength(2)
    expect(parsed[0].description).toBe('Lokal, mit Komma: Test')
    expect(parsed[1].url).toBe('https://qas.example.com')
  })

  it('XML roundtrip', () => {
    const text = exportSystems(sample, 'xml')
    const parsed = parseSystemsImport(text, 'xml')
    expect(parsed).toHaveLength(2)
    expect(parsed[0].name).toBe('TALVIX-01')
    expect(parsed[1].tenant).toBe('QAS')
  })

  it('import filters entries without url and normalizes env', () => {
    const parsed = parseSystemsImport(JSON.stringify([
      { name: 'X', url: 'http://x.example/', env: 'prod' },
      { name: 'Y' },
    ]), 'json')
    expect(parsed).toHaveLength(1)
    expect(parsed[0].env).toBe('PROD')
    expect(parsed[0].url).toBe('http://x.example')
  })
})
