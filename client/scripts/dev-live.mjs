// Live-Entwicklung: Server mit Neustart bei Änderung und Client mit HMR (http://127.0.0.1:5174).
//   TALVIX_LIVE_DB_DSN=postgres://talvix@127.0.0.1:55432/t_live?sslmode=disable node client/scripts/dev-live.mjs
// Nur gegen eine Wegwerf-Datenbank: Migrationen laufen automatisch, der Admin wird angelegt.
// Weitere Argumente gehen an Vite, z. B. --bypass-lock neben einem zweiten Dev-Server.
// Schlägt ein Build fehl, läuft der letzte funktionierende Server weiter.
import { spawn, spawnSync } from 'node:child_process'
import { mkdtempSync, watch } from 'node:fs'
import { createRequire } from 'node:module'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

const { TALVIX_LIVE_DB_DSN: dsn, TALVIX_LIVE_PORT: port = '18100', TALVIX_LIVE_WEB_PORT: webPort = '5174' } = process.env
if (!dsn) { console.error('TALVIX_LIVE_DB_DSN fehlt (Wegwerf-Datenbank)'); process.exit(2) }

const root = join(fileURLToPath(new URL('.', import.meta.url)), '..', '..')
const server = join(root, 'server')
const client = join(root, 'client')
const out = mkdtempSync(join(tmpdir(), 'talvix-live-'))
const env = { ...process.env, TALVIX_DB_DSN: dsn, TALVIX_HTTP_ADDR: `localhost:${port}`, TALVIX_REQUIRE_RLS: 'true',
  TALVIX_ALLOWED_ORIGINS: `http://127.0.0.1:${webPort},http://localhost:${webPort}`, TALVIX_BCRYPT_COST: '10', TALVIX_RATE_LIMIT_PER_MINUTE: '100000', TALVIX_MFA_SECRET: 'nur-fuer-lokale-entwicklung',
  TALVIX_BOOTSTRAP_TENANT: 'DEMO', TALVIX_BOOTSTRAP_USERNAME: 'admin',
  TALVIX_BOOTSTRAP_PASSWORD: process.env.TALVIX_LIVE_PASSWORD ?? 'live-demo-2026' }
const log = (text) => console.log(`[live ${new Date().toLocaleTimeString('de-DE')}] ${text}`)

let running, count = 0
const stop = () => new Promise((resolve) => {
  if (!running || running.exitCode !== null) return resolve()
  running.once('exit', resolve)
  running.kill()
})
async function rebuild() {
  const exe = join(out, `talvix-live-${++count}${process.platform === 'win32' ? '.exe' : ''}`)
  const build = spawnSync('go', ['build', '-o', exe, './cmd/server'], { cwd: server, encoding: 'utf8' })
  if (build.status !== 0) return log(`Build fehlgeschlagen, alter Server läuft weiter:\n${build.stderr.split('\n').slice(0, 8).join('\n')}`)
  const boot = spawnSync(exe, ['bootstrap'], { cwd: server, env, encoding: 'utf8' })
  if (boot.status !== 0) return log(`Migration/Bootstrap fehlgeschlagen: ${boot.stderr.trim().split('\n').at(-1)}`)
  await stop()
  running = spawn(exe, ['serve'], { cwd: server, env, stdio: ['ignore', 'inherit', 'inherit'] })
  log(`Server läuft auf http://127.0.0.1:${port}`)
}

let timer, busy = false, again = false
async function changed() {
  if (busy) { again = true; return }
  busy = true
  try { await rebuild() } finally { busy = false }
  if (again) { again = false; void changed() }
}
await changed()
watch(server, { recursive: true }, (_event, file) => {
  if (!file || !/\.(go|sql|mod)$/.test(file) || file.endsWith('_test.go')) return
  clearTimeout(timer)
  timer = setTimeout(changed, 800)
})
const vite = createRequire(join(client, 'package.json')).resolve('vite/package.json').replace(/package\.json$/, 'bin/vite.js')
const web = spawn(process.execPath, [vite, '--host', '127.0.0.1', '--port', webPort, ...process.argv.slice(2)], { cwd: client, stdio: 'inherit', env: { ...process.env, VITE_API_BASE: `http://localhost:${port}` } })
for (const signal of ['SIGINT', 'SIGTERM']) process.on(signal, async () => { web.kill(); await stop(); process.exit(0) })
web.on('exit', async (code) => { await stop(); process.exit(code ?? 0) })
