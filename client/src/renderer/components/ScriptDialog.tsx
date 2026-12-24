// Skripte: aufzeichnen, laden, prüfen, nach einer Zusammenfassung abspielen, Ergebnis ansehen.
import React, { useRef, useState } from 'react'
import { UiError, errorText, tx, useT, type UiText } from '../i18n'
import { MAX_SCRIPT_BYTES, parseScript, summarize, type Script } from '../scripting/script'
import { useScriptStore } from '../scripting/scriptStore'
import type { RunResult } from '../scripting/runner'
import { useAuthStore } from '../stores/authStore'
import { downloadFile } from './grid/gridExport'
import { Modal } from './Modal'

const SCRIPT_FILE = 'talvix-script.json'

const Result: React.FC<{ result: RunResult }> = ({ result }) => {
  const t = useT()
  const text = result.result === 'done' ? t('scriptDone', { n: result.done })
    : result.result === 'stopped' ? t('scriptStopped', { n: result.done })
      : t('scriptFailed', { n: result.done + 1, reason: result.error ?? '' })
  return (
    <section>
      <p role={result.result === 'failed' ? 'alert' : 'status'} className={result.result === 'failed' ? 'sap-field-error-text' : undefined}>{text}</p>
      {result.values.length > 0 && (
        <dl className="sap-facts">
          {result.values.map(({ field, value }, i) => <React.Fragment key={i}><dt className="sap-mono">{field}</dt><dd>{value || '–'}</dd></React.Fragment>)}
        </dl>
      )}
    </section>
  )
}

const Confirm: React.FC<{ script: Script; onBack: () => void }> = ({ script, onBack }) => {
  const t = useT()
  const tenant = useAuthStore((s) => s.tenantName)
  const { steps, transactions, functions, inputs, reads } = summarize(script)
  const facts: [string, string][] = [
    [t('scriptNameLabel'), script.name],
    [t('client'), tenant ?? ''],
    [t('scriptSteps'), String(steps)],
    [t('scriptTransactions'), transactions.join(', ') || t('scriptNone')],
    [t('scriptFunctions'), functions.join(', ') || t('scriptNone')],
    [t('scriptInputs'), String(inputs)],
    [t('scriptReads'), String(reads)],
  ]
  return (
    <Modal title={t('scriptConfirmTitle')} role="alertdialog" onClose={onBack}>
      <dl className="sap-facts">
        {facts.map(([label, value]) => <React.Fragment key={label}><dt>{label}</dt><dd>{value}</dd></React.Fragment>)}
      </dl>
      <p>{t('scriptConfirmText')}</p>
      <div className="sap-modal-buttons">
        <button type="button" className="sap-btn" onClick={onBack}>{t('back')}</button>
        <button type="button" className="sap-btn sap-btn-primary" onClick={() => void useScriptStore.getState().play(script)}>{t('scriptPlay')}</button>
      </div>
    </Modal>
  )
}

export const ScriptDialog: React.FC = () => {
  const t = useT()
  const { text, notice, result, setText, setOpen, record } = useScriptStore()
  const [error, setError] = useState<UiText>('')
  const [script, setScript] = useState<Script | null>(null)
  const file = useRef<HTMLInputElement>(null)

  if (script) return <Confirm script={script} onBack={() => setScript(null)} />

  const change = (next: string) => { setText(next); setError('') }
  const attempt = (action: () => void) => {
    try { setError(''); action() } catch (err) { setError(errorText(err, 'scriptNotJson')) }
  }
  const load = async (chosen: File | undefined) => {
    if (!chosen) return
    try {
      if (chosen.size > MAX_SCRIPT_BYTES) throw new UiError('scriptTooLarge', { n: MAX_SCRIPT_BYTES / 1024 })
      const content = await chosen.text()
      change(content)
      parseScript(content)
    } catch (err) {
      setError(errorText(err, 'scriptNotJson'))
    }
  }

  return (
    <Modal title={t('scripts')} onClose={() => setOpen(false)} wide>
      {result && <Result result={result} />}
      {notice && <p role="status">{tx(notice)}</p>}
      <div className="sap-actions">
        <button type="button" className="sap-btn" onClick={record}>{t('scriptRecord')}</button>
        <button type="button" className="sap-btn" onClick={() => file.current?.click()}>{t('scriptOpen')}</button>
        <button type="button" className="sap-btn" disabled={!text} onClick={() => attempt(() => { parseScript(text); downloadFile(SCRIPT_FILE, text, 'application/json') })}>{t('scriptSave')}</button>
        <input
          ref={file}
          type="file"
          accept=".json,application/json"
          hidden
          aria-label={t('scriptOpen')}
          onChange={(e) => { void load(e.target.files?.[0]); e.target.value = '' }}
        />
      </div>
      <label className="sap-form-block">{t('scriptText')}
        <textarea className="sap-field sap-mono sap-script-text" spellCheck={false} value={text} onChange={(e) => change(e.target.value)} />
      </label>
      {error && <div className="sap-field-error-text" role="alert">{tx(error)}</div>}
      <p className="sap-help-info">{t('scriptHint')}</p>
      <div className="sap-modal-buttons">
        <button type="button" className="sap-btn" onClick={() => setOpen(false)}>{t('close')}</button>
        <button type="button" className="sap-btn sap-btn-primary" disabled={!text.trim()} onClick={() => attempt(() => setScript(parseScript(text)))}>{t('scriptCheck')}</button>
      </div>
    </Modal>
  )
}
