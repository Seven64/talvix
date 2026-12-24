// E2E: steuert die gebaute Desktop-App (client/dist) gegen einen laufenden Server.
//   pnpm --filter talvix-client build:electron
//   TALVIX_E2E_URL=http://127.0.0.1:8080 TALVIX_E2E_TENANT=DEMO TALVIX_E2E_USER=admin \
//   TALVIX_E2E_PASSWORD=… node client/scripts/e2e-electron.mjs
// Mit TALVIX_E2E_WRITE=1 zusätzlich alle Menüeinträge mit echten Belegen (nur gegen eine Testdatenbank),
// mit TALVIX_E2E_SHOTS=<Ordner> dazu Bildschirmfotos.
// Visual-Loop: TALVIX_E2E_PHASE=<Name> schreibt nach artifacts/live/<Name>-<Screen>.png (überschreibt) und
// gibt nur Fehler und eine Tabelle aus. TALVIX_E2E_ONLY=shell,material,orders,logistics,finance,users,language
// begrenzt den Lauf. shell allein liest nur; logistics bucht Belege und braucht bzw. ergänzt die Standardkonten.
// TALVIX_E2E_PORT (Vorgabe 18093) trennt gleichzeitige Läufe, z. B. je Gruppe.
// Braucht nur Node ab 22 (fetch, WebSocket) und das Electron-Binary (client/scripts/setup-electron.ps1).
import { spawn, execFileSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { tmpdir } from 'node:os'
import { join, relative } from 'node:path'
import { fileURLToPath } from 'node:url'

const { TALVIX_E2E_URL: url = 'http://127.0.0.1:8080', TALVIX_E2E_TENANT: tenant = 'DEMO',
  TALVIX_E2E_USER: user = 'admin', TALVIX_E2E_PASSWORD: password, TALVIX_E2E_CODE: code = 'MM.PUR.001',
  TALVIX_E2E_PHASE: phase, TALVIX_E2E_ONLY: only = '', TALVIX_E2E_PORT: port = '18093' } = process.env
const root = join(fileURLToPath(new URL('.', import.meta.url)), '..', '..')
const shots = phase ? join(root, 'artifacts', 'live') : process.env.TALVIX_E2E_SHOTS
const write = phase ? only !== 'shell' : process.env.TALVIX_E2E_WRITE
const on = (group) => !only || only.split(',').includes(group)
if (!password) { console.error('TALVIX_E2E_PASSWORD fehlt'); process.exit(2) }

const client = join(root, 'client')
const electron = createRequire(join(client, 'package.json'))('electron')
const profile = mkdtempSync(join(tmpdir(), 'talvix-e2e-'))
const env = { ...process.env }
for (const k of ['NODE_ENV', 'BUILD_TARGET', 'ELECTRON_RUN_AS_NODE']) delete env[k]
const app = spawn(electron, [client, `--user-data-dir=${profile}`, `--remote-debugging-port=${port}`], { stdio: 'ignore', env })

const sleep = (ms) => new Promise((r) => setTimeout(r, ms))
let failed = 0
let deviations = [] // Abweichungen seit dem letzten Bildschirmfoto
const screens = []
const check = (name, ok) => {
  if (!ok) { failed++; deviations.push(name) }
  if (!ok || !phase) console.log(ok ? 'PASS' : 'FAIL', name)
}
const stop = async () => {
  if (process.platform === 'win32') {
    try { execFileSync('taskkill', ['/pid', String(app.pid), '/T', '/F'], { stdio: 'ignore' }) } catch { /* schon beendet */ }
  } else app.kill()
  await sleep(500)
  try { rmSync(profile, { recursive: true, force: true, maxRetries: 5 }) } catch { /* temporäres Profil */ }
}

try {
  let page
  for (let i = 0; i < 60 && !page; i++) {
    await sleep(500)
    try { page = (await (await fetch(`http://127.0.0.1:${port}/json`)).json()).find((t) => t.type === 'page') } catch { /* startet noch */ }
  }
  if (!page) throw new Error('App-Fenster nicht gefunden')
  check('Fenster lädt dist/renderer', page.url.includes('dist/renderer/index.html'))

  const ws = new WebSocket(page.webSocketDebuggerUrl)
  await new Promise((resolve, reject) => { ws.onopen = resolve; ws.onerror = reject })
  let id = 0
  const pending = new Map()
  ws.onmessage = (e) => { const m = JSON.parse(e.data); pending.get(m.id)?.(m.result); pending.delete(m.id) }
  const cdp = (method, params = {}) => new Promise((r) => { pending.set(++id, r); ws.send(JSON.stringify({ id, method, params })) })
  const js = async (expression) => (await cdp('Runtime.evaluate', { expression, returnByValue: true })).result?.value
  const until = async (expression, ms = 8000) => {
    for (let t = 0; t < ms; t += 200) { if (await js(expression) === true) return true; await sleep(200) }
    return false
  }
  const has = (sel) => `!!document.querySelector(${JSON.stringify(sel)})`
  const fill = async (sel, value) => {
    await js(`(() => { const e = document.querySelector(${JSON.stringify(sel)}); e.focus()
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(e, ${JSON.stringify(value)})
      e.dispatchEvent(new Event('input', { bubbles: true })) })()`)
    await sleep(150)
  }
  const submit = (sel) => js(`document.querySelector(${JSON.stringify(sel)}).requestSubmit()`)
  // modifiers: 1 Alt, 2 Strg, 8 Shift
  const press = async (key, vk, modifiers = 0) => {
    const code = /^\d$/.test(key) ? `Digit${key}` : key
    for (const type of ['keyDown', 'keyUp']) await cdp('Input.dispatchKeyEvent', { type, key, code, windowsVirtualKeyCode: vk, modifiers })
  }
  const insert = async (text) => { await cdp('Input.insertText', { text }); await sleep(60) }
  const reload = async () => { await js('location.reload()'); await sleep(1500) }

  if (shots) mkdirSync(shots, { recursive: true })
  const shot = async (name) => {
    if (!shots) return
    await sleep(450) // Einschwingen abwarten
    const file = join(shots, `${phase ? phase + '-' : ''}${name}.png`)
    writeFileSync(file, Buffer.from((await cdp('Page.captureScreenshot', { format: 'png' })).data, 'base64'))
    screens.push([name, deviations.length ? 'Abweichung' : 'ok', deviations.join('; ') || '–', relative(root, file).replaceAll('\\', '/')])
    deviations = []
  }
  check('Anmeldemaske sichtbar', await until(has('#logon-user')))
  check('Preload aktiv', await js('typeof window.talvixSecrets?.load') === 'function')
  const system = { id: 'e2e', name: 'E2E', description: '', url, tenant, env: 'DEV', folder: '', favorite: true, lastUsedAt: null }
  await js(`localStorage.setItem('talvix-systems', ${JSON.stringify(JSON.stringify({ state: { systems: [system], selectedId: 'e2e' }, version: 0 }))})`)
  await reload()

  await fill('#logon-user', user); await fill('#logon-password', password + '-falsch'); await submit('form')
  check('falsches Passwort wird gemeldet', await until(has('.sap-logon-error')))
  if (on('shell')) await shot('Login')
  await fill('#logon-password', password); await submit('form')
  check('Anmeldung', await until(`!${has('#logon-user')}`))
  if (on('shell')) { await sleep(400); await shot('Start') }

  const command = '#command-field'
  const open = has('.sap-tab')
  for (const [name, vk] of [['F12', 123], ['F3', 114]]) {
    await fill(command, code); await press('Enter', 13)
    check(`Transaktion startet (vor ${name})`, await until(open))
    await press(name, vk)
    check(`${name} beendet die Transaktion`, await until(`!(${open})`))
  }

  const { menuTests, shellTests } = await import('./e2e-menu.mjs')
  if (on('shell')) await shellTests({ js, until, press, check, shot, fill })
  if (write) {
    await menuTests({ js, until, press, insert, check, shot, on })
  }
  if (on('shell')) {
    await js(`document.activeElement?.blur()`)
    await fill(command, '/ome21n'); await press('Enter', 13)
    check('Modus für Abmelden startet', await until(open))
    await fill('#fld-partner', 'x')
    await fill(command, '/nend'); await press('Enter', 13)
    check('/nend fragt bei offenen Eingaben nach', await until(has('[role=alertdialog]')))
    await shot('Abmelden-Rueckfrage')
    await press('Escape', 27)
    check('Escape behält Sitzung und Eingaben', await until(`!${has('[role=alertdialog]')} && document.querySelector('#fld-partner')?.value === 'x'`))
    await fill(command, '/nex'); await press('Enter', 13)
    check('/nex meldet ohne Rückfrage ab', await until(has('#logon-user')))
    await fill('#logon-user', user); await fill('#logon-password', password); await submit('form')
    check('erneute Anmeldung', await until(`!${has('#logon-user')}`))
  }

  await js(`localStorage.setItem('talvix-locked', '1')`); await reload()
  check('Bildschirmsperre überlebt Neuladen', await until(has('.sap-lock-card')))
  if (on('shell')) await shot('Sperre')
  await fill('.sap-lock-card input', password + '-falsch'); await submit('.sap-lock-card'); await sleep(1000)
  check('falsches Passwort entsperrt nicht', await js(has('.sap-lock-card')))
  await fill('.sap-lock-card input', password); await submit('.sap-lock-card')
  check('Entsperren', await until(`!${has('.sap-lock-card')}`))
  ws.close()
} catch (err) {
  failed++
  console.error('FEHLER', err.message)
} finally {
  await stop()
}
if (phase) {
  if (deviations.length) screens.push(['(ohne Bild)', 'Abweichung', deviations.join('; '), '–'])
  console.log('| Screen | Status | Abweichung | PNG |\n|---|---|---|---|')
  for (const row of screens) console.log(`| ${row.join(' | ')} |`)
}
process.exit(failed ? 1 : 0)
