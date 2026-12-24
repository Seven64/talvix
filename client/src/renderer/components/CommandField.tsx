// CommandField component for action code input (SAP command field)
import React, { useState, useRef, useEffect, useCallback } from 'react'
import { useTransactionStore } from '../stores/transactionStore'
import { useAuthStore } from '../stores/authStore'
import { useT } from '../i18n'

interface CommandFieldProps {
  onActionCode: (code: string) => void
  /** /N, /NEX, /EXIT und /N<Code>: Transaktion verlassen, optional neue starten */
  onLeave: (nextCode?: string) => void
}

export const CommandField: React.FC<CommandFieldProps> = ({
  onActionCode,
  onLeave,
}) => {
  const t = useT()
  const [inputValue, setInputValue] = useState('')
  const [showHistoryDropdown, setShowHistoryDropdown] = useState(false)
  const [historyIndex, setHistoryIndex] = useState(-1)
  const inputRef = useRef<HTMLInputElement>(null)
  const dropdownRef = useRef<HTMLDivElement>(null)
  
  const { txnId, actionCode } = useTransactionStore()
  const { tenantId } = useAuthStore()
  // tenantId available for future command routing
  void tenantId

  // Command history from localStorage
  const [history, setHistory] = useState<string[]>(() => {
    try {
      const stored = localStorage.getItem('talvix-command-history')
      return stored ? JSON.parse(stored) : []
    } catch {
      return []
    }
  })

  // Save history to localStorage
  useEffect(() => {
    try {
      localStorage.setItem('talvix-command-history', JSON.stringify(history))
    } catch (error) {
      console.warn('Failed to save command history:', error)
    }
  }, [history])

  const addToHistory = useCallback((code: string) => {
    if (!code.trim()) return
    setHistory(prev => {
      const filtered = prev.filter(c => c !== code)
      return [code, ...filtered].slice(0, 50)
    })
  }, [])

  const handleSubmit = useCallback((code: string) => {
    const trimmed = code.trim().toUpperCase()
    if (!trimmed) return

    addToHistory(trimmed)
    setInputValue('')
    setShowHistoryDropdown(false)
    setHistoryIndex(-1)

    // Check for special commands
    if (trimmed === '/NEX' || trimmed === '/EXIT') {
      onLeave()
      return
    }

    if (trimmed.startsWith('/N')) {
      onLeave(trimmed.slice(2).trim() || undefined)
      return
    }

    if (trimmed === '/H') {
      useTransactionStore.getState().showMessage({ key: 'noDebug' }, 'W')
      return
    }

    if (trimmed === '/O' || trimmed.startsWith('/O')) {
      useTransactionStore.getState().showMessage({ key: 'noNewSession' }, 'W')
      return
    }

    if (trimmed === '/I') {
      useTransactionStore.getState().showMessage({ key: 'useLogOff' }, 'W')
      return
    }

    onActionCode(trimmed)
  }, [onActionCode, onLeave, addToHistory])

  const handleKeyDown = useCallback((e: React.KeyboardEvent) => {
    switch (e.key) {
      case 'Enter':
        e.preventDefault()
        handleSubmit(inputValue)
        break
      case 'ArrowDown':
        e.preventDefault()
        if (showHistoryDropdown && history.length > 0) {
          setHistoryIndex(prev => Math.min(prev + 1, history.length - 1))
        }
        break
      case 'ArrowUp':
        e.preventDefault()
        if (showHistoryDropdown && history.length > 0) {
          setHistoryIndex(prev => Math.max(prev - 1, -1))
        }
        break
      case 'Escape':
        setShowHistoryDropdown(false)
        setHistoryIndex(-1)
        break
      case 'F4':
        e.preventDefault()
        setShowHistoryDropdown(prev => !prev)
        break
    }
  }, [inputValue, showHistoryDropdown, history, handleSubmit])

  const handleInputChange = useCallback((e: React.ChangeEvent<HTMLInputElement>) => {
    setInputValue(e.target.value)
    if (e.target.value.length >= 1 && !showHistoryDropdown && history.length > 0) {
      setShowHistoryDropdown(true)
    }
  }, [showHistoryDropdown, history])

  const handleHistorySelect = useCallback((code: string) => {
    setInputValue(code)
    setShowHistoryDropdown(false)
    setHistoryIndex(-1)
    inputRef.current?.focus()
  }, [])

  const handleBlur = useCallback(() => {
    // Delay to allow click on dropdown items
    setTimeout(() => setShowHistoryDropdown(false), 150)
  }, [])

  // Click outside to close dropdown
  useEffect(() => {
    const handleClickOutside = (event: MouseEvent) => {
      if (dropdownRef.current && !dropdownRef.current.contains(event.target as Node) &&
          inputRef.current && !inputRef.current.contains(event.target as Node)) {
        setShowHistoryDropdown(false)
      }
    }
    document.addEventListener('mousedown', handleClickOutside)
    return () => document.removeEventListener('mousedown', handleClickOutside)
  }, [])

  const filteredHistory = history.filter(h => 
    h.toLowerCase().includes(inputValue.toLowerCase())
  ).slice(0, 10)

  return (
    <div className="sap-command">
      <div className="sap-command-line">
        <label htmlFor="command-field" className="sr-only">{t('commandLabel')}</label>
        <input
          ref={inputRef}
          id="command-field"
          type="text"
          value={inputValue}
          onChange={handleInputChange}
          onKeyDown={handleKeyDown}
          onFocus={() => history.length > 0 && setShowHistoryDropdown(true)}
          onBlur={handleBlur}
          placeholder={t('commandPlaceholder')}
          autoComplete="off"
          spellCheck={false}
          className="sap-field sap-command-input"
        />
        {txnId && (
          <span className="sap-command-context">
            {actionCode} · {txnId.slice(0, 8)}
          </span>
        )}
      </div>

      {showHistoryDropdown && filteredHistory.length > 0 && (
        <div
          ref={dropdownRef}
          className="sap-command-history"
        >
          {filteredHistory.map((code, index) => (
            <div
              key={code}
              onClick={() => handleHistorySelect(code)}
              onMouseEnter={() => setHistoryIndex(index)}
              className="sap-command-entry"
              data-active={index === historyIndex}
            >
              {code}
            </div>
          ))}
          {filteredHistory.length < history.length && (
            <div className="sap-command-note">
              {t('historyCount', { shown: filteredHistory.length, total: history.length })}
            </div>
          )}
        </div>
      )}

      {showHistoryDropdown && filteredHistory.length === 0 && history.length > 0 && (
        <div
          ref={dropdownRef}
          className="sap-command-history sap-command-note"
        >
          {t('historyEmpty')}
        </div>
      )}
    </div>
  )
}

// Status bar component
interface StatusBarProps {
  message?: string
  messageType?: 'E' | 'W' | 'I' | 'S'
  systemInfo?: {
    client?: string
    user?: string
    tenant?: string
    server?: string
  }
}

export const StatusBar: React.FC<StatusBarProps> = ({
  message,
  messageType = 'I',
  systemInfo,
}) => {
  const t = useT()
  return (
    <div className="sap-statusbar">
      <div className={message ? `sap-status-msg sap-status-${messageType}` : undefined}>{message || t('ready')}</div>
      <div className="sap-status-info">
        {systemInfo?.client && <span title={t('client')}>{systemInfo.client}</span>}
        {systemInfo?.user && <span title={t('user')}>{systemInfo.user}</span>}
        {systemInfo?.tenant && <span title={t('client')}>{systemInfo.tenant}</span>}
        {systemInfo?.server && <span title={t('server')}>{systemInfo.server}</span>}
      </div>
    </div>
  )
}
