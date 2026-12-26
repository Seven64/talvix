// Dateien, die eine Maske zum Herunterladen anbietet.
import React, { useState } from 'react'
import type { FileRef } from '@shared/types'
import { errorText, tx, useT, type UiText } from '../i18n'
import { downloadFile, printFile } from '../services/files'
import { COARSE, useMedia } from '../viewport'

const size = (bytes: number) => (bytes < 1024 ? `${bytes} B` : bytes < 1024 * 1024 ? `${Math.ceil(bytes / 1024)} KB` : `${(bytes / 1024 / 1024).toFixed(1)} MB`)

export const FileList: React.FC<{ files: FileRef[] }> = ({ files }) => {
  const t = useT()
  const [error, setError] = useState<UiText | null>(null)
  const [loading, setLoading] = useState<string | null>(null)
  const touch = useMedia(COARSE) // Handys drucken aus der geöffneten Datei heraus
  const run = async (file: FileRef, action: (f: FileRef) => Promise<void>) => {
    setError(null)
    setLoading(file.id)
    try { await action(file) } catch (err) { setError(errorText(err, 'errDownload')) } finally { setLoading(null) }
  }
  return (
    <fieldset className="sap-group sap-no-print">
      <legend>{t('files')}</legend>
      <div className="sap-actions">
        {files.map((f) => (
          <React.Fragment key={f.id}>
            {f.mime === 'application/pdf' && !touch && (
              <button type="button" className="sap-btn" disabled={loading !== null} aria-label={t('filePrint', { name: f.name })} onClick={() => void run(f, printFile)}>
                {t('print')}
              </button>
            )}
            <button type="button" className="sap-btn" disabled={loading !== null} title={`SHA-256 ${f.sha256}`} aria-label={t('fileDownload', { name: f.name })} onClick={() => void run(f, downloadFile)}>
              {f.name} ({size(f.size)})
            </button>
          </React.Fragment>
        ))}
      </div>
      {error && <p role="alert" className="sap-field-error-text">{tx(error)}</p>}
    </fieldset>
  )
}
