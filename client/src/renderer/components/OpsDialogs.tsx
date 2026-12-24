// Einhängepunkt für App.tsx: Optionen, Diagnose, Skripte samt Anzeige des Laufs.
import React, { useEffect } from 'react'
import { useScriptStore } from '../scripting/scriptStore'
import { scriptingOn, useOptionsStore } from '../stores/optionsStore'
import { DiagnosticsDialog } from './DiagnosticsDialog'
import { OptionsDialog } from './OptionsDialog'
import { ScriptBar } from './ScriptBar'
import { ScriptDialog } from './ScriptDialog'
import '../styles/ops.css'

export type OpsDialog = 'options' | 'diagnostics' | null

export const OpsDialogs: React.FC<{ dialog: OpsDialog; onChange: (dialog: OpsDialog) => void }> = ({ dialog, onChange }) => {
  const scriptsOpen = useScriptStore((s) => s.open)
  const scripting = useOptionsStore(scriptingOn)
  const close = () => onChange(null)
  return (
    <>
      {dialog === 'options' && <OptionsDialog onClose={close} onDiagnostics={() => onChange('diagnostics')} />}
      {dialog === 'diagnostics' && <DiagnosticsDialog onClose={close} />}
      {scriptsOpen && scripting && <ScriptDialog />}
      <ScriptBar />
    </>
  )
}

/** Schriftgröße an <html>; die Größen stehen in theme.css. */
export function useTextSize() {
  const textSize = useOptionsStore((s) => s.textSize)
  useEffect(() => { document.documentElement.dataset.text = textSize }, [textSize])
}
