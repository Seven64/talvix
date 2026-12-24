// Diagnosepaket: zeigt genau den Inhalt der Datei, gespeichert wird erst auf Knopfdruck.
import React, { useEffect, useState } from 'react'
import { formatDiagnostics, type Diagnostics } from '@shared/diagnostics'
import { useT } from '../i18n'
import { collectDiagnostics, saveDiagnostics } from '../services/diagnostics'
import { useUiStore } from '../stores/uiStore'
import { Modal } from './Modal'

export const DiagnosticsDialog: React.FC<{ onClose: () => void }> = ({ onClose }) => {
  const t = useT()
  const [data, setData] = useState<Diagnostics | null>(null)
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    let current = true
    void collectDiagnostics().then((collected) => { if (current) setData(collected) })
    return () => { current = false }
  }, [])

  const save = async () => {
    if (!data) return
    setFailed(false)
    const result = await saveDiagnostics(data)
    if (result === 'failed') setFailed(true)
    if (result !== 'saved') return
    useUiStore.getState().toast({ key: 'diagnosticsSaved' }, 'S')
    onClose()
  }

  return (
    <Modal title={t('diagnostics')} onClose={onClose} wide>
      <p>{t('diagnosticsText')}</p>
      {data ? <pre className="sap-diagnostics sap-mono" tabIndex={0} aria-label={t('diagnosticsPreview')}>{formatDiagnostics(data)}</pre> : <p className="sap-muted" role="status">{t('busy')}</p>}
      {failed && <div className="sap-field-error-text" role="alert">{t('diagnosticsFailed')}</div>}
      <div className="sap-modal-buttons">
        <button type="button" className="sap-btn" onClick={onClose}>{t('cancel')}</button>
        <button type="button" className="sap-btn sap-btn-primary" disabled={!data} onClick={() => void save()}>{t('diagnosticsSave')}</button>
      </div>
    </Modal>
  )
}
