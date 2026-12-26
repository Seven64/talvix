// Main App component - SAP-GUI-inspirierte Shell (TALVIX): Logon-Fenster mit
// Systemauswahl, Titelleiste, Menüs, Symbolleiste, Easy Access, Dynpro-Renderer,
// Modi (Tabs), Auto-Lock, Command-Palette, Verwaltungsansicht, Statuszeile.
import React, { useEffect, useCallback, useMemo, useRef, useState } from 'react'
import type { Message, ScreenField as FieldModel, ScreenModel, TableControl, TablePick } from '@shared/types'
import type { Command } from './commands'
import { EXECUTE_CODES, keyText, modeNumber, shortcutOf, withKey } from './shortcuts'
import { errorCode, messageCode, offersFunction, tabsWithCurrent, useTransactionStore } from './stores/transactionStore'
import { isCode, useCatalogStore, useFavorites } from './stores/catalogStore'
import { credentialKey, useAuthStore, sessionApiBase } from './stores/authStore'
import { systemColor, systemOf, useSystemsStore, type SystemEntry } from './stores/systemsStore'
import { THEMES, nextOf, useUiStore, type UiLanguage } from './stores/uiStore'
import { scriptingOn, useOptionsStore } from './stores/optionsStore'
import { useScriptStore } from './scripting/scriptStore'
import { LANGUAGES, errorText, tx, useT, type UiKey, type UiText } from './i18n'
import { ScreenField, fieldId } from './components/ScreenField'
import { FileList } from './components/FileList'
import { TableControlComponent, setCell, type CellHelp } from './components/TableControl'
import { NumberInput } from './components/NumberInput'
import { Modal } from './components/Modal'
import { ValueHelpDialog } from './components/ValueHelpDialog'
import { GuiStatus } from './components/GuiStatus'
import { CommandField } from './components/CommandField'
import { DocFlowView, FLOW_TABLE } from './components/DocFlow'
import { CatalogNote, EasyAccess } from './components/EasyAccess'
import { FieldDialog, KeysDialog, ModesDialog, columnInfo, isUnsaved, type FieldInfo } from './components/ShellDialogs'
import { MessageBadge, MessagesDialog, StatusBar, type StatusMessage } from './components/StatusBar'
import { SystemTag } from './components/SystemTag'
import { PhoneBar, type ShellMenu } from './components/PhoneBar'
import { SystemsManager } from './components/SystemsManager'
import { PasswordDialog } from './components/PasswordDialog'
import { OpsDialogs, useTextSize, type OpsDialog } from './components/OpsDialogs'
import { AdminPanel } from './components/AdminPanel'
import { CommandPalette, type PaletteAction } from './components/CommandPalette'
import { TalvixLogo } from './components/Logo'
import { Icon } from './components/Icon'
import { ScannerPanel, type ScanResult } from './scanner/ScannerPanel'
import { beep } from './scanner/signal'
import { listenForScanner } from './scanner/wedge'
import { COARSE, PHONE, matchesMedia, useMedia } from './viewport'
import { apiFetch } from '@/services/http'
import { getWebSocketService } from '@/services/websocket'
import { getMockWebSocketService } from '@/services/websocket.mock'
import './styles/globals.css'
import './styles/sap.css'

const LOCK_KEY = 'talvix-locked'
/** Scannen ohne Berührung zählt als Bedienung, sonst sperrte sich der Schirm mitten in der Arbeit. */
const SCAN_EVENT = 'talvix-scan'
/** Hier landet ein Code vom Hand-Scanner, wenn keine Transaktion offen ist. */
const SCAN_TXN = 'ZSCAN'

/** Feld für einen Code vom Hand-Scanner: das zum Scannen, sonst das einzige, das ein Barcode füllen kann. */
function scanTarget(screen: ScreenModel | null): FieldModel | undefined {
  const fields = screen?.fields.filter((f) => f.scan && !f.readonly) ?? []
  return fields.find((f) => f.scan !== 'fill') ?? (fields.length === 1 ? fields[0] : undefined)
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
  const credKey = selectedSystem ? credentialKey(selectedSystem.id, tenant, username) : null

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
          {selectedSystem && <SystemTag system={selectedSystem} />}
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

/** Feld oder Tabellenspalte mit dem Cursor, für F1 und F4 */
function focusedField(): FieldInfo | undefined {
  const id = document.activeElement?.id ?? ''
  const { screen } = useTransactionStore.getState()
  const cell = /^cell-(.+)-\d+-(\d+)$/.exec(id)
  if (!cell) return screen?.fields.find((f) => fieldId(f.name) === id)
  const column = screen?.table_controls.find((c) => c.name === cell[1])?.columns[Number(cell[2])]
  return column && columnInfo(column)
}

const SEVERITY = ['A', 'X', 'E', 'W', 'S', 'I']

/** Für die Statuszeile: die letzte eigene Meldung der Oberfläche, sonst die wichtigste des Servers. */
function statusOf(messages: ReturnType<typeof useTransactionStore.getState>['messages']): StatusMessage | undefined {
  const m = [...messages].reverse().find((x) => x.ui) ?? [...messages].sort((a, b) => SEVERITY.indexOf(a.type) - SEVERITY.indexOf(b.type))[0]
  return m && { type: m.type, text: m.ui ?? m.text, code: messageCode(m) }
}

type ShellDialog = 'keys' | 'modes' | 'messages' | { field: FieldInfo }

/* ---------------- Haupt-Shell (SAP-GUI-Stil) ---------------- */
function ScreenRenderer() {
  const t = useT()
  const txn = useTransactionStore()
  const { screen, fieldValues, tableControlData, messages, isLoading, isStarting, error, txnId, actionCode, answer, pending, lost } = txn
  const modes = tabsWithCurrent(txn)
  const unsaved = modes.some(isUnsaved)
  const { isAuthenticated, demoMode, tenantName, tenantId, username, userId, serverUrl, logout } = useAuthStore()
  const catalog = useCatalogStore((s) => s.items)
  const { favorites } = useFavorites()
  const systemsState = useSystemsStore()
  const ui = useUiStore()
  const scripting = useOptionsStore(scriptingOn)

  const phone = useMedia(PHONE)
  const [treeOpen, setTreeOpen] = useState(true)
  // Auf dem Smartphone füllt Easy Access den Schirm und öffnet sich deshalb nur auf Wunsch.
  const [listOpen, setListOpen] = useState(false)
  const treeShown = phone ? listOpen : treeOpen
  const toggleTree = () => (phone ? setListOpen : setTreeOpen)((v) => !v)
  const [openMenu, setOpenMenu] = useState<string | null>(null)
  const [view, setView] = useState<'txn' | 'admin'>('txn')
  const [paletteOpen, setPaletteOpen] = useState(false)
  const [showSystems, setShowSystems] = useState(false)
  const [showPassword, setShowPassword] = useState(false)
  const [opsDialog, setOpsDialog] = useState<OpsDialog>(null)
  // Sperre überlebt ein Neuladen der Seite — sonst ließe sie sich mit F5 umgehen.
  const [locked, setLockedState] = useState(() => localStorage.getItem(LOCK_KEY) === '1')
  const setLocked = useCallback((on: boolean) => {
    if (on) localStorage.setItem(LOCK_KEY, '1'); else localStorage.removeItem(LOCK_KEY)
    setLockedState(on)
  }, [])
  const [lockPassword, setLockPassword] = useState('')
  const [lockError, setLockError] = useState<UiText>('')
  const [dialog, setDialog] = useState<ShellDialog | null>(null)
  const [flowAsTable, setFlowAsTable] = useState(false)
  const menuBarRef = useRef<HTMLDivElement>(null)

  const otherLanguage: UiLanguage = ui.language === 'de' ? 'en' : 'de'
  const system: Pick<SystemEntry, 'name'> & Partial<SystemEntry> = systemOf(systemsState.systems, systemsState.selected(), serverUrl, tenantName) ?? { name: serverUrl ?? 'TALVIX-01' }
  const systemLabel = system.name
  const clientLabel = tenantName ?? tenantId ?? ''
  const userLabel = username ?? userId ?? ''
  // Die Verwaltung verdeckt die Transaktion: Deren Meldungen und Funktionen ruhen so lange.
  const inAdmin = view === 'admin'
  const busy = isLoading || pending !== null
  const statusMessage = inAdmin ? undefined : error ? { type: 'E' as const, text: error } : statusOf(messages)

  /* Theme / Akzent auf <html> anwenden */
  useEffect(() => {
    document.documentElement.dataset.theme = ui.theme
  }, [ui.theme])
  useEffect(() => {
    document.documentElement.dataset.accent = ui.accent
  }, [ui.accent])
  useTextSize()

  /* Ansicht nach der Anmeldung laut Optionen */
  useEffect(() => {
    if (!isAuthenticated) return
    const { startView } = useOptionsStore.getState()
    setTreeOpen(startView !== 'plain')
    setView(startView === 'admin' ? 'admin' : 'txn')
  }, [isAuthenticated])

  const showMessage = useCallback((text: UiText, type: Message['type'] = 'I', code?: string) => {
    if (inAdmin) useUiStore.getState().toast(text, type === 'E' || type === 'W' || type === 'S' ? type : 'I')
    else useTransactionStore.getState().showMessage(text, type, code)
  }, [inAdmin])

  /* ----- Transaktionen: starten, Eingaben senden, verlassen ----- */
  const canSave = !inAdmin && !lost && offersFunction(screen, 'SAVE')
  const [confirmLoss, setConfirmLoss] = useState<{ run: () => void; text?: UiText; action?: UiKey } | null>(null)
  const [help, setHelp] = useState<HelpRequest | null>(null)
  /** Feld, für das die Kamera offen ist, und seine Maske */
  const [scan, setScan] = useState<{ field: string; screen: string } | null>(null)

  /** true, wenn die Transaktion läuft */
  const startTxn = useCallback(async (code: string): Promise<boolean> => {
    setView('txn')
    setListOpen(false) // auch wenn der Start scheitert: Die Meldung steht im Arbeitsbereich
    if (useTransactionStore.getState().isStarting) return false
    try {
      await useTransactionStore.getState().startTransaction(code)
      return true
    } catch (err) {
      useTransactionStore.getState().showMessage(errorText(err, 'errStart', { code }), 'E', errorCode(err))
      return false
    }
  }, [])

  const reopenTxn = useCallback(async (id: string) => {
    try {
      await useTransactionStore.getState().reopenTransaction(id)
    } catch (err) {
      useTransactionStore.getState().showMessage(errorText(err, 'errRequest'), 'E', errorCode(err))
    }
  }, [])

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

  const closeTxn = useCallback(() => {
    if (inAdmin) setView('txn')
    else leaveTab(useTransactionStore.getState().txnId)
  }, [inAdmin, leaveTab])

  const sendOkCode = useCallback(async (okCode: string, pick?: TablePick) => {
    if (okCode !== 'ENTER') setScan(null) // die Kamera verdeckte sonst ein Feld, das der Server bemängelt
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
        showMessage(errorText(err, 'errRequest'), 'E', errorCode(err))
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

  /* ----- Barcode-Scanner ----- */
  const screenKey = txnId && screen ? `${txnId}/${screen.screen_id}` : ''
  // Gilt nur für die Maske, in der er geöffnet wurde. Die Windows-App gibt Seiten bewusst keine Kamera.
  const canScan = !inAdmin && !locked && !lost && !window.electronAPI
  const scanField = scan?.screen === screenKey && canScan ? screen?.fields.find((f) => f.name === scan.field && f.scan && !f.readonly) : undefined
  useEffect(() => { if (scan && !scanField) setScan(null) }, [scan, scanField])

  const toggleScan = useCallback((name: string) => {
    setScan((cur) => (cur?.field === name && cur.screen === screenKey ? null : { field: name, screen: screenKey }))
  }, [screenKey])

  const submitCode = useCallback(async (field: Pick<FieldModel, 'name' | 'scan'>, code: string): Promise<ScanResult | null> => {
    const before = useTransactionStore.getState()
    if (before.isLoading || before.pending !== null) return null
    window.dispatchEvent(new Event(SCAN_EVENT))
    before.setFieldValue(field.name, code)
    if (field.scan === 'fill') {
      setScan(null)
      return null
    }
    await sendOkCode('ENTER')
    const after = useTransactionStore.getState()
    const failure = after.messages.find((m) => 'EAX'.includes(m.type))
    const ok = !failure && !after.error && after.answer !== before.answer
    if (field.scan === 'enter') {
      if (ok) setScan(null)
    } else if (!ok) {
      after.setFieldValue(field.name, '') // ein abgelehnter Code stünde sonst dem Buchen im Weg
    }
    const shown = failure ?? after.messages.find((m) => m.type === 'S')
    const text = after.error ? tx(after.error) : ok || failure ? (shown ? (shown.ui ? tx(shown.ui) : shown.text) : code) : tx({ key: 'scanNotSent' })
    return { ok, text }
  }, [sendOkCode])

  const scanMode = scanField?.scan
  const scanName = scanField?.name ?? ''
  const handleCode = useCallback((code: string) => submitCode({ name: scanName, scan: scanMode }, code), [submitCode, scanMode, scanName])

  // Hand-Scanner: Codes kommen in ihrer Reihenfolge an die Reihe, auch wenn der Server noch am vorigen arbeitet.
  const scanQueue = useRef(Promise.resolve())
  const scanCalls = useRef({ startTxn, submitCode })
  scanCalls.current = { startTxn, submitCode }
  useEffect(() => {
    if (!isAuthenticated || locked || inAdmin || lost) return
    let stopped = false
    const idle = async () => {
      for (let waited = 0; waited < 10_000 && !stopped; waited += 25) {
        const st = useTransactionStore.getState()
        if (!st.isLoading && !st.isStarting && st.pending === null) return true
        await new Promise((r) => setTimeout(r, 25))
      }
      return false
    }
    const take = async (code: string) => {
      if (!(await idle())) return beep(false)
      if (!useTransactionStore.getState().txnId && !(await scanCalls.current.startTxn(SCAN_TXN))) return beep(false)
      const field = scanTarget(useTransactionStore.getState().screen)
      if (!field) return beep(false)
      const result = await scanCalls.current.submitCode(field, code)
      if (result) beep(result.ok)
    }
    const stop = listenForScanner((code, target) => {
      if (document.querySelector('[aria-modal="true"]')) return false
      if (target instanceof HTMLInputElement && target.type === 'password') return false
      const known = useCatalogStore.getState().items
      // Schnell getippte Befehle, etwa aus einem Textbaustein, sind kein Barcode
      if (target?.id === 'command-field' && (code.startsWith('/') || known.some((i) => isCode(i, code.toUpperCase())))) return false
      const st = useTransactionStore.getState()
      const field = scanTarget(st.screen)
      if (st.txnId ? !field && !st.isLoading : !known.some((i) => isCode(i, SCAN_TXN))) return false
      // Wer ein Feld wie „Lieferschein“ gewählt hat, will den Code dort haben
      const chosen = st.screen?.fields.find((f) => target?.id === fieldId(f.name))
      if (chosen?.scan === 'fill') return false
      scanQueue.current = scanQueue.current.then(() => take(code)).catch(() => beep(false))
      return true
    })
    return () => { stopped = true; stop() }
  }, [isAuthenticated, locked, inAdmin, lost])

  const openHelp = useCallback(() => {
    const field = inAdmin ? undefined : focusedField()
    setDialog(field ? { field } : 'keys')
  }, [inAdmin])

  const handleFunctionPress = useCallback((code: string) => {
    if (code === 'HELP') {
      openHelp()
    } else if (inAdmin || ['EXIT', 'CANCEL', 'F12'].includes(code) || (lost && ['BACK', 'F3'].includes(code))) {
      closeTxn() // schließt zuerst die Verwaltung; eine verlorene Transaktion kann nur noch verlassen werden
    } else if (code === 'BACK' || code === 'F3') {
      // Zurück verwirft die Eingaben einer Erfassungsmaske
      const st = useTransactionStore.getState()
      const back = () => void sendOkCode('BACK')
      if (st.screen && offersFunction(st.screen, 'SAVE') && st.dirtyScreens.includes(st.screen.screen_id)) setConfirmLoss({ run: back })
      else back()
    } else {
      void sendOkCode(code)
    }
  }, [inAdmin, lost, sendOkCode, openHelp, closeTxn])

  // F8: „Ausführen“ der Maske, bei Suchmasken „Suchen“
  const executeCode = inAdmin || lost ? undefined : EXECUTE_CODES.find((code) => offersFunction(screen, code))
  const execute = useCallback(() => {
    if (executeCode) void sendOkCode(executeCode)
    else showMessage({ key: 'executeMissing' }, 'I')
  }, [executeCode, sendOkCode, showMessage])

  const doLogout = useCallback(() => { void logout() }, [logout])

  const requestLogoff = useCallback(() => {
    const lossy = tabsWithCurrent(useTransactionStore.getState()).flatMap((mode, i) => (isUnsaved(mode) ? [`${i + 1} ${mode.code}`] : []))
    if (lossy.length === 0) doLogout()
    else setConfirmLoss({ run: doLogout, text: { key: 'logoffUnsaved', params: { modes: lossy.join(', ') } }, action: 'logOff' })
  }, [doLogout])

  const showMode = useCallback((id: string) => {
    setView('txn')
    useTransactionStore.getState().switchTab(id)
  }, [])

  /** Zum nächsten oder vorigen Modus, am Ende wieder von vorn */
  const stepMode = useCallback((step: number) => {
    const st = useTransactionStore.getState()
    const all = tabsWithCurrent(st)
    if (all.length === 0) return
    const at = all.findIndex((mode) => mode.id === st.txnId)
    showMode(all[at < 0 ? (step > 0 ? 0 : all.length - 1) : (at + step + all.length) % all.length].id)
  }, [showMode])

  const handleCommand = useCallback((command: Command, remember: () => void) => {
    const st = useTransactionStore.getState()
    const start = (code: string) => void startTxn(code).then((started) => { if (started) remember() })
    switch (command.kind) {
      case 'code':
        // Funktionscode der aktuellen Maske, sonst neue Transaktion
        if (inAdmin || !st.txnId) start(command.code)
        else if (command.code === 'ENTER') sendEnter()
        else if (offersFunction(st.screen, command.code)) { remember(); handleFunctionPress(command.code) }
        else start(command.code)
        break
      case 'leave': {
        const { code } = command
        if (!code) remember()
        const next = code ? () => start(code) : undefined
        if (inAdmin) { setView('txn'); next?.() } else leaveTab(st.txnId, next)
        break
      }
      case 'open': start(command.code); break
      case 'modes': remember(); setDialog('modes'); break
      case 'closeMode':
        if (st.txnId) { remember(); setView('txn'); leaveTab(st.txnId) } else showMessage({ key: 'modeNone' }, 'I')
        break
      case 'logoff':
        remember() // vor dem Abmelden, danach gehört der Verlauf niemandem
        if (command.ask) requestLogoff(); else doLogout()
        break
      case 'debug': showMessage({ key: 'noDebug' }, 'W'); break
      case 'unknown': showMessage({ key: 'commandUnknown' }, 'E')
    }
  }, [inAdmin, startTxn, sendEnter, handleFunctionPress, leaveTab, requestLogoff, doLogout, showMessage])

  // Die Liste auf dem Smartphone verdeckt sonst, was gerade gewählt wurde
  useEffect(() => { setListOpen(false) }, [view, txnId, isAuthenticated])

  // Neue Maske: erstes Eingabefeld fokussieren, sofern der Fokus nicht bewusst woanders steht.
  // Bei Bedienung mit dem Finger nicht: Die Bildschirmtastatur würde die halbe Maske verdecken.
  useEffect(() => {
    const focused = document.activeElement
    const free = !focused || focused === document.body || focused.id === 'command-field' || !!focused.closest('.sap-easyaccess')
    if (screenKey && free && !locked && !matchesMedia(COARSE)) document.querySelector<HTMLElement>('.sap-screen-scroll :is([data-value-input], [role="treeitem"][tabindex="0"])')?.focus()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [screenKey])

  // Meldung zu einem Feld: dorthin springen (je Antwort, nicht beim Umschalten der Sprache)
  useEffect(() => {
    const name = screen?.messages.find((m) => m.field)?.field
    if (!name || locked || scanField) return // mit Kamera öffnete sich nur die Bildschirmtastatur
    const input = document.getElementById(fieldId(name))
    input?.focus()
    // Der nächste Code eines Hand-Scanners ersetzt den abgelehnten, statt sich anzuhängen
    if (input instanceof HTMLInputElement && screen?.fields.some((f) => f.name === name && f.scan === 'series')) input.select()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [answer, txnId])

  // Nach jeder Abmeldung (auch durch abgelaufene Sitzung) nichts zurücklassen,
  // was die nächste angemeldete Person sehen könnte.
  useEffect(() => {
    if (isAuthenticated) return
    useTransactionStore.getState().clearTransaction()
    useCatalogStore.getState().clear()
    useUiStore.getState().clearLog()
    setConfirmLoss(null)
    setDialog(null)
    setPaletteOpen(false)
    setView('txn')
    setHelp(null)
    setShowPassword(false)
    setOpsDialog(null)
    setLocked(false)
  }, [isAuthenticated, setLocked])

  // Neu laden oder Schließen des Fensters verwirft alle Modi. Eine ältere Desktop-App kann nicht nachfragen und bliebe stumm offen.
  useEffect(() => {
    if (!unsaved || (window.electronAPI && !window.electronAPI.confirmsUnload)) return
    const ask = (e: BeforeUnloadEvent) => { e.preventDefault(); e.returnValue = '' }
    window.addEventListener('beforeunload', ask)
    return () => window.removeEventListener('beforeunload', ask)
  }, [unsaved])

  /* Tastatur: Belegung in shortcuts.ts. Enter und F4 behandelt zuerst das Feld selbst. */
  useEffect(() => {
    if (!isAuthenticated) return
    const onKey = (e: KeyboardEvent) => {
      const id = shortcutOf(e)
      const number = modeNumber(e)
      if (id === 'check' || (!id && number === null)) return
      // Unter Sperre oder offenem Dialog darf nichts an der Maske ausgelöst werden
      const blocked = locked || !!document.querySelector('[aria-modal="true"]')
      if (id === 'valueHelp') {
        // Auswahllisten öffnet der Browser mit F4 selbst.
        if (e.defaultPrevented || blocked || inAdmin || document.activeElement instanceof HTMLSelectElement || !focusedField()) return
        e.preventDefault()
        showMessage({ key: 'valueHelpMissing' }, 'I')
        return
      }
      e.preventDefault()
      if (blocked) return
      const st = useTransactionStore.getState()
      const active = inAdmin || !!st.txnId
      if (number !== null) {
        const mode = tabsWithCurrent(st)[number - 1]
        if (mode) showMode(mode.id)
      } else if (id === 'palette') setPaletteOpen(true)
      else if (id === 'help') openHelp()
      else if (id === 'save') { if (canSave) void sendOkCode('SAVE') }
      else if (id === 'execute') { if (active) execute() }
      else if (id === 'nextMode') stepMode(1)
      else if (id === 'previousMode') stepMode(-1)
      else if (active) handleFunctionPress(id === 'back' ? 'BACK' : id === 'exit' ? 'EXIT' : 'CANCEL')
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [isAuthenticated, locked, inAdmin, canSave, handleFunctionPress, sendOkCode, openHelp, execute, showMode, stepMode, showMessage])

  /* Menüs bei Klick außerhalb schließen */
  useEffect(() => {
    if (!openMenu) return
    const onDown = (e: MouseEvent) => {
      if (menuBarRef.current && !menuBarRef.current.contains(e.target as Node)) setOpenMenu(null)
    }
    const onEscape = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      setOpenMenu(null)
      menuBarRef.current?.querySelector<HTMLElement>('[data-open="true"]')?.focus()
    }
    document.addEventListener('mousedown', onDown)
    document.addEventListener('keydown', onEscape)
    return () => {
      document.removeEventListener('mousedown', onDown)
      document.removeEventListener('keydown', onEscape)
    }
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
    const events = ['pointerdown', 'keydown', 'wheel', SCAN_EVENT] as const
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
    const txnActions = catalog.map((item): PaletteAction => ({
      id: `txn-${item.code}`, label: item.title, hint: item.code, keywords: `${item.alias} ${item.group}`,
      group: t('groupTransaction'), run: () => void startTxn(item.code),
    }))
    return [
      ...txnActions,
      { id: 'act-admin', label: t('administration'), group: t('groupAction'), run: () => setView('admin') },
      { id: 'act-txn', label: t('gotoTransactions'), group: t('groupAction'), run: () => setView('txn') },
      { id: 'act-back', label: t('back'), hint: keyText('back', t), group: t('groupAction'), run: () => handleFunctionPress('BACK') },
      ...(canSave ? [{ id: 'act-save', label: t('save'), hint: keyText('save', t), group: t('groupAction'), run: () => void sendOkCode('SAVE') }] : []),
      ...(executeCode ? [{ id: 'act-execute', label: t('runNow'), hint: keyText('execute', t), group: t('groupAction'), run: execute }] : []),
      { id: 'act-modes', label: t('modesOpen'), hint: '/O', group: t('groupAction'), run: () => setDialog('modes') },
      { id: 'act-keys', label: t('shortcuts'), hint: keyText('help', t), group: t('groupAction'), run: () => setDialog('keys') },
      { id: 'act-close', label: t('abort'), hint: keyText('cancel', t), group: t('groupAction'), run: closeTxn },
      { id: 'act-theme', label: t('switchTheme', { name: t(THEMES[ui.theme]) }), group: t('groupAction'), run: () => ui.setTheme(nextOf(THEMES, ui.theme)) },
      { id: 'act-lang', label: t('switchLanguage', { name: LANGUAGES[otherLanguage] }), keywords: 'Sprache Deutsch Language English', group: t('groupAction'), run: () => ui.setLanguage(otherLanguage) },
      { id: 'act-options', label: t('options'), group: t('groupAction'), run: () => setOpsDialog('options') },
      { id: 'act-systems', label: t('connections'), group: t('groupConnection'), run: () => setShowSystems(true) },
      ...systemsState.systems.map((sys) => ({
        id: `sys-${sys.id}`,
        label: t('switchSystem', { name: sys.name }),
        hint: sys.url,
        group: t('groupConnection'),
        run: () => { systemsState.select(sys.id); ui.toast({ key: 'systemChosenLater', params: { name: sys.name } }, 'I') },
      })),
      { id: 'act-logout', label: t('logOff'), hint: '/NEND', group: t('groupAction'), run: requestLogoff },
    ]
  }, [catalog, startTxn, handleFunctionPress, sendOkCode, closeTxn, canSave, executeCode, execute, requestLogoff, systemsState, ui, otherLanguage, t])

  if (!isAuthenticated) return <LoginView />

  const menus: ShellMenu[] = [
    {
      label: t('menu'),
      items: [
        { label: t('toggleEasyAccess'), action: toggleTree },
        { label: t('endTransaction'), shortcut: keyText('cancel', t), disabled: inAdmin || !txnId, action: closeTxn },
        { label: t('modesOpen'), shortcut: '/o', action: () => setDialog('modes') },
        { label: t('logOff'), shortcut: '/nend', action: requestLogoff },
      ],
    },
    {
      label: t('edit'),
      items: [
        { label: t('back'), shortcut: keyText('back', t), disabled: !inAdmin && !txnId, action: () => handleFunctionPress('BACK') },
        { label: t('exit'), shortcut: keyText('exit', t), disabled: !inAdmin && !txnId, action: closeTxn },
        { label: t('abort'), shortcut: keyText('cancel', t), disabled: !inAdmin && !txnId, action: closeTxn },
        { label: t('save'), shortcut: keyText('save', t), disabled: !canSave, action: () => void sendOkCode('SAVE') },
        { label: t('runNow'), shortcut: keyText('execute', t), disabled: !executeCode, action: execute },
        // Am Schreibtisch steht Drucken in der Symbolleiste
        ...(phone ? [{ label: t('print'), disabled: !txnId || inAdmin, action: () => window.print() }] : []),
      ],
    },
    {
      label: t('goto'),
      items: [
        { label: t('easyAccess'), action: () => (phone ? setListOpen : setTreeOpen)(true) },
        ...favorites.slice(0, 5).map((item) => ({ label: item.title, shortcut: item.code, action: () => void startTxn(item.code) })),
        { label: t('connections'), action: () => setShowSystems(true) },
      ],
    },
    {
      label: t('systemMenu'),
      items: [
        { label: t('options'), action: () => setOpsDialog('options') },
        ...(scripting ? [{ label: t('scripts'), action: () => useScriptStore.getState().setOpen(true) }] : []),
        { label: t('administration'), action: () => setView(view === 'admin' ? 'txn' : 'admin') },
        {
          label: t('switchTheme', { name: t(THEMES[ui.theme]) }),
          action: () => ui.setTheme(nextOf(THEMES, ui.theme)),
        },
        {
          label: t('switchLanguage', { name: LANGUAGES[otherLanguage] }),
          action: () => ui.setLanguage(otherLanguage),
        },
        {
          label: t('userInfo'),
          action: () => showMessage({ key: 'userInfoText', params: { user: userLabel, client: clientLabel, system: systemLabel } }, 'I'),
        },
        { label: t('changePassword'), disabled: demoMode, action: () => setShowPassword(true) },
        { label: t('logOff'), shortcut: '/nend', action: requestLogoff },
      ],
    },
    {
      label: t('helpMenu'),
      items: [
        { label: t('shortcuts'), shortcut: keyText('help', t), action: () => setDialog('keys') },
        { label: t('diagnostics'), action: () => setOpsDialog('diagnostics') },
        { label: t('about'), action: () => showMessage({ key: 'aboutText' }, 'I') },
      ],
    },
  ]

  return (
    <div className="sap-shell">
      <div className="sap-system-strip" data-system-color={systemColor(system)} aria-hidden="true" />
      {phone ? (
        <PhoneBar system={system} menus={menus} listOpen={listOpen} onToggleList={toggleTree} onSearch={() => setPaletteOpen(true)} />
      ) : (<>
      {/* Titelleiste */}
      <div className="sap-titlebar">
        <TalvixLogo size={16} />
        <span className="sap-title-meta">
          {view === 'admin' ? t('administration') : actionCode ? `${actionCode} — ${screen?.title || t('transaction')}` : t('easyAccess')}
        </span>
        <SystemTag system={system} />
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
        <button type="button" className="sap-btn sap-btn-quiet" onClick={() => setPaletteOpen(true)} title={withKey(t('palette'), 'palette', t)}>
          <Icon name="search" />{t('searchVerb')}<kbd className="sap-menu-key">{keyText('palette', t)}</kbd>
        </button>
        <button type="button" className="sap-btn sap-btn-quiet" onClick={requestLogoff}>
          {t('logOff')}
        </button>
      </div>

      {/* Symbolleiste */}
      <div className="sap-toolbar">
        <button type="button" className="sap-tbtn" title={withKey(t('back'), 'back', t)} disabled={!inAdmin && !txnId} onClick={() => handleFunctionPress('BACK')}><Icon name="back" /><span>{t('back')}</span></button>
        <button type="button" className="sap-tbtn" title={withKey(t('exit'), 'exit', t)} disabled={!inAdmin && !txnId} onClick={closeTxn}><Icon name="exit" /><span>{t('exit')}</span></button>
        <button type="button" className="sap-tbtn" title={withKey(t('abort'), 'cancel', t)} disabled={!inAdmin && !txnId} onClick={closeTxn}><Icon name="cancel" /><span>{t('abort')}</span></button>
        <span className="sap-toolbar-sep" />
        <button type="button" className="sap-tbtn" title={withKey(t('save'), 'save', t)} disabled={!canSave} onClick={() => void sendOkCode('SAVE')}><Icon name="save" /><span>{t('save')}</span></button>
        <button type="button" className="sap-tbtn" title={t('print')} disabled={!txnId || view !== 'txn'} onClick={() => window.print()}><Icon name="print" /><span>{t('print')}</span></button>
        <span className="sap-toolbar-sep" />
        <button type="button" className="sap-tbtn" title={withKey(t('help'), 'help', t)} onMouseDown={(e) => e.preventDefault()} onClick={() => handleFunctionPress('HELP')}><Icon name="help" /><span>{t('help')}</span></button>
        <span className="sap-toolbar-sep" />
        <button type="button" className="sap-tbtn" title={t('administration')} onClick={() => setView(view === 'admin' ? 'txn' : 'admin')}>
          <Icon name="settings" /><span>{t('administration')}</span>
        </button>
        <span className="sap-spacer" />
        <button type="button" className="sap-tbtn" title={t('toggleEasyAccess')} onClick={toggleTree}>
          <Icon name="sidebar" /><span>{t('easyAccess')}</span>
        </button>
      </div>

      </>)}

      {/* Befehlsfeld-Zeile, auf dem Smartphone mit Zurück und Hilfe zum Feld */}
      <div className="sap-commandrow">
        {phone
          ? <button type="button" className="sap-tbtn" aria-label={t('back')} disabled={!inAdmin && !txnId} onClick={() => handleFunctionPress('BACK')}><Icon name="back" size={20} /></button>
          : <span className="sap-command-label">{t('command')}</span>}
        <CommandField onCommand={handleCommand} />
        {phone
          ? <button type="button" className="sap-tbtn" aria-label={t('help')} onMouseDown={(e) => e.preventDefault()} onClick={openHelp}><Icon name="help" size={20} /></button>
          : <span className="sap-spacer" />}
        {(isLoading || isStarting) && <span role="status" className="sap-busy">{t('busy')}</span>}
      </div>

      {/* Modi */}
      {view === 'txn' && modes.length > 0 && (
        <div className="sap-tabs" role="tablist" aria-label={t('openTransactions')}>
          {modes.map((tab, i) => {
            const active = tab.id === txnId
            return (
              <div key={tab.id} role="presentation" className={`sap-tab${active ? ' sap-tab-active' : ''}`}>
                <button
                  type="button"
                  role="tab"
                  aria-selected={active}
                  className="sap-tab-select"
                  title={`${tab.screen?.title ?? tab.code} (Alt+${i + 1})`}
                  onClick={() => showMode(tab.id)}
                >
                  <span className="sap-mode-number">{i + 1}</span>
                  <span className="sap-tree-code">{tab.code}</span>
                  <span className="sap-tab-title">{tab.screen?.title}</span>
                  {isUnsaved(tab) && <span className="sap-tab-unsaved" title={t('modeUnsaved')}><Icon name="edit" size={12} /><span className="sr-only">{t('modeUnsaved')}</span></span>}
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
        {treeShown && <EasyAccess activeCode={actionCode} onStart={(code) => void startTxn(code)} />}

        <section className={`sap-workarea${scanField ? ' sap-scanning' : ''}`}>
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
              {scanField && (
                <ScannerPanel key={scan?.field} label={scanField.label} busy={busy} onCode={handleCode} onClose={() => setScan(null)} />
              )}
              <div className="sap-screen-scroll" key={screenKey} aria-busy={busy}>
                {pending !== null && <div className="sap-txn-note sap-secret-note sap-no-print" role="status">{t('txnPending')}</div>}
                {lost && (
                  <div className="sap-txn-note sap-secret-note sap-no-print" role="alert">
                    <p>{t(lost === 'unknown' ? 'txnLostUnknown' : 'txnLost')}</p>
                    <div className="sap-actions">
                      <button type="button" className="sap-btn" disabled={isStarting} onClick={() => txnId && void reopenTxn(txnId)}>{t('txnReopen')}</button>
                    </div>
                  </div>
                )}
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
                          onScan={canScan ? toggleScan : undefined}
                          scanning={scanField?.name === field.name}
                          onEnter={sendEnter}
                          busy={busy}
                          message={messages.find((m) => m.field === field.name)}
                        />
                      ))}
                    </div>
                  </fieldset>
                )}

                {screen.files && screen.files.length > 0 && <FileList files={screen.files} />}

                {screen.table_controls.length > 0 && (
                  <div className="sap-tables">
                    {screen.table_controls.map((control) => {
                      const flow = control.name === FLOW_TABLE && control.rows.length > 0 ? screen.doc_flow : undefined
                      const onPick = (row: number) => void sendOkCode('PICK', { table: control.name, row })
                      return (
                        <React.Fragment key={control.name}>
                          {flow && (
                            <div className="sap-actions sap-no-print">
                              <button type="button" className="sap-btn" onClick={() => setFlowAsTable(!flowAsTable)}>
                                <Icon name={flowAsTable ? 'flow' : 'columns'} />{t(flowAsTable ? 'flowAsGraph' : 'flowAsTable')}
                              </button>
                            </div>
                          )}
                          {flow && !flowAsTable ? <DocFlowView control={control} flow={flow} busy={busy} onPick={onPick} /> : (
                            <TableControlComponent
                              control={control}
                              rows={tableControlData[control.name]}
                              busy={busy}
                              onChange={(update) => useTransactionStore.getState().updateTable(control.name, update)}
                              onEnter={sendEnter}
                              onPick={onPick}
                              onHelp={(cell) => openCellHelp(control, cell)}
                            />
                          )}
                        </React.Fragment>
                      )
                    })}
                  </div>
                )}

                {messages.length > 0 && (
                  <fieldset className="sap-group sap-no-print">
                    <legend>{t('messages')}</legend>
                    <div className="sap-msg-list">
                      {messages.map((msg, index) => (
                        <div key={index} className="sap-msg-row">
                          <MessageBadge type={msg.type} />
                          <span className="sap-msg-text">
                            {msg.ui ? tx(msg.ui) : msg.text}
                            {messageCode(msg) && <> <span className="sap-mono sap-muted">{messageCode(msg)}</span></>}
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
                  <kbd>{keyText('palette', t)}</kbd>
                </button>
                <p className="sap-start-hint">{t('startHint')}</p>
                <fieldset className="sap-group">
                  <legend>{t('favorites')}</legend>
                  <CatalogNote />
                  {catalog.length > 0 && favorites.length === 0 && <p className="sap-muted">{t('favoritesEmpty')}</p>}
                  <div className="sap-fav-grid">
                    {favorites.map((item) => (
                      <button key={item.code} type="button" className="sap-fav-tile" onClick={() => void startTxn(item.code)}>
                        <span className="sap-fav-code">{item.code}</span>
                        <span className="sap-fav-desc">{item.title}</span>
                      </button>
                    ))}
                  </div>
                </fieldset>
                {messages.length > 0 && (
                  <fieldset className="sap-group">
                    <legend>{t('messages')}</legend>
                    {messages.map((msg, index) => (
                      <div key={index} className="sap-msg-row">
                        <MessageBadge type={msg.type} />
                        <span className="sap-msg-text">{msg.ui ? tx(msg.ui) : msg.text}</span>
                      </div>
                    ))}
                  </fieldset>
                )}
              </div>
            </div>
          )}

          {!inAdmin && !lost && screen?.gui_status && screen.gui_status.functions.length > 0 && (
            <GuiStatus status={screen.gui_status} onFunctionPress={handleFunctionPress} />
          )}

          <StatusBar
            message={statusMessage}
            info={[
              [t('client'), clientLabel], [t('user'), userLabel], [t('system'), systemLabel],
              [t('transaction'), !inAdmin && screen ? `${actionCode} · ${screen.screen_id}` : ''],
            ]}
            onOpen={() => setDialog('messages')}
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
            <MessageBadge type={toast.type} />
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

      <OpsDialogs dialog={opsDialog} onChange={setOpsDialog} />

      {showPassword && <PasswordDialog onClose={() => setShowPassword(false)} />}

      {help && (
        <ValueHelpDialog
          title={help.title}
          fieldId={help.fieldId}
          query={(text) => useTransactionStore.getState().queryValues(help.name, text)}
          onPick={help.apply}
          onClose={() => setHelp(null)}
        />
      )}

      {dialog === 'keys' && <KeysDialog onClose={() => setDialog(null)} />}
      {dialog === 'messages' && <MessagesDialog current={statusMessage} onClose={() => setDialog(null)} />}
      {dialog === 'modes' && (
        <ModesDialog modes={modes} current={inAdmin ? null : txnId} onSelect={showMode} onCloseMode={(id) => leaveTab(id)} onClose={() => setDialog(null)} />
      )}
      {typeof dialog === 'object' && dialog && <FieldDialog field={dialog.field} onClose={() => setDialog(null)} onKeys={() => setDialog('keys')} />}

      {confirmLoss && (
        <Modal title={t('unsavedTitle')} role="alertdialog" onClose={() => setConfirmLoss(null)}>
          <p>{confirmLoss.text ? tx(confirmLoss.text) : t('unsavedText')}</p>
          <div className="sap-modal-buttons">
            <button type="button" className="sap-btn sap-btn-primary" onClick={() => setConfirmLoss(null)}>{t('keepEditing')}</button>
            <button type="button" className="sap-btn" onClick={() => { setConfirmLoss(null); confirmLoss.run() }}>{t(confirmLoss.action ?? 'discard')}</button>
          </div>
        </Modal>
      )}

      {/* Auto-Lock-Overlay */}
      {locked && (
        <div className="sap-lock-overlay">
          <form className="sap-lock-card" onSubmit={(e) => void unlock(e)}>
            <h2 className="sap-start-title">{t('lockedTitle')}</h2>
            <p className="sap-muted">{t('lockedHint')}{unsaved && ` ${t('lockedUnsaved')}`}</p>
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
    // Erst wenn der Server die Sprache kennt, kommen die Titel des Katalogs in ihr.
    void useTransactionStore.getState().changeLanguage(language).then(() => useCatalogStore.getState().load())
  }, [language])

  // Listen for screen delta events - only after authenticated
  useEffect(() => {
    if (!isAuthenticated) return
    const unsubscribe: Array<() => void> = []
    try {
      const ws = useAuthStore.getState().demoMode ? getMockWebSocketService() : getWebSocketService()
      unsubscribe.push(ws.onConnect(() => {
        void useTransactionStore.getState().resumeTransactions()
        void useCatalogStore.getState().load()
      }))
      void useCatalogStore.getState().load()
      unsubscribe.push(ws.onEvent('screen.delta', (delta) => {
        useTransactionStore.getState().applyScreenDelta(delta.field_updates ?? {}, delta.messages)
      }))
      unsubscribe.push(ws.onError((err) => {
        if (err.code === 'SESSION_REJECTED') {
          useUiStore.getState().toast({ key: 'sessionExpired' }, 'W')
          void useAuthStore.getState().logout()
        } else if (err.code === 'RECONNECT_FAILED') {
          useUiStore.getState().toast({ key: 'reconnectFailed' }, 'E')
          useCatalogStore.getState().fail({ key: 'errServerUnreachable' })
        }
      }))
    } catch {
      // WS-Service noch nicht initialisiert (Restore läuft) — Events folgen nach Login
    }
    return () => unsubscribe.forEach((off) => off())
  }, [isAuthenticated])

  return <ScreenRenderer />
}
