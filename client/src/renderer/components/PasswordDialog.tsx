// Eigenes Passwort ändern. Die Regeln prüft der Server; hier nur die Wiederholung.
import React, { useState } from 'react'
import { errorText, tx, useT, type UiText } from '../i18n'
import { useAuthStore } from '../stores/authStore'
import { useUiStore } from '../stores/uiStore'
import { Modal } from './Modal'

const EMPTY = { current: '', next: '', repeat: '' }

export function PasswordDialog({ onClose }: { onClose: () => void }) {
  const t = useT()
  const username = useAuthStore((s) => s.username)
  const [form, setForm] = useState(EMPTY)
  const [error, setError] = useState<UiText>('')
  const [busy, setBusy] = useState(false)

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (busy) return
    if (form.next !== form.repeat) {
      setError({ key: 'passwordMismatch' })
      return
    }
    setError('')
    setBusy(true)
    try {
      await useAuthStore.getState().changePassword(form.current, form.next)
      useUiStore.getState().toast({ key: 'passwordChanged' }, 'S')
      onClose()
    } catch (err) {
      setError(errorText(err, 'errPasswordChange'))
      setBusy(false)
    }
  }

  const field = (name: keyof typeof EMPTY, label: string, autoComplete: string) => (
    <label className="sap-form-block">{label}
      <input
        className="sap-field"
        type="password"
        autoComplete={autoComplete}
        value={form[name]}
        onChange={(e) => setForm({ ...form, [name]: e.target.value })}
        required
      />
    </label>
  )

  return (
    <Modal title={t('changePassword')} onClose={onClose}>
      <form className="sap-dialog-form" onSubmit={(e) => void submit(e)}>
        <input type="text" name="username" autoComplete="username" value={username ?? ''} readOnly hidden />
        {field('current', t('passwordCurrent'), 'current-password')}
        {field('next', t('passwordNew'), 'new-password')}
        {field('repeat', t('passwordRepeat'), 'new-password')}
        <p className="sap-help-info">{t('passwordHint')}</p>
        {error && <div className="sap-field-error-text" role="alert">{tx(error)}</div>}
        <div className="sap-modal-buttons">
          <button type="button" className="sap-btn" onClick={onClose}>{t('cancel')}</button>
          <button type="submit" className="sap-btn sap-btn-primary" disabled={busy || !form.current || !form.next || !form.repeat}>{t('changePassword')}</button>
        </div>
      </form>
    </Modal>
  )
}
