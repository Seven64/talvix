// Verbindungsverwaltung im SAP-Logon-Stil: Systeme (DEV/QA/PROD), Ordner,
// Favoriten, Zuletzt verwendet, Suche, Ping, Import/Export (JSON/XML/CSV).
import React, { useMemo, useRef, useState } from 'react'
import { UiError, errorText, formatDateTime, tx, useT, type UiText } from '../i18n'
import { apiFetch } from '../services/http'
import {
  SYSTEM_COLORS, useSystemsStore, exportSystems, parseSystemsImport, systemColor, systemDescription, systemFolder,
  type SystemColor, type SystemEntry, type SystemEnv,
} from '../stores/systemsStore'
import { useUiStore } from '../stores/uiStore'
import { Icon } from './Icon'
import { Modal } from './Modal'
import { SystemTag } from './SystemTag'

function download(name: string, text: string, mime: string) {
  const blob = new Blob([text], { type: mime })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  a.click()
  URL.revokeObjectURL(url)
}

const emptyForm = { name: '', description: '', url: 'http://localhost:8080', tenant: '', env: 'DEV' as SystemEnv, color: undefined as SystemColor | undefined, folder: '' }

export function SystemsManager({ onClose, onSelect }: { onClose: () => void; onSelect?: (s: SystemEntry) => void }) {
  const t = useT()
  const { systems, selectedId, addSystem, updateSystem, removeSystem, toggleFavorite, select, markUsed, importSystems } = useSystemsStore()
  const toast = useUiStore((s) => s.toast)
  const [search, setSearch] = useState('')
  const [editingId, setEditingId] = useState<string | null>(null)
  const [form, setForm] = useState(emptyForm)
  const [ping, setPing] = useState<Record<string, UiText>>({})
  const fileRef = useRef<HTMLInputElement>(null)

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase()
    const list = q
      ? systems.filter((s) => [s.name, s.description, s.url, s.tenant, s.folder].join(' ').toLowerCase().includes(q))
      : [...systems]
    return list.sort((a, b) => {
      if (a.favorite !== b.favorite) return a.favorite ? -1 : 1
      const at = a.lastUsedAt ? Date.parse(a.lastUsedAt) : 0
      const bt = b.lastUsedAt ? Date.parse(b.lastUsedAt) : 0
      if (at !== bt) return bt - at
      return a.name.localeCompare(b.name)
    })
  }, [systems, search])

  const folders = useMemo(() => {
    const map = new Map<string, SystemEntry[]>()
    for (const s of filtered) {
      const key = s.folder
      map.set(key, [...(map.get(key) ?? []), s])
    }
    return [...map.entries()]
  }, [filtered])

  const doPing = async (s: SystemEntry) => {
    setPing((p) => ({ ...p, [s.id]: '…' }))
    const start = performance.now()
    try {
      const ctrl = new AbortController()
      const timer = setTimeout(() => ctrl.abort(), 3000)
      const res = await apiFetch(`${s.url.replace(/\/$/, '')}/healthz`, { signal: ctrl.signal })
      clearTimeout(timer)
      const ms = Math.round(performance.now() - start)
      setPing((p) => ({ ...p, [s.id]: res.ok ? `${ms} ms` : `HTTP ${res.status}` }))
    } catch {
      setPing((p) => ({ ...p, [s.id]: { key: 'unreachable' } }))
    }
  }

  const saveForm = () => {
    if (!form.name.trim() || !form.url.trim()) {
      toast({ key: 'systemRequired' }, 'W')
      return
    }
    if (editingId) {
      updateSystem(editingId, { ...form, name: form.name.trim(), url: form.url.trim().replace(/\/$/, '') })
      toast({ key: 'systemUpdated', params: { name: form.name } }, 'S')
    } else {
      const created = addSystem({ ...form, name: form.name.trim(), url: form.url.trim().replace(/\/$/, ''), favorite: false })
      select(created.id)
      toast({ key: 'systemCreated', params: { name: created.name } }, 'S')
    }
    setForm(emptyForm)
    setEditingId(null)
  }

  const startEdit = (s: SystemEntry) => {
    setEditingId(s.id)
    setForm({ name: s.name, description: s.description, url: s.url, tenant: s.tenant, env: s.env, color: s.color, folder: s.folder })
  }

  const handleImport = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    if (!file) return
    const text = await file.text()
    const lower = file.name.toLowerCase()
    const format = lower.endsWith('.xml') ? 'xml' : lower.endsWith('.csv') ? 'csv' : 'json'
    try {
      const entries = parseSystemsImport(text, format)
      const added = importSystems(entries)
      toast({ key: 'systemsImported', params: { n: added, format: format.toUpperCase() } }, added ? 'S' : 'W')
    } catch (err) {
      toast({ key: 'importFailed', params: { reason: errorText(err instanceof SyntaxError ? new UiError('parseError') : err, 'parseError') } }, 'E')
    }
    e.target.value = ''
  }

  const chooseSystem = (s: SystemEntry) => {
    select(s.id)
    markUsed(s.id)
    onSelect?.(s)
    onClose()
  }

  return (
    <Modal title={t('connections')} onClose={onClose} wide>
      <div className="sap-actions">
        <input
          className="sap-field"
          placeholder={t('systemsSearchPlaceholder')}
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          aria-label={t('systemsSearch')}
        />
        <button type="button" className="sap-btn" onClick={() => download('talvix-systems.json', exportSystems(systems, 'json'), 'application/json')}>{t('exportAs', { format: 'JSON' })}</button>
        <button type="button" className="sap-btn" onClick={() => download('talvix-systems.xml', exportSystems(systems, 'xml'), 'application/xml')}>{t('exportAs', { format: 'XML' })}</button>
        <button type="button" className="sap-btn" onClick={() => download('talvix-systems.csv', exportSystems(systems, 'csv'), 'text/csv')}>{t('exportAs', { format: 'CSV' })}</button>
        <button type="button" className="sap-btn" onClick={() => fileRef.current?.click()}>{t('importFile')}</button>
        <input ref={fileRef} type="file" accept=".json,.xml,.csv" hidden onChange={handleImport} />
      </div>

      {folders.length === 0 && <p className="sap-muted">{t('noSystemMatches')}</p>}
      {folders.map(([folder, items]) => (
        <fieldset key={folder} className="sap-group">
          <legend>{folder === '' ? t('noFolder') : items.length === 1 ? systemFolder(items[0]) : folder}</legend>
          <div className="sap-admin-scroll"><table className="sap-admin-table">
            <thead>
              <tr><th><span className="sr-only">{t('favorite')}</span></th><th>{t('system')}</th><th>{t('client')}</th><th>{t('status')}</th><th>{t('lastUsed')}</th><th>{t('actions')}</th></tr>
            </thead>
            <tbody>
              {items.map((s) => (
                <tr key={s.id} aria-current={s.id === selectedId || undefined}>
                  <td>
                    <button type="button" className="sap-f4-btn" onClick={() => toggleFavorite(s.id)} title={t('toggleFavorite')} aria-label={t('toggleFavorite')}>
                      <Icon name="star" filled={s.favorite} />
                    </button>
                  </td>
                  <td>
                    <div><SystemTag system={s} />{s.description && <span className="sap-muted"> {systemDescription(s)}</span>}</div>
                    <div className="sap-mono sap-muted">{s.url}</div>
                  </td>
                  <td>{s.tenant || '—'}</td>
                  <td>{tx(ping[s.id] ?? '—')}</td>
                  <td>{s.lastUsedAt ? formatDateTime(s.lastUsedAt) : '—'}</td>
                  <td>
                    <div className="sap-actions">
                      <button type="button" className="sap-btn" onClick={() => chooseSystem(s)}>{t('logOn')}</button>
                      <button type="button" className="sap-btn" onClick={() => void doPing(s)}>{t('ping')}</button>
                      <button type="button" className="sap-btn" onClick={() => startEdit(s)}>{t('edit')}</button>
                      <button type="button" className="sap-btn" onClick={() => { removeSystem(s.id); toast({ key: 'systemDeleted', params: { name: s.name } }, 'I') }}>{t('delete')}</button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table></div>
        </fieldset>
      ))}

      <fieldset className="sap-group">
        <legend>{editingId ? t('systemEdit') : t('systemNew')}</legend>
        <div className="sap-form-grid">
          <label>{t('name')}<input className="sap-field" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} placeholder={t('name')} /></label>
          <label>{t('description')}<input className="sap-field" value={form.description} onChange={(e) => setForm({ ...form, description: e.target.value })} placeholder={t('description')} /></label>
          <label>{t('serverUrl')}<input className="sap-field" value={form.url} onChange={(e) => setForm({ ...form, url: e.target.value })} placeholder="http://host:8080" /></label>
          <label>{t('defaultClient')}<input className="sap-field" value={form.tenant} onChange={(e) => setForm({ ...form, tenant: e.target.value })} placeholder="DEMO" /></label>
          <label>{t('environment')}
            <select className="sap-field" value={form.env} onChange={(e) => setForm({ ...form, env: e.target.value as SystemEnv })}>
              <option value="DEV">DEV</option><option value="QA">QA</option><option value="PROD">PROD</option>
            </select>
          </label>
          <label>{t('systemColor')}
            <span className="sap-color-choice" data-system-color={systemColor(form)}>
              <span className="sap-system-mark" aria-hidden="true" />
              <select className="sap-field" value={form.color ?? ''} onChange={(e) => setForm({ ...form, color: (e.target.value || undefined) as SystemColor | undefined })}>
                <option value="">{t('systemColorAuto')}</option>
                {(Object.keys(SYSTEM_COLORS) as SystemColor[]).map((c) => <option key={c} value={c}>{t(SYSTEM_COLORS[c])}</option>)}
              </select>
            </span>
          </label>
          <label>{t('folder')}<input className="sap-field" value={form.folder} onChange={(e) => setForm({ ...form, folder: e.target.value })} placeholder={t('folderPlaceholder')} /></label>
        </div>
        <div className="sap-actions">
          <button type="button" className="sap-btn sap-btn-primary" onClick={saveForm}>{editingId ? t('store') : t('systemAdd')}</button>
          {editingId && (
            <button type="button" className="sap-btn" onClick={() => { setEditingId(null); setForm(emptyForm) }}>{t('cancel')}</button>
          )}
        </div>
      </fieldset>
    </Modal>
  )
}
