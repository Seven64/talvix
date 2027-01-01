// electron-builder ruft das für jede Programmdatei, den Uninstaller, Setup-EXE und MSI auf.
// Ohne die Umgebungsvariable SIGNATUR bleibt alles unsigniert, siehe docs/CODE-SIGNING.md.
import { execFile } from 'node:child_process'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { promisify } from 'node:util'

const script = fileURLToPath(new URL('../../.github/scripts/signieren.ps1', import.meta.url))
let queue = Promise.resolve()

export function sign({ path: file }) {
  if (!process.env.SIGNATUR) return Promise.resolve()
  // Nacheinander: Der erste Aufruf lädt die Werkzeuge
  queue = queue.then(async () => {
    const { stdout } = await promisify(execFile)('pwsh', ['-NoProfile', '-File', script, '-Pfad', file])
    console.log(`${path.basename(file)}: ${stdout.trim()}`)
  })
  return queue
}
