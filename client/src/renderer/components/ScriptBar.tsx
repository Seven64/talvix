// Sichtbare Anzeige während Aufzeichnung und Lauf. Ein Lauf sperrt die Oberfläche bis auf „Stopp“,
// damit Eingaben von Hand nicht in das Skript geraten.
import React, { useEffect, useRef } from 'react'
import { useT } from '../i18n'
import { useScriptStore } from '../scripting/scriptStore'

export const ScriptBar: React.FC = () => {
  const t = useT()
  const { phase, count, running, finishRecording, stop } = useScriptStore()
  const button = useRef<HTMLButtonElement>(null)
  const playing = phase === 'running'

  useEffect(() => {
    if (!playing) return
    button.current?.focus()
    const onKey = (e: KeyboardEvent) => {
      // Die Bildschirmsperre liegt darüber und braucht die Tastatur.
      if (document.querySelector('.sap-lock-overlay')) return
      const own = document.activeElement === button.current && (e.key === 'Enter' || e.key === ' ')
      if (e.key === 'Escape') stop()
      if (own) return
      e.preventDefault()
      e.stopPropagation()
      button.current?.focus()
    }
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  }, [playing, stop])

  if (phase === 'idle') return null
  const bar = (
    <div className="sap-script-bar">
      <span role="status">{playing
        ? t('scriptRunning', { name: running?.name ?? '', n: Math.min(count + 1, running?.steps.length ?? 1), of: running?.steps.length ?? 0 })
        : t('scriptRecording', { n: count })}</span>
      <button ref={button} type="button" className="sap-btn" onClick={() => (playing ? stop() : finishRecording())}>{t(playing ? 'scriptStop' : 'scriptFinish')}</button>
    </div>
  )
  return playing ? <div className="sap-script-shield" role="alertdialog" aria-modal="true" aria-label={t('scripts')}>{bar}</div> : bar
}
