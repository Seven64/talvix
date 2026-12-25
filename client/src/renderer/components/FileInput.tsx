// Feld vom Typ FILE: lädt die gewählte Datei hoch, der Feldwert ist ihre ID.
import React, { useRef, useState } from 'react'
import { errorText, tx, useT, type UiText } from '../i18n'
import { uploadFile } from '../services/files'
import { useTransactionStore } from '../stores/transactionStore'

interface FileInputProps extends React.AriaAttributes {
  id: string
  value: string
  busy?: boolean
  readOnly?: boolean
  className?: string
  onChange: (value: string) => void
}

export const FileInput: React.FC<FileInputProps> = ({ value, busy, readOnly, className, onChange, ...rest }) => {
  const t = useT()
  const code = useTransactionStore((s) => s.actionCode)
  const [chosen, setChosen] = useState<{ id: string; name: string } | null>(null)
  const [uploading, setUploading] = useState(false)
  const [error, setError] = useState<UiText | null>(null)
  const latest = useRef(0)

  const choose = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    e.target.value = '' // dieselbe Datei erneut wählen können
    if (!file || !code) return
    const run = ++latest.current
    setError(null)
    setUploading(true)
    try {
      const ref = await uploadFile(code, file)
      if (run !== latest.current) return
      setChosen({ id: ref.id, name: ref.name })
      onChange(ref.id)
    } catch (err) {
      if (run !== latest.current) return
      setChosen(null)
      onChange('')
      setError(errorText(err, 'errUpload'))
    } finally {
      if (run === latest.current) setUploading(false)
    }
  }

  const status = uploading ? t('fileUploading') : !value ? t('fileNone') : chosen?.id === value ? chosen.name : t('fileReady')
  return (
    <span className="sap-file-input">
      <input {...rest} type="file" className={className} data-value-input="" disabled={busy || readOnly || uploading} onChange={(e) => void choose(e)} />
      <span role="status" className="sap-help-info">{status}</span>
      {error && <span role="alert" className="sap-field-error-text">{tx(error)}</span>}
    </span>
  )
}
