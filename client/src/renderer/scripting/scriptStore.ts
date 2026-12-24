// Zustand des Scriptings: Aufzeichnung, Lauf, Text des Skripts. Nur im Arbeitsspeicher, denn ein Skript
// enthält eingegebene Werte; eine Abmeldung verwirft alles.
import { create } from 'zustand'
import type { UiText } from '../i18n'
import { useAuthStore } from '../stores/authStore'
import { scriptingOn, useOptionsStore } from '../stores/optionsStore'
import { startRecording, type Recording } from './recorder'
import { runScript, type RunResult } from './runner'
import { formatScript, type Script } from './script'

interface ScriptState {
  open: boolean
  phase: 'idle' | 'recording' | 'running'
  /** Skripttext im Dialog */
  text: string
  notice: UiText | null
  /** Schritte: aufgezeichnet oder ausgeführt */
  count: number
  running: Script | null
  result: RunResult | null
  setOpen: (open: boolean) => void
  setText: (text: string) => void
  record: () => void
  finishRecording: (reason?: UiText) => void
  play: (script: Script) => Promise<void>
  stop: () => void
}

const EMPTY = { open: false, phase: 'idle', text: '', notice: null, count: 0, running: null, result: null } as const

let recording: Recording | null = null
let abort: AbortController | null = null

export const useScriptStore = create<ScriptState>((set, get) => ({
  ...EMPTY,

  setOpen: (open) => set({ open }),
  setText: (text) => set({ text, notice: null, result: null }),

  record: () => {
    if (get().phase !== 'idle' || !scriptingOn()) return
    recording = startRecording((count) => set({ count }), (key) => get().finishRecording({ key }))
    set({ phase: 'recording', open: false, count: 0, notice: null, result: null })
  },

  finishRecording: (reason) => {
    if (!recording) return
    const { steps, secrets } = recording.stop()
    recording = null
    const code = steps.find((s) => s.do === 'start')?.code
    set({
      phase: 'idle', open: true, count: 0,
      text: steps.length > 0 ? formatScript({ name: code ? `Script ${code}` : 'Script', steps }) : get().text,
      notice: reason ?? (steps.length === 0 ? { key: 'scriptEmpty' } : secrets ? { key: 'scriptSecretsSkipped' } : null),
    })
  },

  play: async (script) => {
    if (get().phase !== 'idle') return
    const own = new AbortController()
    abort = own
    set({ phase: 'running', open: false, running: script, count: 0, notice: null, result: null })
    const result = await runScript(script, own.signal, (count) => { if (abort === own) set({ count }) })
    if (abort !== own) return // inzwischen abgemeldet
    abort = null
    set({ phase: 'idle', open: true, running: null, result })
  },

  stop: () => abort?.abort(),
}))

// Abmelden beendet alles; die nächste Person sieht weder Skript noch gelesene Werte.
useAuthStore.subscribe((s, before) => {
  if (s.isAuthenticated || !before.isAuthenticated) return
  abort?.abort()
  abort = null
  recording?.stop()
  recording = null
  useScriptStore.setState(EMPTY)
})

// Schalter aus (Benutzer oder Server): laufende Aufzeichnung endet, ein Lauf bricht selbst ab.
useOptionsStore.subscribe((s) => {
  if (!scriptingOn(s) && recording) useScriptStore.getState().finishRecording({ key: 'scriptOff' })
})
