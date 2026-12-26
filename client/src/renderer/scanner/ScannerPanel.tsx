// Kamera über der Maske. Sie bleibt offen, solange gescannt wird; die Maske darunter zeigt den Stand.
// Ohne HTTPS geben Browser keine Kamera frei: Dann lässt sich ein Foto des Codes aufnehmen.
import React, { useEffect, useRef, useState } from 'react'
import { useT, type UiKey } from '../i18n'
import { Icon } from '../components/Icon'
import { scanGate } from './gate'
import { signal } from './signal'
import '../styles/scanner.css'

export interface ScanResult { ok: boolean; text: string }

interface ScannerPanelProps {
  label: string
  /** Anfrage läuft: so lange nicht lesen */
  busy: boolean
  /** Verarbeitet einen Code; null ohne Rückmeldung */
  onCode: (code: string) => Promise<ScanResult | null>
  onClose: () => void
}

const INTERVAL_MS = 100

const loadDecoder = () => import('./decode').then((m) => m.decode)

/** Sichtbarer Ausschnitt des Bildes: Gelesen wird nur, was im Rahmen zu sehen ist. */
function grab(video: HTMLVideoElement, canvas: HTMLCanvasElement): ImageData | null {
  const { videoWidth: vw, videoHeight: vh, clientWidth, clientHeight } = video
  const pen = canvas.getContext('2d', { willReadFrequently: true })
  if (!pen || !vw || !clientWidth || !clientHeight) return null
  const scale = Math.max(clientWidth / vw, clientHeight / vh) // wie object-fit: cover
  const w = Math.min(vw, Math.round(clientWidth / scale))
  const h = Math.min(vh, Math.round(clientHeight / scale))
  canvas.width = w
  canvas.height = h
  pen.drawImage(video, (vw - w) / 2, (vh - h) / 2, w, h, 0, 0, w, h)
  return pen.getImageData(0, 0, w, h)
}

const cameraError = (err: unknown): UiKey => {
  const name = (err as { name?: string } | null)?.name ?? ''
  if (name === 'NotAllowedError' || name === 'SecurityError') return 'scanDenied'
  return name === 'NotFoundError' || name === 'OverconstrainedError' ? 'scanNoCamera' : 'scanFailed'
}

export const ScannerPanel: React.FC<ScannerPanelProps> = ({ label, busy, onCode, onClose }) => {
  const t = useT()
  const videoRef = useRef<HTMLVideoElement>(null)
  const photoRef = useRef<HTMLInputElement>(null)
  const audioRef = useRef<AudioContext | null>(null)
  const trackRef = useRef<MediaStreamTrack | null>(null)
  const [problem, setProblem] = useState<UiKey | null>(null)
  const [running, setRunning] = useState(false)
  const [light, setLight] = useState<boolean | null>(null) // null: nicht vorhanden
  const [last, setLast] = useState<ScanResult | null>(null)

  const handle = async (code: string) => {
    const result = await onCode(code)
    if (!result) return
    setLast(result)
    signal(audioRef.current, result.ok)
  }
  const latest = useRef({ handle, busy, onClose })
  latest.current = { handle, busy, onClose }

  useEffect(() => {
    let stopped = false
    let stream: MediaStream | undefined
    let timer: ReturnType<typeof setTimeout> | undefined
    // Im selben Klick wie das Öffnen, sonst bleibt der Ton auf dem iPhone stumm
    if ('AudioContext' in window) audioRef.current = new AudioContext()

    const start = async () => {
      if (!navigator.mediaDevices?.getUserMedia) return setProblem('scanInsecure')
      try {
        stream = await navigator.mediaDevices.getUserMedia({
          audio: false, video: { facingMode: { ideal: 'environment' }, width: { ideal: 1280 }, height: { ideal: 720 } },
        })
      } catch (err) {
        if (!stopped) setProblem(cameraError(err))
        return
      }
      const video = videoRef.current
      if (stopped || !video) return stream.getTracks().forEach((track) => track.stop())
      const [track] = stream.getVideoTracks()
      trackRef.current = track
      track.addEventListener('ended', () => { if (!stopped) setProblem('scanFailed') })
      if ((track.getCapabilities?.() as { torch?: boolean } | undefined)?.torch) setLight(false)
      video.srcObject = stream

      let decode: Awaited<ReturnType<typeof loadDecoder>>
      try {
        [decode] = await Promise.all([loadDecoder(), video.play()])
      } catch {
        if (!stopped) setProblem('scanLoadFailed')
        return
      }
      if (stopped) return
      setRunning(true)

      const gate = scanGate()
      const canvas = document.createElement('canvas')
      const tick = async () => {
        if (latest.current.busy) gate.hold(performance.now())
        else {
          const image = grab(video, canvas)
          // Ein einzelnes unlesbares Bild beendet das Scannen nicht
          const code = gate.see(image && await decode(image).catch(() => null), performance.now())
          if (code && !stopped) {
            await latest.current.handle(code)
            gate.hold(performance.now())
          }
        }
        if (!stopped) timer = setTimeout(() => void tick(), INTERVAL_MS)
      }
      void tick()
    }
    void start()

    // Im Hintergrund braucht niemand die Kamera
    const onHide = () => { if (document.hidden) latest.current.onClose() }
    document.addEventListener('visibilitychange', onHide)
    return () => {
      stopped = true
      clearTimeout(timer)
      document.removeEventListener('visibilitychange', onHide)
      stream?.getTracks().forEach((track) => track.stop())
      void audioRef.current?.close()
      audioRef.current = null
    }
  }, [])

  const toggleLight = async () => {
    try {
      await trackRef.current?.applyConstraints({ advanced: [{ torch: !light } as MediaTrackConstraintSet] })
      setLight(!light)
    } catch {
      setLight(null)
    }
  }

  const readPhoto = async (file: File | undefined) => {
    if (!file) return
    try {
      const code = await (await loadDecoder())(file)
      if (code) await handle(code)
      else setLast({ ok: false, text: t('scanNoCode') })
    } catch {
      setLast({ ok: false, text: t('scanLoadFailed') })
    }
  }

  return (
    <section className="sap-scanner sap-no-print" aria-label={t('scanFor', { name: label })}>
      {problem ? (
        <div className="sap-scanner-problem">
          <p role="alert">{t(problem)}</p>
          <input
            ref={photoRef}
            type="file"
            accept="image/jpeg,image/png"
            capture="environment"
            hidden
            aria-label={t('scanPhoto')}
            onChange={(e) => { const file = e.target.files?.[0]; e.target.value = ''; void readPhoto(file) }}
          />
          <button type="button" className="sap-btn" disabled={busy} onClick={() => photoRef.current?.click()}><Icon name="scan" />{t('scanPhoto')}</button>
        </div>
      ) : (
        <div className="sap-scanner-view" data-running={running || undefined}>
          <video ref={videoRef} muted playsInline aria-hidden="true" />
          {running && <span className="sap-scanner-aim" aria-hidden="true" />}
        </div>
      )}
      <div className="sap-scanner-bar">
        <p className="sap-scanner-result" role="status" data-result={last ? (last.ok ? 'ok' : 'error') : undefined}>
          {last?.text ?? (problem ? '' : t(running ? 'scanAim' : 'scanStarting'))}
        </p>
        {light !== null && (
          <button type="button" className="sap-btn" aria-pressed={light} onClick={() => void toggleLight()}><Icon name="light" filled={light} />{t('scanLight')}</button>
        )}
        <button type="button" className="sap-btn" onClick={onClose}><Icon name="close" />{t('close')}</button>
      </div>
    </section>
  )
}
