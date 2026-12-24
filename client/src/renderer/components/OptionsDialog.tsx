// Client-Optionen (Menü „System“). Jede Änderung gilt sofort und nur auf diesem Gerät.
import React, { useId } from 'react'
import { LANGUAGES, useT, type UiKey } from '../i18n'
import { useScriptStore } from '../scripting/scriptStore'
import { START_VIEWS, TEXT_SIZES, resetOptions, useOptionsStore } from '../stores/optionsStore'
import { clearHistory } from '../stores/personalStore'
import { ACCENTS, AUTO_LOCK_MINUTES, THEMES, useUiStore } from '../stores/uiStore'
import { Modal } from './Modal'

function Choice<T extends string>({ label, value, options, onChange }: {
  label: string
  value: T
  options: [T, string][]
  onChange: (value: T) => void
}) {
  const id = useId()
  return (
    <>
      <label htmlFor={id}>{label}</label>
      <select id={id} className="sap-field" value={value} onChange={(e) => onChange(e.target.value as T)}>
        {options.map(([key, text]) => <option key={key} value={key}>{text}</option>)}
      </select>
    </>
  )
}

export const OptionsDialog: React.FC<{ onClose: () => void; onDiagnostics: () => void }> = ({ onClose, onDiagnostics }) => {
  const t = useT()
  const ui = useUiStore()
  const options = useOptionsStore()
  const named = <T extends string>(keys: Record<T, UiKey>) => (Object.keys(keys) as T[]).map((key): [T, string] => [key, t(keys[key])])

  return (
    <Modal title={t('options')} onClose={onClose}>
      <div className="sap-options">
        <Choice label={t('optionTheme')} value={ui.theme} options={named(THEMES)} onChange={ui.setTheme} />
        <Choice label={t('optionAccent')} value={ui.accent} options={named(ACCENTS)} onChange={ui.setAccent} />
        <Choice label={t('optionTextSize')} value={options.textSize} options={named(TEXT_SIZES)} onChange={(v) => options.setOption('textSize', v)} />
        <Choice label={t('language')} value={ui.language} options={Object.entries(LANGUAGES) as [typeof ui.language, string][]} onChange={ui.setLanguage} />
        <Choice label={t('optionStartView')} value={options.startView} options={named(START_VIEWS)} onChange={(v) => options.setOption('startView', v)} />
        <Choice
          label={t('optionAutoLock')}
          value={String(ui.autoLockMinutes)}
          options={AUTO_LOCK_MINUTES.map((n) => [String(n), n ? t('autoLockMinutes', { n }) : t('off')])}
          onChange={(v) => ui.setAutoLockMinutes(Number(v))}
        />
      </div>

      <div className="sap-option-row">
        <label className="sap-check">
          <input type="checkbox" checked={ui.fieldHistory} onChange={(e) => ui.setFieldHistory(e.target.checked)} />
          <span>{t('optionHistory')}</span>
        </label>
        <button type="button" className="sap-btn" onClick={() => { clearHistory(); ui.toast({ key: 'historyCleared' }, 'S') }}>{t('optionHistoryClear')}</button>
      </div>

      {options.scriptingAllowed && (
        <div className="sap-option-row">
          <label className="sap-check">
            <input type="checkbox" checked={options.scripting} onChange={(e) => options.setOption('scripting', e.target.checked)} />
            <span>{t('optionScripting')}</span>
          </label>
          <button type="button" className="sap-btn" disabled={!options.scripting} onClick={() => { onClose(); useScriptStore.getState().setOpen(true) }}>{t('scripts')}</button>
          <p className="sap-help-info">{t('optionScriptingHint')}</p>
        </div>
      )}

      <div className="sap-modal-buttons">
        <button type="button" className="sap-btn sap-btn-quiet" onClick={onDiagnostics}>{t('diagnostics')}</button>
        <button type="button" className="sap-btn sap-btn-quiet" title={t('optionResetHint')} onClick={resetOptions}>{t('optionReset')}</button>
        <span className="sap-spacer" />
        <button type="button" className="sap-btn" onClick={onClose}>{t('close')}</button>
      </div>
    </Modal>
  )
}
