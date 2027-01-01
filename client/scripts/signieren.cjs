// electron-builder ruft das für jede Programmdatei, den Uninstaller, Setup-EXE und MSI auf.
// Ohne die Umgebungsvariable SIGNATUR bleibt alles unsigniert, siehe docs/CODE-SIGNING.md.
const { execFile } = require('node:child_process');
const path = require('node:path');
const { promisify } = require('node:util');

const script = path.join(__dirname, '../../.github/scripts/signieren.ps1');
let queue = Promise.resolve();

exports.sign = ({ path: file }) => {
  if (!process.env.SIGNATUR) return Promise.resolve();
  // Nacheinander: Der erste Aufruf lädt die Werkzeuge
  queue = queue.then(async () => {
    const { stdout } = await promisify(execFile)('pwsh', ['-NoProfile', '-File', script, '-Pfad', file]);
    console.log(`${path.basename(file)}: ${stdout.trim()}`);
  });
  return queue;
};
