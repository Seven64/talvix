// Verbindungs-/Systemverwaltung wie SAP Logon: Systeme mit Umgebung,
// Ordner, Favoriten, Zuletzt verwendet, Import/Export (JSON/XML/CSV).
import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import { dictionary, t, type UiKey } from '../i18n'

export type SystemEnv = 'DEV' | 'QA' | 'PROD'

/** Farbkennung; die Werte stehen in styles/theme.css unter [data-system-color]. Sie ergänzt Name und Umgebung, ersetzt sie nie. */
export const SYSTEM_COLORS = { stone: 'colorStone', slate: 'colorSlate', lagoon: 'colorLagoon', clay: 'colorClay' } as const satisfies Record<string, UiKey>
export type SystemColor = keyof typeof SYSTEM_COLORS
const ENV_COLOR: Record<SystemEnv, SystemColor> = { DEV: 'stone', QA: 'slate', PROD: 'clay' }
const readColor = (v: unknown): SystemColor | undefined => (typeof v === 'string' && Object.hasOwn(SYSTEM_COLORS, v) ? v as SystemColor : undefined)

export interface SystemEntry {
  id: string
  name: string
  description: string
  url: string // z. B. http://localhost:8080 (ohne Pfad)
  tenant: string
  env: SystemEnv
  /** Ohne Angabe nach Umgebung */
  color?: SystemColor
  folder: string
  favorite: boolean
  lastUsedAt: string | null
}

interface SystemsState {
  systems: SystemEntry[]
  selectedId: string | null
  addSystem: (s: Omit<SystemEntry, 'id' | 'lastUsedAt'>) => SystemEntry
  updateSystem: (id: string, patch: Partial<SystemEntry>) => void
  removeSystem: (id: string) => void
  toggleFavorite: (id: string) => void
  select: (id: string) => void
  markUsed: (id: string) => void
  importSystems: (entries: Array<Omit<SystemEntry, 'id'>>) => number
  selected: () => SystemEntry | null
}

/** Im Browser liefert der Server die Oberfläche selbst aus: Dann ist er auch das vorgegebene System. Die Desktop-App (file:) und der Dev-Server kennen ihren Server nicht. */
export function ownServer(page: Pick<Location, 'protocol' | 'origin' | 'hostname'>, built: boolean): Partial<SystemEntry> {
  if (!built || !/^https?:$/.test(page.protocol)) return {}
  return { name: page.hostname, description: '', url: page.origin, folder: '' }
}

const DEFAULT_SYSTEM: SystemEntry = {
  id: 'talvix-01',
  name: 'TALVIX-01',
  description: dictionary.de.defaultSystemDescription,
  url: 'http://localhost:8080',
  tenant: 'DEMO',
  env: 'DEV',
  folder: dictionary.de.defaultSystemFolder,
  favorite: true,
  lastUsedAt: null,
  ...ownServer(window.location, import.meta.env.PROD),
  ...(import.meta.env.VITE_API_BASE ? { url: import.meta.env.VITE_API_BASE } : {}),
}

// Nur der unveränderte Text des mitgelieferten Systems wird übersetzt, nie Angaben des Benutzers.
const shipped = (s: SystemEntry, field: 'description' | 'folder', key: UiKey) =>
  s.id === DEFAULT_SYSTEM.id && s[field] === dictionary.de[key] ? t(key) : s[field]
export const systemDescription = (s: SystemEntry) => shipped(s, 'description', 'defaultSystemDescription')
export const systemFolder = (s: SystemEntry) => shipped(s, 'folder', 'defaultSystemFolder')

export const systemColor = (s: Partial<Pick<SystemEntry, 'env' | 'color'>>): SystemColor => readColor(s.color) ?? (s.env && ENV_COLOR[s.env]) ?? 'stone'

/** System der laufenden Sitzung: Während der Sitzung kann schon ein anderes für die nächste Anmeldung gewählt sein. */
export function systemOf(systems: SystemEntry[], selected: SystemEntry | null, serverUrl: string | null, tenant: string | null): SystemEntry | null {
  if (!serverUrl) return selected
  const same = systems.filter((s) => s.url.replace(/\/$/, '') === serverUrl)
  return same.find((s) => s.id === selected?.id) ?? same.find((s) => s.tenant === tenant) ?? same[0] ?? null
}

export const useSystemsStore = create<SystemsState>()(
  persist(
    (set, get) => ({
      systems: [DEFAULT_SYSTEM],
      selectedId: DEFAULT_SYSTEM.id,

      addSystem: (s) => {
        const entry: SystemEntry = {
          ...s,
          id: `sys-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`,
          lastUsedAt: null,
        }
        set((state) => ({ systems: [...state.systems, entry] }))
        return entry
      },
      updateSystem: (id, patch) =>
        set((state) => ({
          systems: state.systems.map((s) => (s.id === id ? { ...s, ...patch } : s)),
        })),
      removeSystem: (id) =>
        set((state) => {
          const systems = state.systems.filter((s) => s.id !== id)
          return {
            systems,
            selectedId: state.selectedId === id ? (systems[0]?.id ?? null) : state.selectedId,
          }
        }),
      toggleFavorite: (id) =>
        set((state) => ({
          systems: state.systems.map((s) => (s.id === id ? { ...s, favorite: !s.favorite } : s)),
        })),
      select: (id) => set({ selectedId: id }),
      markUsed: (id) =>
        set((state) => ({
          systems: state.systems.map((s) =>
            s.id === id ? { ...s, lastUsedAt: new Date().toISOString() } : s,
          ),
        })),
      importSystems: (entries) => {
        const existing = get().systems
        let added = 0
        const merged = [...existing]
        for (const e of entries) {
          const dup = merged.some(
            (s) => s.url.replace(/\/$/, '') === e.url.replace(/\/$/, '') && s.tenant === e.tenant && s.name === e.name,
          )
          if (!dup) {
            merged.push({
              ...e,
              id: `sys-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}-${added}`,
              lastUsedAt: e.lastUsedAt ?? null,
            })
            added++
          }
        }
        set({ systems: merged })
        return added
      },
      selected: () => {
        const { systems, selectedId } = get()
        return systems.find((s) => s.id === selectedId) ?? systems[0] ?? null
      },
    }),
    { name: 'talvix-systems' },
  ),
)

/* ---------- Import/Export-Formate (rein, testbar) ---------- */

type ImportFormat = 'json' | 'xml' | 'csv'

export function exportSystems(systems: SystemEntry[], format: ImportFormat): string {
  if (format === 'json') {
    return JSON.stringify({ version: 1, exportedAt: new Date().toISOString(), systems }, null, 2)
  }
  if (format === 'csv') {
    const esc = (v: string) => `"${v.replace(/"/g, '""')}"`
    const head = 'name,description,url,tenant,env,folder,favorite,color'
    const lines = systems.map((s) =>
      [s.name, s.description, s.url, s.tenant, s.env, s.folder, s.favorite ? 'true' : 'false', s.color ?? ''].map(esc).join(','),
    )
    return [head, ...lines].join('\n')
  }
  const escXml = (v: string) =>
    v.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
  const items = systems
    .map(
      (s) =>
        `  <system name="${escXml(s.name)}" url="${escXml(s.url)}" tenant="${escXml(s.tenant)}" env="${escXml(s.env)}" folder="${escXml(s.folder)}" favorite="${s.favorite}"${s.color ? ` color="${s.color}"` : ''}>` +
        `<description>${escXml(s.description)}</description></system>`,
    )
    .join('\n')
  return `<?xml version="1.0" encoding="UTF-8"?>\n<talvix-systems version="1">\n${items}\n</talvix-systems>`
}

function parseCSV(text: string): string[][] {
  const rows: string[][] = []
  let row: string[] = []
  let field = ''
  let inQuotes = false
  for (let i = 0; i < text.length; i++) {
    const ch = text[i]
    if (inQuotes) {
      if (ch === '"') {
        if (text[i + 1] === '"') { field += '"'; i++ } else { inQuotes = false }
      } else field += ch
    } else if (ch === '"') inQuotes = true
    else if (ch === ',') { row.push(field); field = '' }
    else if (ch === '\n' || ch === '\r') {
      if (ch === '\r' && text[i + 1] === '\n') i++
      row.push(field); field = ''
      if (row.some((c) => c !== '')) rows.push(row)
      row = []
    } else field += ch
  }
  if (field !== '' || row.length) { row.push(field); rows.push(row) }
  return rows
}

function normalizeEnv(v: string | undefined): SystemEnv {
  const up = (v ?? 'DEV').toUpperCase()
  return up === 'QA' || up === 'PROD' ? (up as SystemEnv) : 'DEV'
}

export function parseSystemsImport(text: string, format: ImportFormat): Array<Omit<SystemEntry, 'id'>> {
  if (format === 'json') {
    const data = JSON.parse(text) as { systems?: Array<Partial<SystemEntry>> } | Array<Partial<SystemEntry>>
    const list = Array.isArray(data) ? data : (data.systems ?? [])
    return list
      .filter((s) => s && typeof s.url === 'string' && s.url !== '')
      .map((s) => ({
        name: s.name || 'System',
        description: s.description ?? '',
        url: s.url!.replace(/\/$/, ''),
        tenant: s.tenant ?? '',
        env: normalizeEnv(s.env),
        color: readColor(s.color),
        folder: s.folder ?? '',
        favorite: !!s.favorite,
        lastUsedAt: s.lastUsedAt ?? null,
      }))
  }
  if (format === 'csv') {
    const rows = parseCSV(text)
    if (rows.length < 2) return []
    const head = rows[0].map((h) => h.trim().toLowerCase())
    const idx = (name: string) => head.indexOf(name)
    return rows.slice(1).map((r) => ({
      name: r[idx('name')] || 'System',
      description: r[idx('description')] ?? '',
      url: (r[idx('url')] ?? '').replace(/\/$/, ''),
      tenant: r[idx('tenant')] ?? '',
      env: normalizeEnv(r[idx('env')]),
      color: readColor(r[idx('color')]),
      folder: r[idx('folder')] ?? '',
      favorite: (r[idx('favorite')] ?? '').toLowerCase() === 'true',
      lastUsedAt: null,
    })).filter((s) => s.url !== '')
  }
  // XML: DOMParser (Browser/Electron) — Fallback Regex für Tests ohne DOM
  const entries: Array<Omit<SystemEntry, 'id'>> = []
  const doc = typeof DOMParser !== 'undefined' ? new DOMParser().parseFromString(text, 'application/xml') : null
  if (doc) {
    const nodes = doc.getElementsByTagName('system')
    for (let i = 0; i < nodes.length; i++) {
      const n = nodes[i]
      entries.push({
        name: n.getAttribute('name') ?? 'System',
        description: n.getElementsByTagName('description')[0]?.textContent ?? '',
        url: (n.getAttribute('url') ?? '').replace(/\/$/, ''),
        tenant: n.getAttribute('tenant') ?? '',
        env: normalizeEnv(n.getAttribute('env') ?? undefined),
        color: readColor(n.getAttribute('color')),
        folder: n.getAttribute('folder') ?? '',
        favorite: n.getAttribute('favorite') === 'true',
        lastUsedAt: null,
      })
    }
    return entries.filter((s) => s.url !== '')
  }
  const re = /<system\s+([^>]+)>([\s\S]*?)<\/system>/g
  let m: RegExpExecArray | null
  const attr = (attrs: string, key: string) => {
    const mm = attrs.match(new RegExp(`${key}="([^"]*)"`))
    return mm ? mm[1].replace(/&quot;/g, '"').replace(/&amp;/g, '&').replace(/&lt;/g, '<').replace(/&gt;/g, '>') : ''
  }
  while ((m = re.exec(text)) !== null) {
    entries.push({
      name: attr(m[1], 'name') || 'System',
      description: m[2].replace(/<[^>]+>/g, '').trim(),
      url: attr(m[1], 'url').replace(/\/$/, ''),
      tenant: attr(m[1], 'tenant'),
      env: normalizeEnv(attr(m[1], 'env')),
      color: readColor(attr(m[1], 'color')),
      folder: attr(m[1], 'folder'),
      favorite: attr(m[1], 'favorite') === 'true',
      lastUsedAt: null,
    })
  }
  return entries.filter((s) => s.url !== '')
}
