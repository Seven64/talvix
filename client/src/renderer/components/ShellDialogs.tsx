// Dialoge der Shell: Tasten und Befehle (F1), Hilfe zum Feld (F1 im Feld), Liste der Modi (/o).
import React from 'react'
import type { ScreenField, TableColumn } from '@shared/types'
import { COMMAND_HELP } from '../commands'
import { useT, type UiKey } from '../i18n'
import { SHORTCUTS, keyText, type ShortcutId } from '../shortcuts'
import { MAX_MODES, type TxnTab } from '../stores/transactionStore'
import { isNumeric, isInteger } from './format'
import { Icon } from './Icon'
import { Modal } from './Modal'

export const KeysDialog: React.FC<{ onClose: () => void }> = ({ onClose }) => {
  const t = useT()
  const table = (head: UiKey, rows: [string, string][]) => (
    <table className="sap-admin-table sap-keys">
      <thead><tr><th scope="col">{t(head)}</th><th scope="col">{t('keysEffect')}</th></tr></thead>
      <tbody>{rows.map(([key, text]) => <tr key={key}><td><kbd>{key}</kbd></td><td>{text}</td></tr>)}</tbody>
    </table>
  )
  return (
    <Modal title={t('keysTitle')} onClose={onClose} wide>
      <div className="sap-keys-columns">
        {table('keysColumn', [
          ...(Object.keys(SHORTCUTS) as ShortcutId[]).map((id): [string, string] => [keyText(id, t), t(SHORTCUTS[id].text)]),
          [`Alt+1 … ${MAX_MODES}`, t('keyModeNumber')],
        ])}
        {table('commandsColumn', COMMAND_HELP.map(([code, key]) => [code, t(key)]))}
      </div>
      <div className="sap-modal-buttons"><button type="button" className="sap-btn" onClick={onClose}>{t('close')}</button></div>
    </Modal>
  )
}

export type FieldInfo = { type: string } & Pick<ScreenField, 'name' | 'label' | 'length' | 'decimals' | 'required' | 'readonly' | 'secret' | 'value_help' | 'options'>

export const columnInfo = (c: TableColumn): FieldInfo => ({ ...c, name: c.field, label: c.header, readonly: !c.editable })

const describe = (f: FieldInfo): UiKey =>
  f.secret ? 'fieldSecret' : f.options?.length ? 'fieldSelect' : f.type === 'DATS' ? 'fieldDate' : isInteger(f.type) ? 'fieldDigits'
    : isNumeric(f.type) ? 'fieldNumber' : f.type === 'LCHR' ? 'fieldLongText' : 'fieldText'

export const FieldDialog: React.FC<{ field: FieldInfo; onClose: () => void; onKeys: () => void }> = ({ field, onClose, onKeys }) => {
  const t = useT()
  const { length, decimals } = field
  const facts: [UiKey, string][] = [
    ['fieldTechnical', field.name],
    ['fieldType', field.type],
    ['fieldLength', !length ? t('fieldLengthOpen') : decimals ? t('fieldLengthDecimals', { n: length, decimals }) : String(length)],
    ['fieldRequired', t(field.required ? 'yes' : 'no')],
    ['fieldInput', t(field.readonly ? 'fieldInputNo' : 'fieldInputYes')],
  ]
  return (
    <Modal title={t('fieldHelp', { name: field.label || field.name })} onClose={onClose}>
      <p>{t(describe(field))}{field.value_help && !field.readonly && ` ${t('fieldValueHelp')}`}</p>
      <dl className="sap-facts">
        {facts.map(([key, value]) => <React.Fragment key={key}><dt>{t(key)}</dt><dd>{value}</dd></React.Fragment>)}
      </dl>
      <div className="sap-modal-buttons">
        <button type="button" className="sap-btn" onClick={onClose}>{t('close')}</button>
        <button type="button" className="sap-btn sap-btn-quiet" onClick={onKeys}>{t('keysTitle')}</button>
      </div>
    </Modal>
  )
}

export const isUnsaved = (tab: Pick<TxnTab, 'dirtyScreens'>) => tab.dirtyScreens.length > 0

export const ModesDialog: React.FC<{
  modes: TxnTab[]
  current: string | null
  onSelect: (id: string) => void
  onCloseMode: (id: string) => void
  onClose: () => void
}> = ({ modes, current, onSelect, onCloseMode, onClose }) => {
  const t = useT()
  const onKeyDown = (e: React.KeyboardEvent<HTMLElement>) => {
    const step = e.key === 'ArrowDown' ? 1 : e.key === 'ArrowUp' ? -1 : 0
    if (!step) return
    e.preventDefault()
    const rows = [...e.currentTarget.querySelectorAll<HTMLElement>('.sap-list-row')]
    rows[Math.max(0, Math.min(rows.length - 1, rows.indexOf(document.activeElement as HTMLElement) + step))]?.focus()
  }
  return (
    <Modal title={t('modes')} onClose={onClose}>
      {modes.length === 0 ? <p>{t('modesEmpty')}</p> : (
        <div onKeyDown={onKeyDown}>
          {modes.map((mode, i) => {
            const state = [
              mode.id === current && t('modeCurrent'), mode.isLoading && t('processing'),
              mode.lost && t('modeLost'), isUnsaved(mode) && t('modeUnsaved'),
            ].filter(Boolean).join(', ')
            return (
              <div key={mode.id} className="sap-mode-row">
                <button type="button" className="sap-list-row" aria-current={mode.id === current || undefined} onClick={() => { onSelect(mode.id); onClose() }}>
                  <span className="sap-mode-number">{i + 1}</span>
                  <span className="sap-tree-code">{mode.code}</span>
                  <span className="sap-list-main">{mode.screen?.title}</span>
                  <span className="sap-muted sap-list-side">{state}</span>
                </button>
                <button type="button" className="sap-f4-btn" aria-label={t('closeTab', { code: mode.code })} title={t('closeTab', { code: mode.code })} onClick={() => onCloseMode(mode.id)}>
                  <Icon name="close" size={12} />
                </button>
              </div>
            )
          })}
        </div>
      )}
      <p className="sap-help-info">{t('modesHint', { n: MAX_MODES })}</p>
      <div className="sap-modal-buttons"><button type="button" className="sap-btn" onClick={onClose}>{t('close')}</button></div>
    </Modal>
  )
}
