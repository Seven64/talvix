// Verwaltungsansicht: Benutzer, Rollen, Mandanten, Sitzungen, Audit-Log,
// Systemmeldungen, API-Keys, Webhooks und Connectoren (REST, Teil 2/3).
import React, { useCallback, useEffect, useState } from 'react'
import { UiError, errorText, formatDateTime, stateText, useT, type UiKey } from '../i18n'
import { apiFetch, responseError } from '../services/http'
import { useAuthStore, sessionApiBase } from '../stores/authStore'
import { useUiStore } from '../stores/uiStore'
import { NumberInput } from './NumberInput'
import { copyText } from './grid/gridExport'

type Section = 'users' | 'roles' | 'tenants' | 'sessions' | 'audit' | 'messages' | 'apikeys' | 'webhooks' | 'connectors'

async function api(path: string, init?: RequestInit): Promise<{ status: number; json: any }> {
  const token = useAuthStore.getState().token
  const headers: Record<string, string> = { 'Content-Type': 'application/json' }
  if (token) headers.Authorization = `Bearer ${token}`
  const res = await apiFetch(`${sessionApiBase()}${path}`, { ...init, headers })
  if (!res.ok) throw await responseError(res, 'errRequest')
  let json: any = null
  try { json = await res.json() } catch { /* leer */ }
  return { status: res.status, json }
}

function downloadText(name: string, text: string, mime: string) {
  const blob = new Blob([text], { type: mime })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  a.click()
  URL.revokeObjectURL(url)
}

function SectionTitle({ children }: { children: React.ReactNode }) {
  return <h3 className="sap-section-title">{children}</h3>
}

function UsersSection() {
  const t = useT()
  const toast = useUiStore((s) => s.toast)
  const [users, setUsers] = useState<any[]>([])
  const [form, setForm] = useState({ username: '', password: '', roles: '' })
  const load = useCallback(async () => {
    try { setUsers((await api('/api/v1/admin/users')).json.users ?? []) }
    catch (e) { toast(errorText(e, 'errLoad'), 'E') }
  }, [toast])
  useEffect(() => { void load() }, [load])

  const act = async (fn: (u: any) => Promise<void>, okMsg: UiKey) => {
    try { await fn({} as any); void load() } catch (e) { toast(errorText(e, 'errGeneric'), 'E'); return }
    toast({ key: okMsg }, 'S')
  }

  return (
    <div>
      <SectionTitle>{t('users')}</SectionTitle>
      <div className="sap-admin-form">
        <label>{t('username')}<input className="sap-field" value={form.username} onChange={(e) => setForm({ ...form, username: e.target.value })} /></label>
        <label>{t('password')}<input className="sap-field" type="password" value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} /></label>
        <label>{t('rolesComma')}<input className="sap-field" value={form.roles} onChange={(e) => setForm({ ...form, roles: e.target.value })} placeholder="VIEWER" /></label>
        <button type="button" className="sap-btn sap-btn-primary" onClick={async () => {
          try {
            await api('/api/v1/admin/users', { method: 'POST', body: JSON.stringify({ username: form.username, password: form.password, roles: form.roles ? form.roles.split(',').map((r) => r.trim()).filter(Boolean) : [] }) })
            toast({ key: 'userCreated', params: { name: form.username } }, 'S')
            setForm({ username: '', password: '', roles: '' })
            await load()
          } catch (e) { toast(errorText(e, 'errGeneric'), 'E') }
        }}>{t('create')}</button>
      </div>
      <div className="sap-admin-scroll"><table className="sap-admin-table">
        <thead><tr><th>{t('user')}</th><th>{t('status')}</th><th>{t('roles')}</th><th>{t('created')}</th><th>{t('lastLogin')}</th><th>{t('action')}</th></tr></thead>
        <tbody data-empty={t('noEntries')}>{users.map((u) => (
          <tr key={u.id}>
            <td>{u.username}</td><td>{stateText(u.status)}</td><td>{(u.roles ?? []).join(', ')}</td>
            <td>{formatDateTime(u.created_at)}</td>
            <td>{u.last_login_at ? formatDateTime(u.last_login_at) : '—'}</td>
            <td>
              {u.status === 'locked'
                ? <button type="button" className="sap-btn" onClick={() => void act(async () => { await api(`/api/v1/admin/users/${u.id}/unlock`, { method: 'POST', body: '{}' }) }, 'userUnlocked')}>{t('unlock')}</button>
                : <button type="button" className="sap-btn" onClick={() => void act(async () => { await api(`/api/v1/admin/users/${u.id}/lock`, { method: 'POST', body: '{}' }) }, 'userLocked')}>{t('lockUser')}</button>}
            </td>
          </tr>
        ))}</tbody>
      </table></div>
    </div>
  )
}

function RolesSection() {
  const t = useT()
  const toast = useUiStore((s) => s.toast)
  const [roles, setRoles] = useState<any[]>([])
  const [name, setName] = useState('')
  const [permForm, setPermForm] = useState({ roleId: '', obj_type: 'transaction', obj_name: '', activity: 'execute' })
  const [assignForm, setAssignForm] = useState({ roleId: '', username: '' })
  const load = useCallback(async () => {
    try { setRoles((await api('/api/v1/admin/roles')).json.roles ?? []) }
    catch (e) { toast(errorText(e, 'errGeneric'), 'E') }
  }, [toast])
  useEffect(() => { void load() }, [load])
  const run = async (fn: () => Promise<void>, ok: UiKey) => {
    try { await fn(); await load(); toast({ key: ok }, 'S') } catch (e) { toast(errorText(e, 'errGeneric'), 'E') }
  }
  return (
    <div>
      <SectionTitle>{t('rolesAndPermissions')}</SectionTitle>
      <div className="sap-admin-form">
        <label>{t('roleNew')}<input className="sap-field" value={name} onChange={(e) => setName(e.target.value)} placeholder={t('roleNamePlaceholder')} /></label>
        <button type="button" className="sap-btn sap-btn-primary" onClick={() => void run(async () => { await api('/api/v1/admin/roles', { method: 'POST', body: JSON.stringify({ name }) }); setName('') }, 'roleCreated')}>{t('roleCreate')}</button>
      </div>
      <div className="sap-admin-scroll"><table className="sap-admin-table">
        <thead><tr><th>{t('role')}</th><th>{t('permissions')}</th><th>{t('users')}</th></tr></thead>
        <tbody data-empty={t('noEntries')}>{roles.map((r) => <tr key={r.id}><td>{r.name}</td><td>{r.perms}</td><td>{r.users}</td></tr>)}</tbody>
      </table></div>
      <div className="sap-admin-form">
        <label>{t('role')}
          <select className="sap-field" value={permForm.roleId} onChange={(e) => setPermForm({ ...permForm, roleId: e.target.value })}>
            <option value="">{t('choose')}</option>{roles.map((r) => <option key={r.id} value={r.id}>{r.name}</option>)}
          </select>
        </label>
        <label>{t('objectType')}<input className="sap-field" value={permForm.obj_type} onChange={(e) => setPermForm({ ...permForm, obj_type: e.target.value })} /></label>
        <label>{t('objectName')}<input className="sap-field" value={permForm.obj_name} onChange={(e) => setPermForm({ ...permForm, obj_name: e.target.value })} placeholder={t('objectNamePlaceholder')} /></label>
        <label>{t('activity')}<input className="sap-field" value={permForm.activity} onChange={(e) => setPermForm({ ...permForm, activity: e.target.value })} placeholder="execute" /></label>
        <button type="button" className="sap-btn" onClick={() => void run(async () => { await api(`/api/v1/admin/roles/${permForm.roleId}/perms`, { method: 'POST', body: JSON.stringify({ obj_type: permForm.obj_type, obj_name: permForm.obj_name, activity: permForm.activity }) }) }, 'permissionGranted')}>{t('grant')}</button>
      </div>
      <div className="sap-admin-form">
        <label>{t('role')}
          <select className="sap-field" value={assignForm.roleId} onChange={(e) => setAssignForm({ ...assignForm, roleId: e.target.value })}>
            <option value="">{t('choose')}</option>{roles.map((r) => <option key={r.id} value={r.id}>{r.name}</option>)}
          </select>
        </label>
        <label>{t('user')}<input className="sap-field" value={assignForm.username} onChange={(e) => setAssignForm({ ...assignForm, username: e.target.value })} /></label>
        <button type="button" className="sap-btn" onClick={() => void run(async () => { await api(`/api/v1/admin/roles/${assignForm.roleId}/users`, { method: 'POST', body: JSON.stringify({ username: assignForm.username }) }) }, 'roleAssigned')}>{t('roleAssign')}</button>
      </div>
    </div>
  )
}

function TenantsSection() {
  const t = useT()
  const toast = useUiStore((s) => s.toast)
  const [tenants, setTenants] = useState<any[]>([])
  const [name, setName] = useState('')
  const load = useCallback(async () => {
    try { setTenants((await api('/api/v1/admin/tenants')).json.tenants ?? []) }
    catch (e) { toast(errorText(e, 'errGeneric'), 'E') }
  }, [toast])
  useEffect(() => { void load() }, [load])
  return (
    <div>
      <SectionTitle>{t('clients')}</SectionTitle>
      <div className="sap-admin-form">
        <label>{t('name')}<input className="sap-field" value={name} onChange={(e) => setName(e.target.value)} /></label>
        <button type="button" className="sap-btn sap-btn-primary" onClick={async () => {
          try { await api('/api/v1/admin/tenants', { method: 'POST', body: JSON.stringify({ name }) }); setName(''); await load(); toast({ key: 'clientCreated' }, 'S') }
          catch (e) { toast(errorText(e, 'errGeneric'), 'E') }
        }}>{t('create')}</button>
      </div>
      <div className="sap-admin-scroll"><table className="sap-admin-table"><thead><tr><th>{t('name')}</th><th>{t('status')}</th><th>{t('created')}</th></tr></thead>
        <tbody data-empty={t('noEntries')}>{tenants.map((c) => <tr key={c.id}><td>{c.name}</td><td>{stateText(c.status)}</td><td>{formatDateTime(c.created_at)}</td></tr>)}</tbody></table></div>
    </div>
  )
}

function SessionsSection() {
  const t = useT()
  const toast = useUiStore((s) => s.toast)
  const [sessions, setSessions] = useState<any[]>([])
  const load = useCallback(async () => {
    try { setSessions((await api('/api/v1/admin/sessions')).json.sessions ?? []) }
    catch (e) { toast(errorText(e, 'errGeneric'), 'E') }
  }, [toast])
  useEffect(() => { void load() }, [load])
  return (
    <div>
      <SectionTitle>{t('sessions')}</SectionTitle>
      <button type="button" className="sap-btn" onClick={() => void load()}>{t('refresh')}</button>
      <div className="sap-admin-scroll"><table className="sap-admin-table"><thead><tr><th>{t('user')}</th><th>{t('created')}</th><th>{t('lastActivity')}</th><th>{t('validUntil')}</th><th>{t('action')}</th></tr></thead>
        <tbody data-empty={t('noEntries')}>{sessions.map((s) => (
          <tr key={s.id}><td>{s.username}</td><td>{formatDateTime(s.created_at)}</td>
            <td>{formatDateTime(s.last_activity)}</td><td>{formatDateTime(s.expires_at)}</td>
            <td><button type="button" className="sap-btn" onClick={async () => {
              try { await api(`/api/v1/admin/sessions/${s.id}`, { method: 'DELETE' }); await load(); toast({ key: 'sessionEnded' }, 'S') }
              catch (e) { toast(errorText(e, 'errGeneric'), 'E') }
            }}>{t('endSession')}</button></td></tr>
        ))}</tbody></table></div>
    </div>
  )
}

const AUDIT_ROWS = 100

function AuditSection() {
  const t = useT()
  const toast = useUiStore((s) => s.toast)
  const [entries, setEntries] = useState<any[]>([])
  const [filter, setFilter] = useState({ actor: '', action: '', obj_type: '' })
  const buildQuery = () => {
    const p = new URLSearchParams()
    if (filter.actor) p.set('actor', filter.actor)
    if (filter.action) p.set('action', filter.action)
    if (filter.obj_type) p.set('obj_type', filter.obj_type)
    return p
  }
  const load = useCallback(async () => {
    try { setEntries((await api(`/api/v1/admin/audit?limit=${AUDIT_ROWS}&${buildQuery()}`)).json.entries ?? []) }
    catch (e) { toast(errorText(e, 'errGeneric'), 'E') }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [toast])
  useEffect(() => { void load() }, [load])
  // Der Export enthält alle Einträge zum Filter, nicht nur die angezeigten.
  const exportAs = async (format: 'json' | 'csv') => {
    const token = useAuthStore.getState().token
    try {
      const res = await apiFetch(`${sessionApiBase()}/api/v1/admin/audit/export?${buildQuery()}&format=${format}`, { headers: { Authorization: `Bearer ${token}` } })
      if (!res.ok) throw await responseError(res, 'errExport')
      // Der Server bricht die Verbindung ab, wenn er nicht alles liefern kann.
      const text = await res.text().catch(() => { throw new UiError('errExportIncomplete') })
      downloadText(`audit-log.${format}`, text, format === 'csv' ? 'text/csv' : 'application/json')
    } catch (e) { toast(errorText(e, 'errExport'), 'E') }
  }
  return (
    <div>
      <SectionTitle>{t('auditLog')}</SectionTitle>
      <div className="sap-admin-form">
        <label>{t('actor')}<input className="sap-field" value={filter.actor} onChange={(e) => setFilter({ ...filter, actor: e.target.value })} /></label>
        <label>{t('action')}<input className="sap-field" value={filter.action} onChange={(e) => setFilter({ ...filter, action: e.target.value })} /></label>
        <label>{t('objectType')}<input className="sap-field" value={filter.obj_type} onChange={(e) => setFilter({ ...filter, obj_type: e.target.value })} /></label>
        <button type="button" className="sap-btn sap-btn-primary" onClick={() => void load()}>{t('applyFilter')}</button>
        <button type="button" className="sap-btn" onClick={() => void exportAs('json')}>{t('exportAs', { format: 'JSON' })}</button>
        <button type="button" className="sap-btn" onClick={() => void exportAs('csv')}>{t('exportAs', { format: 'CSV' })}</button>
      </div>
      <div className="sap-admin-scroll"><table className="sap-admin-table"><thead><tr><th>{t('time')}</th><th>{t('actor')}</th><th>{t('action')}</th><th>{t('object')}</th><th>{t('hash')}</th></tr></thead>
        <tbody data-empty={t('noEntries')}>{entries.map((e) => (
          <tr key={e.id}><td>{formatDateTime(e.created_at)}</td><td title={e.actor}>{e.actor_name || e.actor}</td><td>{e.action}</td>
            <td>{e.obj_type}:{e.obj_id}</td><td className="sap-mono">{String(e.hash).slice(0, 12)}…</td></tr>
        ))}</tbody></table></div>
      {entries.length >= AUDIT_ROWS && <p className="sap-help-info">{t('auditLimited', { n: AUDIT_ROWS })}</p>}
    </div>
  )
}

function MessagesSection() {
  const t = useT()
  const toast = useUiStore((s) => s.toast)
  const [msgs, setMsgs] = useState<any[]>([])
  const [form, setForm] = useState({ title: '', body: '', severity: 'info', global: false })
  const load = useCallback(async () => {
    try { setMsgs((await api('/api/v1/admin/messages')).json.messages ?? []) }
    catch (e) { toast(errorText(e, 'errGeneric'), 'E') }
  }, [toast])
  useEffect(() => { void load() }, [load])
  return (
    <div>
      <SectionTitle>{t('systemMessages')}</SectionTitle>
      <div className="sap-admin-form">
        <label>{t('title')}<input className="sap-field" value={form.title} onChange={(e) => setForm({ ...form, title: e.target.value })} /></label>
        <label>{t('text')}<input className="sap-field" value={form.body} onChange={(e) => setForm({ ...form, body: e.target.value })} /></label>
        <label>{t('severity')}
          <select className="sap-field" value={form.severity} onChange={(e) => setForm({ ...form, severity: e.target.value })}>
            {['info', 'warning', 'critical', 'maintenance'].map((v) => <option key={v} value={v}>{stateText(v)}</option>)}
          </select>
        </label>
        <label className="sap-check">
          <input type="checkbox" checked={form.global} onChange={(e) => setForm({ ...form, global: e.target.checked })} /> {t('globalAll')}
        </label>
        <button type="button" className="sap-btn sap-btn-primary" onClick={async () => {
          try { await api('/api/v1/admin/messages', { method: 'POST', body: JSON.stringify(form) }); await load(); toast({ key: 'messageCreated' }, 'S') }
          catch (e) { toast(errorText(e, 'errGeneric'), 'E') }
        }}>{t('createItem')}</button>
      </div>
      <div className="sap-admin-scroll"><table className="sap-admin-table"><thead><tr><th>{t('title')}</th><th>{t('text')}</th><th>{t('severity')}</th><th>{t('scope')}</th><th>{t('from')}</th></tr></thead>
        <tbody data-empty={t('noEntries')}>{msgs.map((m) => <tr key={m.id}><td>{m.title}</td><td>{m.body}</td><td>{stateText(m.severity)}</td><td>{m.global ? t('scopeGlobal') : t('client')}</td><td>{m.created_by}</td></tr>)}</tbody></table></div>
    </div>
  )
}

function ApiKeysSection() {
  const t = useT()
  const toast = useUiStore((s) => s.toast)
  const [keys, setKeys] = useState<any[]>([])
  const [form, setForm] = useState({ name: '', scopes: 'admin', expires_days: '0' })
  const [createdKey, setCreatedKey] = useState('')
  const load = useCallback(async () => {
    try { setKeys((await api('/api/v1/admin/api-keys')).json.api_keys ?? []) }
    catch (e) { toast(errorText(e, 'errGeneric'), 'E') }
  }, [toast])
  useEffect(() => { void load() }, [load])
  return (
    <div>
      <SectionTitle>{t('apiKeys')}</SectionTitle>
      <div className="sap-admin-form">
        <label>{t('name')}<input className="sap-field" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} /></label>
        <label>{t('scopesComma')}<input className="sap-field" value={form.scopes} onChange={(e) => setForm({ ...form, scopes: e.target.value })} placeholder="admin, scim, pos" /></label>
        <label>{t('validDays')}<NumberInput className="sap-field" length={5} value={form.expires_days} onChange={(expires_days) => setForm({ ...form, expires_days })} /></label>
        <button type="button" className="sap-btn sap-btn-primary" onClick={async () => {
          try {
            const r = await api('/api/v1/admin/api-keys', { method: 'POST', body: JSON.stringify({ name: form.name, scopes: form.scopes.split(',').map((x) => x.trim()).filter(Boolean), expires_days: Number(form.expires_days) }) })
            setCreatedKey(r.json.key ?? '')
            await load()
            toast({ key: 'keyCreated' }, 'S')
          } catch (e) { toast(errorText(e, 'errGeneric'), 'E') }
        }}>{t('createItem')}</button>
      </div>
      {createdKey && (
        <div className="sap-secret-note">
          {t('keyNew')} <strong className="sap-mono">{createdKey}</strong>{' '}
          <button type="button" className="sap-btn" onClick={() => void copyText(createdKey).then((ok) => { if (!ok) toast({ key: 'gridCopyFailed' }, 'E') })}>{t('copy')}</button>
        </div>
      )}
      <div className="sap-admin-scroll"><table className="sap-admin-table"><thead><tr><th>{t('name')}</th><th>{t('scopes')}</th><th>{t('lastUsedAt')}</th><th>{t('expires')}</th><th>{t('status')}</th><th>{t('action')}</th></tr></thead>
        <tbody data-empty={t('noEntries')}>{keys.map((k) => (
          <tr key={k.id}><td>{k.name}</td><td>{(k.scopes ?? []).join(', ')}</td>
            <td>{k.last_used_at ? formatDateTime(k.last_used_at) : '—'}</td>
            <td>{k.expires_at ? formatDateTime(k.expires_at) : '∞'}</td>
            <td>{k.revoked_at ? t('revoked') : t('state_active')}</td>
            <td>{!k.revoked_at && <button type="button" className="sap-btn" onClick={async () => {
              try { await api(`/api/v1/admin/api-keys/${k.id}`, { method: 'DELETE' }); await load(); toast({ key: 'keyRevoked' }, 'S') }
              catch (e) { toast(errorText(e, 'errGeneric'), 'E') }
            }}>{t('revoke')}</button>}</td></tr>
        ))}</tbody></table></div>
    </div>
  )
}

function WebhooksSection() {
  const t = useT()
  const toast = useUiStore((s) => s.toast)
  const [hooks, setHooks] = useState<any[]>([])
  const [form, setForm] = useState({ name: '', url: '', secret_env: '', events: '' })
  const load = useCallback(async () => {
    try { setHooks((await api('/api/v1/admin/webhooks')).json.webhooks ?? []) }
    catch (e) { toast(errorText(e, 'errGeneric'), 'E') }
  }, [toast])
  useEffect(() => { void load() }, [load])
  return (
    <div>
      <SectionTitle>{t('webhooks')}</SectionTitle>
      <div className="sap-admin-form">
        <label>{t('name')}<input className="sap-field" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} /></label>
        <label>URL<input className="sap-field" value={form.url} onChange={(e) => setForm({ ...form, url: e.target.value })} placeholder="https://…" /></label>
        <label>{t('secretEnv')}<input className="sap-field" value={form.secret_env} onChange={(e) => setForm({ ...form, secret_env: e.target.value })} placeholder="TALVIX_CONN_WEBHOOK_SECRET" /></label>
        <label>{t('eventsComma')}<input className="sap-field" value={form.events} onChange={(e) => setForm({ ...form, events: e.target.value })} placeholder="user.created" /></label>
        <button type="button" className="sap-btn sap-btn-primary" onClick={async () => {
          try { await api('/api/v1/admin/webhooks', { method: 'POST', body: JSON.stringify({ name: form.name, url: form.url, secret_env: form.secret_env || undefined, events: form.events ? form.events.split(',').map((x) => x.trim()).filter(Boolean) : [] }) }); await load(); toast({ key: 'webhookCreated' }, 'S') }
          catch (e) { toast(errorText(e, 'errGeneric'), 'E') }
        }}>{t('create')}</button>
      </div>
      <div className="sap-admin-scroll"><table className="sap-admin-table"><thead><tr><th>{t('name')}</th><th>URL</th><th>{t('events')}</th><th>{t('enabled')}</th><th>{t('actions')}</th></tr></thead>
        <tbody data-empty={t('noEntries')}>{hooks.map((h) => (
          <tr key={h.id}><td>{h.name}</td><td className="sap-mono">{h.url}</td>
            <td>{(h.events ?? []).join(', ') || t('allEvents')}</td><td>{h.enabled ? t('yes') : t('no')}</td>
            <td><div className="sap-actions">
              <button type="button" className="sap-btn" onClick={async () => {
                try { const r = await api(`/api/v1/admin/webhooks/${h.id}/test`, { method: 'POST', body: '{}' }); toast(r.json.error ? { key: 'testFailed', params: { reason: String(r.json.error) } } : { key: 'testStatus', params: { status: String(r.json.status) } }, r.json.error ? 'E' : 'S') }
                catch (e) { toast(errorText(e, 'errGeneric'), 'E') }
              }}>{t('test')}</button>
              <button type="button" className="sap-btn" onClick={async () => {
                try { await api(`/api/v1/admin/webhooks/${h.id}`, { method: 'DELETE' }); await load() }
                catch (e) { toast(errorText(e, 'errGeneric'), 'E') }
              }}>{t('delete')}</button>
            </div></td></tr>
        ))}</tbody></table></div>
    </div>
  )
}

function ConnectorsSection() {
  const t = useT()
  const toast = useUiStore((s) => s.toast)
  const [catalog, setCatalog] = useState<any[]>([])
  const [list, setList] = useState<any[]>([])
  const [runs, setRuns] = useState<any[]>([])
  const [form, setForm] = useState({ connector_id: 'file_csv', name: '', config: '{"content":"id;name\\n1;Alpha","delimiter":";"}', mapping: '{}', schedule_interval_minutes: '0' })
  const load = useCallback(async () => {
    try {
      setCatalog((await api('/api/v1/admin/connectors/catalog')).json.connectors ?? [])
      setList((await api('/api/v1/admin/connectors')).json.connectors ?? [])
    } catch (e) { toast(errorText(e, 'errGeneric'), 'E') }
  }, [toast])
  useEffect(() => { void load() }, [load, t]) // t: Der Server liefert den Katalog in der Sprache der Oberfläche

  const parseJsonField = (text: string) => {
    try { return JSON.parse(text || '{}') } catch { throw new UiError('errJsonField') }
  }
  const act = async (fn: () => Promise<any>, okMsg: UiKey | '') => {
    try { const r = await fn(); if (okMsg) toast({ key: okMsg }, 'S'); return r }
    catch (e) { toast(errorText(e, 'errGeneric'), 'E'); return null }
  }

  const selectedExample = catalog.find((c) => c.id === form.connector_id)?.example_config

  return (
    <div>
      <SectionTitle>{t('connectors')}</SectionTitle>
      <div className="sap-admin-form">
        <label>{t('type')}
          <select className="sap-field" value={form.connector_id} onChange={(e) => {
            const id = e.target.value
            setForm({ ...form, connector_id: id })
            const ex = catalog.find((c) => c.id === id)?.example_config
            if (ex) setForm((f) => ({ ...f, connector_id: id, config: ex }))
          }}>
            {catalog.map((c) => <option key={c.id} value={c.id}>{c.id} — {c.name}{c.source ? ` ${t('connectorSource')}` : ''}{c.sink ? ` ${t('connectorSink')}` : ''}</option>)}
          </select>
        </label>
        <label>{t('name')}<input className="sap-field" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} /></label>
        <label>{t('intervalMinutes')}<NumberInput className="sap-field" length={6} value={form.schedule_interval_minutes} onChange={(schedule_interval_minutes) => setForm({ ...form, schedule_interval_minutes })} /></label>
      </div>
      <label className="sap-form-block">{t('configuration', { example: '{"$env":"VAR"}' })}<br />
        <textarea className="sap-field sap-mono" value={form.config} onChange={(e) => setForm({ ...form, config: e.target.value })} />
      </label>
      <label className="sap-form-block">{t('mapping')}<br />
        <textarea className="sap-field sap-mono" value={form.mapping} onChange={(e) => setForm({ ...form, mapping: e.target.value })} />
      </label>
      {selectedExample && (
        <div className="sap-help-info">{t('example')} <code>{selectedExample}</code></div>
      )}
      <button type="button" className="sap-btn sap-btn-primary" onClick={() => void act(async () => {
        const cfg = parseJsonField(form.config)
        const map = parseJsonField(form.mapping)
        await api('/api/v1/admin/connectors', { method: 'POST', body: JSON.stringify({ connector_id: form.connector_id, name: form.name, config: cfg, mapping: map, schedule_interval_minutes: Number(form.schedule_interval_minutes), enabled: true }) })
        await load()
      }, 'connectorCreated')}>{t('connectorCreate')}</button>

      <div className="sap-admin-scroll"><table className="sap-admin-table">
        <thead><tr><th>{t('name')}</th><th>{t('type')}</th><th>{t('interval')}</th><th>{t('lastUsed')}</th><th>{t('actions')}</th></tr></thead>
        <tbody data-empty={t('noEntries')}>{list.map((c) => (
          <tr key={c.id}><td>{c.name}</td><td>{c.connector_id}</td><td>{c.schedule_interval_minutes || '—'}</td>
            <td>{c.last_run_at ? formatDateTime(c.last_run_at) : '—'}</td>
            <td><div className="sap-actions">
              <button type="button" className="sap-btn" onClick={() => void act(async () => {
                const r = await api(`/api/v1/admin/connectors/${c.id}/test`, { method: 'POST', body: '{}' })
                toast(r.json.ok ? { key: 'connectionOk' } : { key: 'errorReason', params: { reason: String(r.json.error) } }, r.json.ok ? 'S' : 'E')
              }, '')}>{t('test')}</button>
              <button type="button" className="sap-btn" onClick={() => void act(async () => {
                const r = await api(`/api/v1/admin/connectors/${c.id}/run`, { method: 'POST', body: JSON.stringify({ dry_run: true }) })
                await load()
                toast({ key: 'dryRunResult', params: { n: r.json.rows_seen ?? 0 } }, r.json.status === 'ok' ? 'S' : 'E')
                if (r.json.preview) toast({ key: 'preview', params: { row: JSON.stringify(r.json.preview[0] ?? {}) } }, 'I')
              }, '')}>{t('dryRun')}</button>
              <button type="button" className="sap-btn" onClick={() => void act(async () => {
                const r = await api(`/api/v1/admin/connectors/${c.id}/run`, { method: 'POST', body: JSON.stringify({ dry_run: false }) })
                await load()
                toast({ key: 'runResult', params: { read: r.json.rows_seen ?? 0, written: r.json.rows_written ?? 0 } }, r.json.status === 'ok' ? 'S' : 'E')
              }, '')}>{t('runNow')}</button>
              <button type="button" className="sap-btn" onClick={() => void act(async () => {
                const r = await api(`/api/v1/admin/connectors/${c.id}/runs`, {})
                setRuns(r.json.runs ?? [])
              }, '')}>{t('runs')}</button>
              <button type="button" className="sap-btn" onClick={() => void act(async () => {
                await api(`/api/v1/admin/connectors/${c.id}`, { method: 'DELETE' }); await load()
              }, 'connectorDeleted')}>{t('delete')}</button>
            </div></td></tr>
        ))}</tbody>
      </table></div>

      {runs.length > 0 && (
        <div className="sap-admin-scroll"><table className="sap-admin-table">
          <thead><tr><th>{t('run')}</th><th>{t('status')}</th><th>{t('rowsRead')}</th><th>{t('rowsWritten')}</th><th>{t('dry')}</th><th>{t('error')}</th></tr></thead>
          <tbody data-empty={t('noEntries')}>{runs.map((r) => <tr key={r.id}><td>#{r.id}</td><td>{stateText(r.status)}</td><td>{r.rows_seen}</td><td>{r.rows_written}</td><td>{r.dry_run ? t('yes') : t('no')}</td><td>{r.error ?? '—'}</td></tr>)}</tbody>
        </table></div>
      )}
    </div>
  )
}

const SECTIONS: Array<{ id: Section; label: UiKey }> = [
  { id: 'users', label: 'users' },
  { id: 'roles', label: 'roles' },
  { id: 'tenants', label: 'clients' },
  { id: 'sessions', label: 'sessions' },
  { id: 'audit', label: 'auditLog' },
  { id: 'messages', label: 'systemMessages' },
  { id: 'apikeys', label: 'apiKeys' },
  { id: 'webhooks', label: 'webhooks' },
  { id: 'connectors', label: 'connectors' },
]

export function AdminPanel() {
  const t = useT()
  const [section, setSection] = useState<Section>('users')
  return (
    <div className="sap-admin">
      <nav className="sap-admin-nav" aria-label={t('administration')}>
        {SECTIONS.map((s) => (
          <button
            key={s.id}
            type="button"
            className="sap-btn"
            data-active={section === s.id}
            aria-current={section === s.id ? 'page' : undefined}
            onClick={() => setSection(s.id)}
          >
            {t(s.label)}
          </button>
        ))}
      </nav>
      <div className="sap-admin-content">
        {section === 'users' && <UsersSection />}
        {section === 'roles' && <RolesSection />}
        {section === 'tenants' && <TenantsSection />}
        {section === 'sessions' && <SessionsSection />}
        {section === 'audit' && <AuditSection />}
        {section === 'messages' && <MessagesSection />}
        {section === 'apikeys' && <ApiKeysSection />}
        {section === 'webhooks' && <WebhooksSection />}
        {section === 'connectors' && <ConnectorsSection />}
      </div>
    </div>
  )
}
