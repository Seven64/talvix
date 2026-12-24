// Main App component - SAP-GUI-inspirierte Shell (TALVIX): Logon-Fenster mit
// Systemauswahl, Titelleiste, Menüs, Symbolleiste, Easy Access, Dynpro-Renderer,
// Sitzungs-Tabs, Auto-Lock, Command-Palette, Verwaltungsansicht, Statuszeile.
import React, { useEffect, useCallback, useMemo, useRef, useState } from 'react'
import type { Message, TableControl, TablePick } from '@shared/types'
import { offersFunction, useTransactionStore } from './stores/transactionStore'
import { useAuthStore, sessionApiBase } from './stores/authStore'
import { useSystemsStore } from './stores/systemsStore'
import { ACCENTS, THEMES, nextOf, useUiStore, type UiLanguage } from './stores/uiStore'
import { LANGUAGES, errorText, tx, useT, type UiKey, type UiText } from './i18n'
import { ScreenField, fieldId } from './components/ScreenField'
import { TableControlComponent, setCell, type CellHelp } from './components/TableControl'
import { NumberInput } from './components/NumberInput'
import { Modal } from './components/Modal'
import { ValueHelpDialog } from './components/ValueHelpDialog'
import { GuiStatus } from './components/GuiStatus'
import { CommandField, StatusBar } from './components/CommandField'
import { SystemsManager } from './components/SystemsManager'
import { AdminPanel } from './components/AdminPanel'
import { CommandPalette, type PaletteAction } from './components/CommandPalette'
import { TalvixLogo } from './components/Logo'
import { Icon } from './components/Icon'
import { apiFetch } from '@/services/http'
import { getWebSocketService } from '@/services/websocket'
import { getMockWebSocketService } from '@/services/websocket.mock'
import './styles/globals.css'
import './styles/sap.css'

const LOCK_KEY = 'talvix-locked'

/* ---------------- Easy-Access-Baum ---------------- */
interface TreeNode { title: UiKey; code?: string; children?: TreeNode[] }

type TxnCode = UiKey extends infer K ? K extends `txn${infer C}` ? C : never : never
const leaves = (...codes: TxnCode[]): TreeNode[] => codes.map((code) => ({ title: `txn${code}`, code }))

const EASY_ACCESS: TreeNode[] = [
  { title: 'favorites', children: leaves('ME21N', 'VA01', 'MM01', 'SU01') },
  {
    title: 'navLogistics',
    children: [
      {
        title: 'navMaterials',
        children: [
          { title: 'navPurchaseOrder', children: leaves('ME21N', 'ME22N', 'ME23N') },
          { title: 'navMaterial', children: leaves('MM01', 'MM02', 'MM03') },
          { title: 'navStock', children: leaves('MIGO', 'MMBE', 'MB51') },
        ],
      },
      { title: 'navSales', children: leaves('VA01', 'VA02', 'VA03', 'VL01N', 'VF01') },
    ],
  },
  { title: 'navAccounting', children: leaves('FB50', 'FBL3N', 'MIRO') },
  { title: 'administration', children: leaves('SU01') },
]

const FAVORITES = leaves('ME21N', 'ME22N', 'VA01', 'MM01', 'SU01')

function flattenLeaves(nodes: TreeNode[], out: TreeNode[] = []): TreeNode[] {
  for (const n of nodes) {
    if (n.code) out.push(n)
    if (n.children) flattenLeaves(n.children, out)
  }
  return out
}

function TreeNodeView({ node, path, expanded, onToggle, onStart, activeCode }: {
  node: TreeNode
  path: string
  expanded: Set<string>
  onToggle: (path: string) => void
  onStart: (code: string) => void
  activeCode: string | null
}) {
  const t = useT()
  const isFolder = !!node.children?.length
  if (!isFolder) {
    return (
      <button
        type="button"
        className={`sap-tree-node-btn sap-tree-leaf${node.code === activeCode ? ' sap-tree-active' : ''}`}
        onClick={() => node.code && onStart(node.code)}
      >
        <span className="sap-tree-caret" />
        <span className="sap-tree-code">{node.code}</span>
        <span className="sap-tree-desc">{t(node.title)}</span>
      </button>
    )
  }
  const open = expanded.has(path)
  return (
    <div>
      <button type="button" className="sap-tree-node-btn sap-tree-folder" aria-expanded={open} onClick={() => onToggle(path)}>
        <span className="sap-tree-caret">
          <Icon name={open ? 'chevron-down' : 'chevron-right'} />
        </span>
        <span>{t(node.title)}</span>
      </button>
      {open && (
        <div className="sap-tree-children">
          {node.children!.map((child) => (
            <TreeNodeView
              key={child.title + (child.code ?? '')}
              node={child}
              path={`${path}/${child.title}`}
              expanded={expanded}
              onToggle={onToggle}
              onStart={onStart}
              activeCode={activeCode}
            />
          ))}
        </div>
      )}
    </div>
  )
}

/* ---------------- Logon-Fenster (SAP-Logon-Stil, modern) ---------------- */
function LoginView() {
  const t = useT()
  const authState = useAuthStore()
  const { login, verifyMfa, demoMode, mfaChallenge } = authState
  const systemsState = useSystemsStore()
  const ui = useUiStore()
  const selectedSystem = systemsState.selected()

  const [tenant, setTenant] = useState(demoMode ? 'DEMO' : (selectedSystem?.tenant ?? ''))
  const [username, setUsername] = useState(demoMode ? 'demo' : '')
  const [password, setPassword] = useState(demoMode ? 'demo' : '')
  const [mfaCode, setMfaCode] = useState('')
  const [isLoading, setIsLoading] = useState(false)
  const [error, setError] = useState<UiText>('')
  const [showSystems, setShowSystems] = useState(false)

  const secretsAvailable = typeof window !== 'undefined' && !!window.talvixSecrets
  const credKey = selectedSystem ? `conn:${selectedSystem.id}|${tenant.trim().toUpperCase()}|${username.trim()}` : null

  // Gespeichertes Passwort (DPAPI) vorbefüllen, wenn Remember aktiv ist
  useEffect(() => {
    if (demoMode || !ui.rememberPassword || !window.talvixSecrets || !credKey || password) return
    void window.talvixSecrets.load(credKey).then((saved) => {
      if (saved) setPassword(saved)
    })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [credKey, ui.rememberPassword])

  const saveCredentialIfNeeded = async () => {
    if (ui.rememberPassword && window.talvixSecrets && credKey && password) {
      try { await window.talvixSecrets.save(credKey, password) } catch { /* optional */ }
    }
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError('')
    setIsLoading(true)
    try {
      if (mfaChallenge) {
        await verifyMfa(mfaCode.trim())
      } else {
        await login({ tenant: tenant.trim(), username: username.trim(), password })
      }
      if (useAuthStore.getState().isAuthenticated) {
        useSystemsStore.getState().markUsed(selectedSystem?.id ?? '')
        await saveCredentialIfNeeded()
      }
    } catch (err) {
      setError(errorText(err, 'errLogin'))
    } finally {
      setIsLoading(false)
    }
  }

  const clearForm = () => {
    setTenant(demoMode ? 'DEMO' : (selectedSystem?.tenant ?? ''))
    setUsername(demoMode ? 'demo' : '')
    setPassword(demoMode ? 'demo' : '')
    setMfaCode('')
    setError('')
    if (mfaChallenge) useAuthStore.setState({ mfaChallenge: null })
  }

  const canSubmit = !isLoading && (mfaChallenge ? mfaCode.trim().length >= 6 : !!tenant.trim() && !!username.trim() && !!password)

  return (
    <div className="sap-logon-bg">
      <div className="sap-logon-window">
        <div className="sap-logon-titlebar">
          <TalvixLogo size={24} />
          <span className="sap-logon-system">{t('system')} {selectedSystem?.name ?? 'TALVIX-01'}</span>
        </div>
        <form onSubmit={handleSubmit}>
          <div className="sap-logon-body">
            <h1 className="sap-logon-heading">{mfaChallenge ? t('password2fa') : t('loginTitle')}</h1>
            <p className="sap-logon-sub">{mfaChallenge ? t('mfaSub') : t('loginSub')}</p>

            {demoMode && !mfaChallenge && (
              <div className="sap-logon-demo">{t('demoHint')}</div>
            )}

            {!mfaChallenge && (
              <>
                <div className="sap-logon-row">
                  <label htmlFor="logon-system">{t('system')}</label>
                  <div className="sap-logon-connection">
                    <select
                      id="logon-system"
                      className="sap-field"
                      value={selectedSystem?.id ?? ''}
                      onChange={(e) => {
                        systemsState.select(e.target.value)
                        const sys = useSystemsStore.getState().systems.find((s) => s.id === e.target.value)
                        if (sys?.tenant) setTenant(sys.tenant)
                      }}
                      disabled={isLoading || systemsState.systems.length === 0}
                    >
                      {systemsState.systems.length === 0 && <option value="">{t('noSystem')}</option>}
                      {systemsState.systems.map((s) => (
                        <option key={s.id} value={s.id}>{s.name} ({s.env}) — {s.url}</option>
                      ))}
                    </select>
                    <button type="button" className="sap-btn" onClick={() => setShowSystems(true)} disabled={isLoading}>
                      {t('connections')}
                    </button>
                  </div>
                </div>
                <div className="sap-logon-row">
                  <label htmlFor="logon-tenant">{t('client')}</label>
                  <input
                    id="logon-tenant"
                    className="sap-field"
                    type="text"
                    value={tenant}
                    onChange={(e) => setTenant(e.target.value)}
                    placeholder={t('clientPlaceholder')}
                    disabled={isLoading}
                    autoComplete="organization"
                    autoFocus
                  />
                </div>
                <div className="sap-logon-row">
                  <label htmlFor="logon-user">{t('user')}</label>
                  <input
                    id="logon-user"
                    className="sap-field"
                    type="text"
                    value={username}
                    onChange={(e) => setUsername(e.target.value)}
                    placeholder={t('username')}
                    disabled={isLoading}
                    autoComplete="username"
                  />
                </div>
                <div className="sap-logon-row">
                  <label htmlFor="logon-password">{t('password')}</label>
                  <input
                    id="logon-password"
                    className="sap-field"
                    type="password"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    placeholder={t('password')}
                    disabled={isLoading}
                    autoComplete="current-password"
                  />
                </div>
                <div className="sap-logon-row">
                  <label className="sap-check">
                    <input
                      type="checkbox"
                      checked={ui.rememberPassword}
                      onChange={(e) => ui.setRememberPassword(e.target.checked)}
                      disabled={!secretsAvailable || isLoading}
                      title={secretsAvailable ? t('rememberEncrypted') : t('rememberDesktopOnly')}
                    />
                    <span className={secretsAvailable ? undefined : 'sap-muted'}>{t('rememberPassword')}</span>
                  </label>
                </div>
              </>
            )}

            {mfaChallenge && (
              <div className="sap-logon-row">
                <label htmlFor="logon-mfa">{t('password2fa')}</label>
                <NumberInput
                  id="logon-mfa"
                  className="sap-field"
                  numberType="NUMC"
                  length={6}
                  autoComplete="one-time-code"
                  value={mfaCode}
                  onChange={setMfaCode}
                  placeholder="123456"
                  disabled={isLoading}
                  autoFocus
                />
              </div>
            )}

            <div className="sap-logon-row">
              <label htmlFor="logon-language">{t('language')}</label>
              <select
                id="logon-language"
                className="sap-field"
                value={ui.language}
                onChange={(e) => ui.setLanguage(e.target.value as UiLanguage)}
                disabled={isLoading}
              >
                {Object.entries(LANGUAGES).map(([id, name]) => <option key={id} value={id}>{name}</option>)}
              </select>
            </div>
          </div>

          {error && <div className="sap-logon-error" role="alert">{tx(error)}</div>}

          <div className="sap-logon-buttons">
            <button type="button" className="sap-btn" onClick={clearForm} disabled={isLoading}>
              {t('cancel')}
            </button>
            <button type="submit" className="sap-btn sap-btn-primary" disabled={!canSubmit}>
              {isLoading ? t('loggingOn') : (mfaChallenge ? t('verify') : t('logOn'))}
            </button>
          </div>
        </form>
        <div className="sap-logon-statusbar">
          {selectedSystem ? `${selectedSystem.name} · ${selectedSystem.url}` : sessionApiBase()}
        </div>
      </div>

      {showSystems && (
        <SystemsManager
          onClose={() => setShowSystems(false)}
          onSelect={(s) => { if (s.tenant) setTenant(s.tenant); ui.toast({ key: 'systemChosen', params: { name: s.name } }, 'I') }}
        />
      )}
    </div>
  )
}

/* ---------------- Offene Wertehilfe ---------------- */
interface HelpRequest {
  title: string
  name: string
  fieldId: string
  apply: (value: string) => void
}

/* ---------------- Haupt-Shell (SAP-GUI-Stil) ---------------- */
function ScreenRenderer() {
  const t = useT()
  const {
    screen, fieldValues, tableControlData, messages, isLoading, isStarting, error, txnId, actionCode, tabs, answer,
  } = useTransactionStore()
  const { isAuthenticated, tenantName, tenantId, username, userId, logout } = useAuthStore()
  const systemsState = useSystemsStore()
  const ui = useUiStore()

  const [treeOpen, setTreeOpen] = useState(true)
  const [openMenu, setOpenMenu] = useState<string | null>(null)
  const [view, setView] = useState<'txn' | 'admin'>('txn')
  const [paletteOpen, setPaletteOpen] = useState(false)
  const [showSystems, setShowSystems] = useState(false)
  // Sperre überlebt ein Neuladen der Seite — sonst ließe sie sich mit F5 umgehen.
  const [locked, setLockedState] = useState(() => localStorage.getItem(LOCK_KEY) === '1')
  const setLocked = useCallback((on: boolean) => {
    if (on) localStorage.setItem(LOCK_KEY, '1'); else localStorage.removeItem(LOCK_KEY)
    setLockedState(on)
  }, [])
  const [lockPassword, setLockPassword] = useState('')
  const [lockError, setLockError] = useState<UiText>('')
  const [expanded, setExpanded] = useState<Set<string>>(new Set(['favorites', 'navLogistics', 'navLogistics/navMaterials', 'navLogistics/navMaterials/navPurchaseOrder']))
  const menuBarRef = useRef<HTMLDivElement>(null)

  const otherLanguage: UiLanguage = ui.language === 'de' ? 'en' : 'de'
  const selectedSystem = systemsState.selected()
  const systemLabel = selectedSystem?.name ?? 'TALVIX-01'
  const clientLabel = tenantName ?? tenantId ?? ''
  const userLabel = username ?? userId ?? ''
  const activeMessage = messages.find((m) => ['E', 'W', 'A', 'S'].includes(m.type))

  /* Theme / Akzent auf <html> anwenden */
  useEffect(() => {
    document.documentElement.dataset.theme = ui.theme
  }, [ui.theme])
  useEffect(() => {
    document.documentElement.dataset.accent = ui.accent
  }, [ui.accent])

  const showMessage = useCallback((text: UiText, type: Message['type'] = 'I') => {
    useTransactionStore.getState().showMessage(text, type)
  }, [])

  /* ----- Transaktionen: starten, Eingaben senden, verlassen ----- */
  const canSave = view === 'txn' && offersFunction(screen, 'SAVE')
  const [confirmLoss, setConfirmLoss] = useState<{ run: () => void } | null>(null)
  const [help, setHelp] = useState<HelpRequest | null>(null)

  const startTxn = useCallback(async (code: string) => {
    setView('txn')
    try {
      await useTransactionStore.getState().startTransaction(code)
    } catch (err) {
      showMessage(errorText(err, 'errStart', { code }), 'E')
    }
  }, [showMessage])

  // Verlassen mit Rückfrage, wenn ungesicherte Eingaben verloren gingen.
  const leaveTab = useCallback((id: string | null, then?: () => void) => {
    const st = useTransactionStore.getState()
    const target = id === st.txnId ? st : st.tabs.find((tab) => tab.id === id)
    if (!id || !target) { then?.(); return }
    if (target.isLoading || st.isStarting) {
      useUiStore.getState().toast({ key: 'waitForAction' }, 'W')
      return
    }
    const run = () => { useTransactionStore.getState().closeTab(id); then?.() }
    if (target.dirtyScreens.length > 0) setConfirmLoss({ run })
    else run()
  }, [])

  const closeTxn = useCallback(() => leaveTab(useTransactionStore.getState().txnId), [leaveTab])

  const sendOkCode = useCallback(async (okCode: string, pick?: TablePick) => {
    if (okCode !== 'BACK' && okCode !== 'PICK') {
      // Unvollständiges Datum: Der Server bekäme sonst einen halben Wert.
      const partial = [...document.querySelectorAll<HTMLInputElement>('.sap-screen-scroll input[data-date]')]
        .find((input) => !input.validity.valid)
      if (partial) { partial.focus(); partial.reportValidity(); return }
    }
    const id = useTransactionStore.getState().txnId
    try {
      await useTransactionStore.getState().sendInput(okCode, pick)
    } catch (err) {
      // Bei inzwischen anderem Tab steht der Fehler bereits im richtigen Snapshot
      if (useTransactionStore.getState().txnId === id) {
        showMessage(errorText(err, 'errRequest'), 'E')
      }
    }
  }, [showMessage])

  const sendEnter = useCallback(() => void sendOkCode('ENTER'), [sendOkCode])

  const handleFieldChange = useCallback((name: string, value: unknown) => {
    useTransactionStore.getState().setFieldValue(name, value)
  }, [])

  const openFieldHelp = useCallback((name: string) => {
    const st = useTransactionStore.getState()
    const field = st.screen?.fields.find((f) => f.name === name)
    if (!field?.value_help || st.isLoading) return
    setHelp({
      title: field.label || name, name: field.value_help, fieldId: fieldId(name),
      apply: (value) => useTransactionStore.getState().setFieldValue(name, value),
    })
  }, [])

  const openCellHelp = useCallback((control: TableControl, cell: CellHelp) => {
    const column = control.columns[cell.col]
    if (!column?.value_help || useTransactionStore.getState().isLoading) return
    setHelp({
      title: column.header, name: column.value_help, fieldId: cell.fieldId,
      apply: (value) => useTransactionStore.getState().updateTable(control.name,
        (rows) => setCell(rows, cell.row, cell.col, control.columns.length, value)),
    })
  }, [])

  const handleFunctionPress = useCallback((code: string) => {
    if (code === 'HELP') {
      showMessage({ key: 'helpText' }, 'I')
    } else if (code === 'EXIT' || code === 'CANCEL' || code === 'F12') {
      closeTxn()
    } else if (code === 'BACK' || code === 'F3') {
      // Zurück verwirft die Eingaben einer Erfassungsmaske
      const st = useTransactionStore.getState()
      const back = () => void sendOkCode('BACK')
      if (st.screen && offersFunction(st.screen, 'SAVE') && st.dirtyScreens.includes(st.screen.screen_id)) setConfirmLoss({ run: back })
      else back()
    } else {
      void sendOkCode(code)
    }
  }, [sendOkCode, showMessage, closeTxn])

  // Text im Befehlsfeld: Funktionscode der aktuellen Maske, sonst neue Transaktion
  const handleActionCode = useCallback((code: string) => {
    const st = useTransactionStore.getState()
    if (st.txnId && (code === 'ENTER' || offersFunction(st.screen, code))) {
      setView('txn')
      handleFunctionPress(code)
    } else {
      void startTxn(code)
    }
  }, [handleFunctionPress, startTxn])

  const handleLeaveCommand = useCallback((nextCode?: string) => {
    leaveTab(useTransactionStore.getState().txnId, nextCode ? () => void startTxn(nextCode) : undefined)
  }, [leaveTab, startTxn])

  // Neue Maske: erstes Eingabefeld fokussieren, sofern der Fokus nicht bewusst woanders steht
  const screenKey = txnId && screen ? `${txnId}/${screen.screen_id}` : ''
  useEffect(() => {
    const focused = document.activeElement
    const free = !focused || focused === document.body || focused.id === 'command-field' || !!focused.closest('.sap-easyaccess')
    if (screenKey && free && !locked) document.querySelector<HTMLElement>('.sap-screen-scroll [data-value-input]')?.focus()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [screenKey])

  // Meldung zu einem Feld: dorthin springen (je Antwort, nicht beim Umschalten der Sprache)
  useEffect(() => {
    const name = screen?.messages.find((m) => m.field)?.field
    if (name && !locked) document.getElementById(fieldId(name))?.focus()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [answer, txnId])

  const doLogout = useCallback(() => { void logout() }, [logout])

  // Nach jeder Abmeldung (auch durch abgelaufene Sitzung) nichts zurücklassen,
  // was die nächste angemeldete Person sehen könnte.
  useEffect(() => {
    if (isAuthenticated) return
    useTransactionStore.getState().clearTransaction()
    setConfirmLoss(null)
    setHelp(null)
    setLocked(false)
  }, [isAuthenticated, setLocked])

  const toggleNode = useCallback((path: string) => {
    setExpanded((prev) => {
      const next = new Set(prev)
      if (next.has(path)) next.delete(path); else next.add(path)
      return next
    })
  }, [])

  /* Tastatur: F3/F12/F1, Strg+S, Strg+K */
  useEffect(() => {
    if (!isAuthenticated) return
    const onKey = (e: KeyboardEvent) => {
      const ctrl = e.ctrlKey || e.metaKey
      const key = ctrl ? `ctrl+${e.key.toLowerCase()}` : e.key
      if (!['ctrl+k', 'ctrl+s', 'F1', 'F3', 'F12'].includes(key)) return
      e.preventDefault()
      // Unter Sperre oder offenem Dialog darf nichts an der Maske ausgelöst werden
      if (locked || document.querySelector('[aria-modal="true"]')) return
      const st = useTransactionStore.getState()
      if (key === 'ctrl+k') setPaletteOpen(true)
      else if (key === 'F1') handleFunctionPress('HELP')
      else if (key === 'ctrl+s') { if (canSave) void sendOkCode('SAVE') }
      else if (st.txnId) handleFunctionPress(key)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [isAuthenticated, locked, canSave, handleFunctionPress, sendOkCode])

  /* Menüs bei Klick außerhalb schließen */
  useEffect(() => {
    if (!openMenu) return
    const onDown = (e: MouseEvent) => {
      if (menuBarRef.current && !menuBarRef.current.contains(e.target as Node)) setOpenMenu(null)
    }
    document.addEventListener('mousedown', onDown)
    return () => document.removeEventListener('mousedown', onDown)
  }, [openMenu])

  /* Systemmeldungen nach Login als Toasts */
  useEffect(() => {
    if (!isAuthenticated) return
    const token = useAuthStore.getState().token
    if (!token) return
    let cancelled = false
    void apiFetch(`${sessionApiBase()}/api/v1/messages`, { headers: { Authorization: `Bearer ${token}` } })
      .then((r) => (r.ok ? r.json() : null))
      .then((data) => {
        if (cancelled || !data?.messages) return
        for (const m of data.messages.slice(0, 3)) {
          const type = m.severity === 'critical' ? 'E' : m.severity === 'info' ? 'I' : 'W'
          ui.toast(`${m.title}${m.body ? `: ${m.body}` : ''}`, type)
        }
      })
      .catch(() => { /* offline — keine Toasts */ })
    return () => { cancelled = true }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isAuthenticated])

  /* Auto-Lock bei Inaktivität */
  const autoLockMins = ui.autoLockMinutes
  useEffect(() => {
    if (!isAuthenticated || locked || !autoLockMins) return
    let timer: ReturnType<typeof setTimeout> | undefined
    const reset = () => {
      if (timer) clearTimeout(timer)
      timer = setTimeout(() => { setLocked(true); setLockPassword(''); setLockError('') }, autoLockMins * 60_000)
    }
    const events = ['pointerdown', 'keydown', 'wheel'] as const
    events.forEach((ev) => window.addEventListener(ev, reset, { passive: true }))
    reset()
    return () => {
      if (timer) clearTimeout(timer)
      events.forEach((ev) => window.removeEventListener(ev, reset))
    }
  }, [isAuthenticated, locked, autoLockMins])

  const unlock = async (e: React.FormEvent) => {
    e.preventDefault()
    setLockError('')
    try {
      await useAuthStore.getState().verifyPassword(lockPassword)
      setLocked(false)
      setLockPassword('')
    } catch (err) {
      setLockError(errorText(err, 'errUnlock'))
    }
  }

  const paletteActions = useMemo<PaletteAction[]>(() => {
    const seen = new Set<string>()
    const txnActions: PaletteAction[] = []
    for (const leaf of flattenLeaves(EASY_ACCESS)) {
      const key = leaf.code!
      if (seen.has(key)) continue
      seen.add(key)
      txnActions.push({
        id: `txn-${key}`,
        label: t(leaf.title),
        hint: leaf.code,
        group: t('groupTransaction'),
        run: () => void startTxn(leaf.code!),
      })
    }
    return [
      ...txnActions,
      { id: 'act-admin', label: t('administration'), group: t('groupAction'), run: () => setView('admin') },
      { id: 'act-txn', label: t('gotoTransactions'), group: t('groupAction'), run: () => setView('txn') },
      { id: 'act-back', label: t('back'), hint: 'F3', group: t('groupAction'), run: () => handleFunctionPress('BACK') },
      ...(canSave ? [{ id: 'act-save', label: t('save'), hint: t('keySave'), group: t('groupAction'), run: () => void sendOkCode('SAVE') }] : []),
      { id: 'act-close', label: t('abort'), hint: 'F12', group: t('groupAction'), run: closeTxn },
      { id: 'act-theme', label: t('switchTheme', { name: t(THEMES[ui.theme]) }), group: t('groupAction'), run: () => ui.setTheme(nextOf(THEMES, ui.theme)) },
      { id: 'act-lang', label: t('switchLanguage', { name: LANGUAGES[otherLanguage] }), keywords: 'Sprache Deutsch Language English', group: t('groupAction'), run: () => ui.setLanguage(otherLanguage) },
      { id: 'act-systems', label: t('connections'), group: t('groupConnection'), run: () => setShowSystems(true) },
      ...systemsState.systems.map((sys) => ({
        id: `sys-${sys.id}`,
        label: t('switchSystem', { name: sys.name }),
        hint: sys.url,
        group: t('groupConnection'),
        run: () => { systemsState.select(sys.id); ui.toast({ key: 'systemChosenLater', params: { name: sys.name } }, 'I') },
      })),
      { id: 'act-logout', label: t('logOff'), group: t('groupAction'), run: doLogout },
    ]
  }, [startTxn, handleFunctionPress, sendOkCode, closeTxn, canSave, doLogout, systemsState, ui, otherLanguage, t])

  if (!isAuthenticated) return <LoginView />

  const menus: Array<{ label: string; items: Array<{ label: string; shortcut?: string; disabled?: boolean; action: () => void }> }> = [
    {
      label: t('menu'),
      items: [
        { label: t('toggleEasyAccess'), action: () => setTreeOpen((v) => !v) },
        { label: t('endTransaction'), shortcut: 'F12', disabled: !txnId, action: closeTxn },
        { label: t('logOff'), action: doLogout },
      ],
    },
    {
      label: t('edit'),
      items: [
        { label: t('back'), shortcut: 'F3', disabled: !txnId, action: () => handleFunctionPress('BACK') },
        { label: t('abort'), shortcut: 'F12', disabled: !txnId, action: closeTxn },
        { label: t('save'), shortcut: t('keySave'), disabled: !canSave, action: () => void sendOkCode('SAVE') },
      ],
    },
    {
      label: t('goto'),
      items: [
        { label: t('easyAccess'), action: () => setTreeOpen(true) },
        { label: t('gotoFavorite', { code: 'ME21N' }), action: () => void startTxn('ME21N') },
        { label: t('connections'), action: () => setShowSystems(true) },
      ],
    },
    {
      label: t('systemMenu'),
      items: [
        { label: t('administration'), action: () => setView(view === 'admin' ? 'txn' : 'admin') },
        {
          label: t('switchTheme', { name: t(THEMES[ui.theme]) }),
          action: () => ui.setTheme(nextOf(THEMES, ui.theme)),
        },
        {
          label: t('switchAccent', { name: t(ACCENTS[ui.accent]) }),
          action: () => ui.setAccent(nextOf(ACCENTS, ui.accent)),
        },
        {
          label: t('switchLanguage', { name: LANGUAGES[otherLanguage] }),
          action: () => ui.setLanguage(otherLanguage),
        },
        {
          label: t('autoLock', { state: autoLockMins ? t('autoLockMinutes', { n: autoLockMins }) : t('off') }),
          action: () => {
            const cycle = [0, 1, 5, 15]
            ui.setAutoLockMinutes(cycle[(cycle.indexOf(autoLockMins) + 1) % cycle.length])
          },
        },
        {
          label: t('userInfo'),
          action: () => showMessage({ key: 'userInfoText', params: { user: userLabel, client: clientLabel, system: systemLabel } }, 'I'),
        },
        { label: t('logOff'), action: doLogout },
      ],
    },
    {
      label: t('helpMenu'),
      items: [
        { label: t('shortcuts'), action: () => handleFunctionPress('HELP') },
        { label: t('about'), action: () => showMessage({ key: 'aboutText' }, 'I') },
      ],
    },
  ]

  return (
    <div className="sap-shell">
      {/* Titelleiste */}
      <div className="sap-titlebar">
        <TalvixLogo size={16} />
        <span className="sap-title-meta">
          {view === 'admin' ? t('administration') : actionCode ? `${actionCode} — ${screen?.title || t('transaction')}` : t('easyAccess')}
        </span>
        <span className="sap-title-meta">
          {t('sessionInfo', { system: systemLabel, client: clientLabel, user: userLabel })}
        </span>
      </div>

      {/* Menüleiste */}
      <div className="sap-menubar" ref={menuBarRef}>
        {menus.map((menu) => (
          <div className="sap-menu-wrap" key={menu.label}>
            <button
              type="button"
              className="sap-menu-item"
              data-open={openMenu === menu.label}
              onClick={() => setOpenMenu(openMenu === menu.label ? null : menu.label)}
            >
              {menu.label}
            </button>
            {openMenu === menu.label && (
              <div className="sap-menu-dropdown">
                {menu.items.map((item) => (
                  <button
                    key={item.label}
                    type="button"
                    disabled={item.disabled}
                    onClick={() => { setOpenMenu(null); item.action() }}
                  >
                    <span>{item.label}</span>
                    {item.shortcut && <span className="sap-menu-key">{item.shortcut}</span>}
                  </button>
                ))}
              </div>
            )}
          </div>
        ))}
        <span className="sap-spacer" />
        <button type="button" className="sap-btn sap-btn-quiet" onClick={() => setPaletteOpen(true)} title={t('paletteTitle')}>
          <Icon name="search" />{t('searchVerb')}<kbd className="sap-menu-key">{t('keyPalette')}</kbd>
        </button>
        <button type="button" className="sap-btn sap-btn-quiet" onClick={doLogout}>
          {t('logOff')}
        </button>
      </div>

      {/* Symbolleiste */}
      <div className="sap-toolbar">
        <button type="button" className="sap-tbtn" title={`${t('back')} (F3)`} disabled={!txnId} onClick={() => handleFunctionPress('BACK')}><Icon name="back" /><span>{t('back')}</span></button>
        <button type="button" className="sap-tbtn" title={`${t('exit')} (Shift+F3)`} disabled={!txnId} onClick={closeTxn}><Icon name="exit" /><span>{t('exit')}</span></button>
        <button type="button" className="sap-tbtn" title={`${t('abort')} (F12)`} disabled={!txnId} onClick={closeTxn}><Icon name="cancel" /><span>{t('abort')}</span></button>
        <span className="sap-toolbar-sep" />
        <button type="button" className="sap-tbtn" title={`${t('save')} (${t('keySave')})`} disabled={!canSave} onClick={() => void sendOkCode('SAVE')}><Icon name="save" /><span>{t('save')}</span></button>
        <button type="button" className="sap-tbtn" title={t('print')} disabled={!txnId || view !== 'txn'} onClick={() => window.print()}><Icon name="print" /><span>{t('print')}</span></button>
        <span className="sap-toolbar-sep" />
        <button type="button" className="sap-tbtn" title={`${t('help')} (F1)`} onClick={() => handleFunctionPress('HELP')}><Icon name="help" /><span>{t('help')}</span></button>
        <span className="sap-toolbar-sep" />
        <button type="button" className="sap-tbtn" title={t('administration')} onClick={() => setView(view === 'admin' ? 'txn' : 'admin')}>
          <Icon name="settings" /><span>{t('administration')}</span>
        </button>
        <span className="sap-spacer" />
        <button type="button" className="sap-tbtn" title={t('toggleEasyAccess')} onClick={() => setTreeOpen((v) => !v)}>
          <Icon name="sidebar" /><span>{t('easyAccess')}</span>
        </button>
      </div>

      {/* Befehlsfeld-Zeile */}
      <div className="sap-commandrow">
        <span className="sap-command-label">{t('command')}</span>
        <CommandField onActionCode={handleActionCode} onLeave={handleLeaveCommand} />
        <span className="sap-spacer" />
        {(isLoading || isStarting) && <span role="status" className="sap-busy">{t('busy')}</span>}
        {error && <span className="sap-error-line">{tx(error)}</span>}
      </div>

      {/* Sitzungs-Tabs */}
      {view === 'txn' && tabs.length > 0 && (
        <div className="sap-tabs" role="tablist" aria-label={t('openTransactions')}>
          {tabs.map((tab) => {
            const active = tab.id === txnId
            return (
              <div key={tab.id} role="presentation" className={`sap-tab${active ? ' sap-tab-active' : ''}`}>
                <button
                  type="button"
                  role="tab"
                  aria-selected={active}
                  className="sap-tab-select"
                  onClick={() => useTransactionStore.getState().switchTab(tab.id)}
                >
                  <span className="sap-tree-code">{tab.code}</span>
                  <span>{(active ? screen : tab.screen)?.title}</span>
                  {!active && tab.isLoading && <span aria-label={t('processing')}>…</span>}
                </button>
                <button
                  type="button"
                  className="sap-tab-close"
                  aria-label={t('closeTab', { code: tab.code })}
                  onClick={() => leaveTab(tab.id)}
                >
                  <Icon name="close" size={12} />
                </button>
              </div>
            )
          })}
        </div>
      )}

      {/* Arbeitsbereich */}
      <div className="sap-body">
        {treeOpen && (
          <aside className="sap-easyaccess">
            <div className="sap-ea-title">{t('easyAccess')}</div>
            {EASY_ACCESS.map((node) => (
              <TreeNodeView
                key={node.title}
                node={node}
                path={node.title}
                expanded={expanded}
                onToggle={toggleNode}
                onStart={(code) => void startTxn(code)}
                activeCode={actionCode}
              />
            ))}
          </aside>
        )}

        <section className="sap-workarea">
          {view === 'admin' ? (
            <>
              <div className="sap-screen-title">
                <span>{t('administration')}</span>
                <span className="sap-screen-id">{systemLabel}</span>
              </div>
              <div className="sap-screen-scroll">
                <AdminPanel />
              </div>
            </>
          ) : screen ? (
            <>
              <div className="sap-screen-title">
                <span>{screen.title || t('screen')}</span>
                <span className="sap-screen-id">{actionCode} · {screen.screen_id}</span>
              </div>
              <div className="sap-screen-scroll" key={screenKey} aria-busy={isLoading}>
                {screen.fields.length > 0 && (
                  <fieldset className="sap-group">
                    <legend className="sr-only">{t('data')}</legend>
                    <div className="sap-fields-grid">
                      {screen.fields.map((field) => (
                        <ScreenField
                          key={field.name}
                          field={field}
                          value={field.name in fieldValues || field.secret ? fieldValues[field.name] : field.value}
                          onChange={handleFieldChange}
                          onF4={openFieldHelp}
                          onEnter={sendEnter}
                          busy={isLoading}
                          message={messages.find((m) => m.field === field.name)}
                        />
                      ))}
                    </div>
                  </fieldset>
                )}

                {screen.table_controls.length > 0 && (
                  <div className="sap-tables">
                    {screen.table_controls.map((control) => (
                      <TableControlComponent
                        key={control.name}
                        control={control}
                        rows={tableControlData[control.name]}
                        busy={isLoading}
                        onChange={(update) => useTransactionStore.getState().updateTable(control.name, update)}
                        onEnter={sendEnter}
                        onPick={(row) => void sendOkCode('PICK', { table: control.name, row })}
                        onHelp={(cell) => openCellHelp(control, cell)}
                      />
                    ))}
                  </div>
                )}

                {messages.length > 0 && (
                  <fieldset className="sap-group sap-no-print">
                    <legend>{t('messages')}</legend>
                    <div className="sap-msg-list">
                      {messages.map((msg, index) => (
                        <div key={index} className="sap-msg-row">
                          <span className={`sap-msg-badge sap-msg-${msg.type}`}>{msg.type}</span>
                          <span className="sap-msg-text">
                            {msg.ui ? tx(msg.ui) : msg.text}
                            {msg.id && <> <span className="sap-mono sap-muted">{msg.id}</span></>}
                          </span>
                        </div>
                      ))}
                    </div>
                  </fieldset>
                )}
              </div>
            </>
          ) : (
            <div className="sap-screen-scroll">
              <div className="sap-welcome">
                <h1 className="sap-start-title">{t('startTitle')}</h1>
                <button type="button" className="sap-start-search" onClick={() => setPaletteOpen(true)}>
                  <Icon name="search" />
                  <span>{t('startSearch')}</span>
                  <span className="sap-spacer" />
                  <kbd>{t('keyPalette')}</kbd>
                </button>
                <p className="sap-start-hint">{t('startHint')}</p>
                <fieldset className="sap-group">
                  <legend>{t('favorites')}</legend>
                  <div className="sap-fav-grid">
                    {FAVORITES.map((item) => (
                      <button key={item.code} type="button" className="sap-fav-tile" onClick={() => void startTxn(item.code!)}>
                        <span className="sap-fav-code">{item.code}</span>
                        <span className="sap-fav-desc">{t(item.title)}</span>
                      </button>
                    ))}
                  </div>
                </fieldset>
                {messages.length > 0 && (
                  <fieldset className="sap-group">
                    <legend>{t('messages')}</legend>
                    {messages.map((msg, index) => (
                      <div key={index} className="sap-msg-row">
                        <span className={`sap-msg-badge sap-msg-${msg.type}`}>{msg.type}</span>
                        <span className="sap-msg-text">{msg.ui ? tx(msg.ui) : msg.text}</span>
                      </div>
                    ))}
                  </fieldset>
                )}
              </div>
            </div>
          )}

          {view === 'txn' && screen?.gui_status && screen.gui_status.functions.length > 0 && (
            <GuiStatus status={screen.gui_status} onFunctionPress={handleFunctionPress} />
          )}

          <StatusBar
            message={error ? tx(error) : activeMessage && (activeMessage.ui ? tx(activeMessage.ui) : activeMessage.text)}
            messageType={error ? 'E' : ((activeMessage?.type as 'E' | 'W' | 'I' | 'S' | undefined) || 'I')}
            systemInfo={{
              client: tenantName ?? undefined,
              user: userLabel || undefined,
              server: systemLabel,
            }}
          />
        </section>
      </div>

      {/* Toasts */}
      <div className="sap-toasts">
        {ui.toasts.map((toast) => (
          <button
            key={toast.id}
            type="button"
            className={`sap-toast sap-toast-${toast.type}`}
            onClick={() => ui.dismissToast(toast.id)}
            title={t('close')}
          >
            <span className={`sap-msg-badge sap-msg-${toast.type}`}>{toast.type}</span>
            <span className="sap-msg-text">{tx(toast.text)}</span>
          </button>
        ))}
      </div>

      <CommandPalette open={paletteOpen} onClose={() => setPaletteOpen(false)} actions={paletteActions} />

      {showSystems && (
        <SystemsManager
          onClose={() => setShowSystems(false)}
          onSelect={(s) => ui.toast({ key: 'systemChosenLater', params: { name: s.name } }, 'I')}
        />
      )}

      {help && (
        <ValueHelpDialog
          title={help.title}
          fieldId={help.fieldId}
          query={(text) => useTransactionStore.getState().queryValues(help.name, text)}
          onPick={help.apply}
          onClose={() => setHelp(null)}
        />
      )}

      {confirmLoss && (
        <Modal title={t('unsavedTitle')} role="alertdialog" onClose={() => setConfirmLoss(null)}>
          <p>{t('unsavedText')}</p>
          <div className="sap-modal-buttons">
            <button type="button" className="sap-btn sap-btn-primary" onClick={() => setConfirmLoss(null)}>{t('keepEditing')}</button>
            <button type="button" className="sap-btn" onClick={() => { setConfirmLoss(null); confirmLoss.run() }}>{t('discard')}</button>
          </div>
        </Modal>
      )}

      {/* Auto-Lock-Overlay */}
      {locked && (
        <div className="sap-lock-overlay">
          <form className="sap-lock-card" onSubmit={(e) => void unlock(e)}>
            <h2 className="sap-start-title">{t('lockedTitle')}</h2>
            <p className="sap-muted">{t('lockedHint')}</p>
            <input
              className="sap-field"
              type="password"
              placeholder={t('password')}
              value={lockPassword}
              onChange={(e) => setLockPassword(e.target.value)}
              disabled={useAuthStore.getState().isLoading}
              autoFocus
              autoComplete="current-password"
              aria-label={t('password')}
            />
            {lockError && <div className="sap-logon-error" role="alert">{tx(lockError)}</div>}
            <div className="sap-modal-buttons">
              <button type="button" className="sap-btn" onClick={doLogout}>{t('logOff')}</button>
              <button type="submit" className="sap-btn sap-btn-primary" disabled={!lockPassword}>{t('unlock')}</button>
            </div>
          </form>
        </div>
      )}
    </div>
  )
}

export default function App() {
  const { isAuthenticated, restoreSession } = useAuthStore()
  const language = useUiStore((s) => s.language)
  const sentLanguage = useRef(language)

  useEffect(() => {
    restoreSession()
  }, [restoreSession])

  // Sprache an Dokument, Hauptprozess (native Menüs) und Server weitergeben. Beim
  // Verbindungsaufbau nennt der WebSocket-Dienst sie selbst.
  useEffect(() => {
    document.documentElement.lang = language
    void window.electronAPI?.setLanguage(language)
    if (sentLanguage.current === language) return
    sentLanguage.current = language
    void useTransactionStore.getState().changeLanguage(language)
  }, [language])

  // Listen for screen delta events - only after authenticated
  useEffect(() => {
    if (!isAuthenticated) return
    const unsubscribe: Array<() => void> = []
    try {
      const ws = useAuthStore.getState().demoMode ? getMockWebSocketService() : getWebSocketService()
      unsubscribe.push(ws.onEvent('screen.delta', (delta) => {
        useTransactionStore.getState().applyScreenDelta(delta.field_updates ?? {}, delta.messages)
      }))
      unsubscribe.push(ws.onError((err) => {
        if (err.code === 'SESSION_REJECTED') {
          useUiStore.getState().toast({ key: 'sessionExpired' }, 'W')
          void useAuthStore.getState().logout()
        } else if (err.code === 'RECONNECT_FAILED') {
          useUiStore.getState().toast({ key: 'reconnectFailed' }, 'E')
        }
      }))
    } catch {
      // WS-Service noch nicht initialisiert (Restore läuft) — Events folgen nach Login
    }
    return () => unsubscribe.forEach((off) => off())
  }, [isAuthenticated])

  return <ScreenRenderer />
}
