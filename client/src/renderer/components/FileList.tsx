// Dateien, die eine Maske zum Herunterladen anbietet.
import React, { useState } from 'react'
import type { FileRef } from '@shared/types'
import { errorText, tx, useT, type UiText } from '../i18n'
import { downloadFile } from '../services/files'

const size = (bytes: number) => (bytes < 1024 ? `${bytes} B` : bytes < 1024 * 1024 ? `${Math.ceil(bytes / 1024)} KB` : `${(bytes / 1024 / 1024).toFixed(1)} MB`)

export const FileList: React.FC<{ files: FileRef[] }> = ({ files }) => {
  const t = useT()
  const [error, setError] = useState<UiText | null>(null)
  const [loading, setLoading] = useState<string | null>(null)
  const load = async (file: FileRef) => {
    setError(null)
    setLoading(file.id)
    try { await downloadFile(file) } catch (err) { setError(errorText(err, 'errDownload')) } finally { setLoading(null) }
  }
  return (
    <fieldset className="sap-group sap-no-print">
      <legend>{t('files')}</legend>
      <div className="sap-actions">
        {files.map((f) => (
          <button key={f.id} type="button" className="sap-btn" disabled={loading !== null} title={`SHA-256 ${f.sha256}`} aria-label={t('fileDownload', { name: f.name })} onClick={() => void load(f)}>
            {f.name} ({size(f.size)})
          </button>
        ))}
      </div>
      {error && <p role="alert" className="sap-field-error-text">{tx(error)}</p>}
    </fieldset>
  )
}
