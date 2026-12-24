// Statuszeile: aktuelle Meldung mit Typ und Symbol, rechts Mandant, Benutzer, System und Maske.
// Ein Klick auf die Meldung zeigt Langtext, Fehlercode und die letzten Meldungen.
import React, { useState } from 'react'
import type { MessageTypeEnum } from '@shared/types'
import { formatDateTime, tx, useT, type UiKey, type UiText } from '../i18n'
import { useUiStore } from '../stores/uiStore'
import { Icon, type IconName } from './Icon'
import { Modal } from './Modal'

const KINDS: Record<MessageTypeEnum, { icon: IconName; name: UiKey; advice: UiKey }> = {
  S: { icon: 'check', name: 'msgTypeS', advice: 'msgHelpS' },
  W: { icon: 'warning', name: 'msgTypeW', advice: 'msgHelpW' },
  E: { icon: 'error', name: 'msgTypeE', advice: 'msgHelpE' },
  I: { icon: 'info', name: 'msgTypeI', advice: 'msgHelpI' },
  A: { icon: 'error', name: 'msgTypeA', advice: 'msgHelpA' },
  X: { icon: 'error', name: 'msgTypeA', advice: 'msgHelpA' },
}

export interface StatusMessage { type: MessageTypeEnum; text: UiText; code?: string }

export const MessageBadge: React.FC<{ type: MessageTypeEnum }> = ({ type }) => {
  const t = useT()
  return (
    <span className={`sap-msg-badge sap-msg-${type}`} title={t(KINDS[type].name)}>
      <Icon name={KINDS[type].icon} size={12} />{type}
    </span>
  )
}

export const StatusBar: React.FC<{
  message?: StatusMessage
  /** Bezeichnung und Wert, in Anzeigereihenfolge; leere Werte entfallen */
  info: [string, string][]
  onOpen: () => void
}> = ({ message, info, onOpen }) => {
  const t = useT()
  return (
    <div className="sap-statusbar">
      <div role="status" className="sap-status-live">
        <button type="button" className={`sap-status-msg${message ? ` sap-status-${message.type}` : ''}`} onClick={onOpen} title={t('messageDetails')}>
          {message && <MessageBadge type={message.type} />}
          <span>{message ? tx(message.text) : t('ready')}</span>
        </button>
      </div>
      <div className="sap-status-info">
        {info.filter(([, value]) => value).map(([label, value]) => <span key={label} title={label}><span className="sr-only">{label}: </span>{value}</span>)}
      </div>
    </div>
  )
}

export const MessagesDialog: React.FC<{ current?: StatusMessage; onClose: () => void }> = ({ current, onClose }) => {
  const t = useT()
  const log = useUiStore((s) => s.log)
  const [chosen, setChosen] = useState(() => log.find((e) => current && e.type === current.type && tx(e.text) === tx(current.text))?.id)
  const entry = log.find((e) => e.id === chosen) ?? log[0]

  return (
    <Modal title={t('messages')} onClose={onClose} wide>
      {!entry ? <p className="sap-muted">{t('messagesNone')}</p> : (
        <>
          <section className="sap-msg-detail" aria-live="polite">
            <div className="sap-actions"><MessageBadge type={entry.type} /><strong>{t(KINDS[entry.type].name)}</strong></div>
            <p className="sap-msg-long">{tx(entry.text)}</p>
            <p className="sap-muted">{t(KINDS[entry.type].advice)}</p>
            <dl className="sap-facts">
              {entry.code && <><dt>{t('messageCode')}</dt><dd className="sap-mono">{entry.code}</dd></>}
              {entry.txn && <><dt>{t('transaction')}</dt><dd className="sap-mono">{entry.txn}</dd></>}
              <dt>{t('time')}</dt><dd>{formatDateTime(entry.time)}</dd>
            </dl>
          </section>
          <section>
            <h3 className="sap-table-title">{t('messagesRecent')}</h3>
            <div className="sap-msg-log">
              {log.map((e) => (
                <button key={e.id} type="button" className="sap-list-row" aria-pressed={e.id === entry.id} onClick={() => setChosen(e.id)}>
                  <MessageBadge type={e.type} />
                  <span className="sap-list-main">{tx(e.text)}</span>
                  <span className="sap-muted sap-list-side">{formatDateTime(e.time).split(/,? /).at(-1)}</span>
                </button>
              ))}
            </div>
          </section>
        </>
      )}
      <div className="sap-modal-buttons"><button type="button" className="sap-btn" onClick={onClose}>{t('close')}</button></div>
    </Modal>
  )
}
