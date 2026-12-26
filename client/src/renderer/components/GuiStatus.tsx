// GuiStatus component for rendering function keys and toolbar (SAP GUI status)
// Icons kommen aus dem lokalen Set anhand des Funktionscodes; Zeichen aus fn.icon werden nicht angezeigt.
import React from 'react'
import { useT } from '../i18n'
import { functionKey, keyText } from '../shortcuts'
import { Icon, type IconName } from './Icon'
import type { GuiFunction, GuiStatus as GuiStatusType } from '@shared/types'

const FUNCTION_ICONS: Record<string, IconName | undefined> = {
  BACK: 'back', EXIT: 'exit', CANCEL: 'cancel', SAVE: 'save', PRINT: 'print', HELP: 'help',
  SEARCH: 'search', FIND: 'search', CREATE: 'plus', NEW: 'plus', CHANGE: 'edit', DELETE: 'trash',
  COPY: 'copy', EXPORT: 'download', REVERSE: 'undo', STORNO: 'undo', LOCK: 'lock',
  EXECUTE: 'play', FLOW: 'flow', ENTER: 'check', DOCS: 'search',
}

interface GuiStatusProps {
  status: GuiStatusType
  onFunctionPress: (code: string) => void
  disabledFunctions?: Set<string>
}

export const GuiStatus: React.FC<GuiStatusProps> = ({
  status,
  onFunctionPress,
  disabledFunctions = new Set(),
}) => {
  const t = useT()
  const { functions, title } = status

  const renderFunctionButton = (fn: GuiFunction) => {
    const isDisabled = !fn.enabled || disabledFunctions.has(fn.code)
    const icon = FUNCTION_ICONS[fn.code]
    const key = functionKey(fn.code, functions.filter((f) => f.enabled).map((f) => f.code))
    const variant = fn.type === 'critical' ? ' sap-fkey-critical' : fn.type === 'recommended' ? ' sap-fkey-recommended' : ''
    return (
      <button
        key={fn.code + fn.text}
        type="button"
        className={`sap-fkey-btn${variant}`}
        data-code={fn.code}
        onClick={() => !isDisabled && onFunctionPress(fn.code)}
        disabled={isDisabled}
        title={`${fn.text}${key ? ` · ${keyText(key, t)}` : ''} (${fn.code})`}
        aria-label={`${fn.text} (${fn.code})`}
      >
        {icon && <Icon name={icon} />}
        <span>{fn.text}</span>
        <kbd className="sap-fkey-code">{fn.code}</kbd>
      </button>
    )
  }

  return (
    <div className="sap-fkeybar" role="toolbar" aria-label={title || t('functionKeys')}>
      {functions.map(renderFunctionButton)}
    </div>
  )
}
