/** Ton und Vibration unterscheiden Erfolg und Fehler, ohne dass man hinsehen muss. */
export function signal(audio: AudioContext | null, ok: boolean) {
  navigator.vibrate?.(ok ? 60 : [120, 80, 120])
  if (!audio) return
  void audio.resume()
  const tone = audio.createOscillator()
  const volume = audio.createGain()
  const end = audio.currentTime + (ok ? 0.1 : 0.35)
  tone.frequency.value = ok ? 1400 : 280
  volume.gain.value = 0.15
  tone.connect(volume).connect(audio.destination)
  tone.start()
  tone.stop(end)
}

let shared: AudioContext | null = null

/** Ton für Hand-Scanner. Erst nach einem Tastendruck aufrufen, vorher bleibt der Browser stumm. */
export function beep(ok: boolean) {
  if (!shared && 'AudioContext' in window) shared = new AudioContext()
  signal(shared, ok)
}
