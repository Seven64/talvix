// WebSocket-Verifikation (Dev): Unauth-Ablehnung, First-Message-Auth, Admin-Handler, Lock-Konflikt/Freigabe.
// Tokens per Umgebung (keine Secrets im Repo):
//   TALVIX_TOKEN=<admin-token> TALVIX_TOKEN_DEMO=<kunde-token> node server/scripts/ws-verify.mjs
// Elemente: ein Admin-Token (FULL_ACCESS) und ein zweites Token eines anderen
// Benutzers mit Transaktionsrecht (z. B. Demo CASE_WORKER) für den Lock-Konflikt.

const url = process.env.TALVIX_WS_URL || 'ws://localhost:8080/ws'
const adminToken = process.env.TALVIX_TOKEN
const demoToken = process.env.TALVIX_TOKEN_DEMO
if (!adminToken || !demoToken) {
  console.error('TALVIX_TOKEN und TALVIX_TOKEN_DEMO sind erforderlich')
  process.exit(2)
}

let failures = 0
function check(name, ok, detail = '') {
  console.log(`${ok ? 'PASS' : 'FAIL'}  ${name}${detail ? ' — ' + detail : ''}`)
  if (!ok) failures++
}
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

class Conn {
  constructor() {
    this.ws = new WebSocket(url)
    this.waiters = new Map()
    this.seq = 0
    this.ws.addEventListener('message', (e) => this.onMessage(JSON.parse(e.data)))
  }
  onMessage(msg) {
    const w = this.waiters.get(msg.req_id) || (msg.op === 'auth.ok' ? this.waiters.get('auth-1') || this.waiters.get('auth') : null)
    if (w) { this.waiters.delete(msg.req_id); w(msg) }
    else if (msg.op === 'error' && !msg.req_id) this.lastAnonError = msg
    else this.lastAnonError = msg
  }
  waitFor(reqId, timeoutMs = 10000) {
    return new Promise((resolve, reject) => {
      this.waiters.set(reqId, resolve)
      setTimeout(() => reject(new Error(`timeout waiting for ${reqId}`)), timeoutMs)
    })
  }
  sendRaw(obj) { this.ws.send(JSON.stringify(obj)) }
  request(op, channel, payload) {
    const reqId = `v-${++this.seq}`
    this.sendRaw({ op, req_id: reqId, channel, payload })
    return this.waitFor(reqId)
  }
  async auth(token) {
    const p = this.waitFor('auth-1')
    this.sendRaw({ op: 'auth.login', req_id: 'auth-1', channel: 'dialog', payload: { token } })
    const msg = await p
    if (msg.op !== 'auth.ok') throw new Error(`auth fehlgeschlagen: ${msg.error?.code || msg.op}`)
  }
  open() { return new Promise((res, rej) => { this.ws.addEventListener('open', res, { once: true }); this.ws.addEventListener('error', rej, { once: true }) }) }
  close() { try { this.ws.close() } catch {} }
  closed() { return new Promise((res) => { if (this.ws.readyState === WebSocket.CLOSED) return res(); this.ws.addEventListener('close', res, { once: true }) }) }
}

// 1) Unauthentifizierte erste Nachricht wird abgewiesen, Verbindung geschlossen
{
  const c = new Conn()
  await c.open()
  const errP = new Promise((res) => {
    c.ws.addEventListener('message', (e) => { const m = JSON.parse(e.data); if (m.op === 'error') res(m) })
  })
  c.sendRaw({ op: 'txn.start', req_id: 'anon-1', channel: 'dialog', payload: { action_code: 'MM.PUR.001' } })
  const msg = await Promise.race([errP, sleep(3000).then(() => null)])
  check('unauth: AUTH_REQUIRED', msg?.error?.code === 'AUTH_REQUIRED', msg ? msg.error.code : 'keine Antwort')
  c.close()
}

// 2) Admin-Verbindung: Auth, Admin-User anlegen, Transaktion sperren
const admin = new Conn()
await admin.open()
await admin.auth(adminToken)
check('admin: First-Message-Auth ok', true)

const created = await admin.request('admin.create_user', 'admin', {
  username: 'wstest' + Date.now().toString(36), password: 'T' + crypto.randomUUID(), roles: ['VIEWER'],
})
check('admin.create_user (WS)', created.op === 'response' && !!created.payload?.id, created.error ? created.error.code : created.payload?.id)

const start1 = await admin.request('txn.start', 'dialog', { action_code: 'MM.PUR.001' })
check('txn.start Admin (Lock gesetzt)', start1.op === 'response' && !!start1.payload?.txn_id, start1.error ? start1.error.code : '')

// 3) Zweiter Benutzer: gleicher Aktionscode → Lock-Konflikt
const demo = new Conn()
await demo.open()
await demo.auth(demoToken)
const blocked = await demo.request('txn.start', 'dialog', { action_code: 'MM.PUR.001' })
check('Lock-Konflikt für zweiten Benutzer', blocked.error?.code === 'LOCK_CONFLICT', blocked.error?.code || blocked.op)

// 4) Admin-Logout gibt die Sperre frei (Server räumt beim Disconnect auf)
await admin.request('auth.logout', 'dialog', {})
admin.close()
await admin.closed()

let released = null
for (let i = 0; i < 10 && !released; i++) {
  await sleep(300)
  const retry = await demo.request('txn.start', 'dialog', { action_code: 'MM.PUR.001' })
  if (retry.op === 'response' && retry.payload?.txn_id) released = retry
}
check('Lock nach Logout freigegeben', !!released, released ? 'txn.start ok (2. Versuch erfolgreich)' : 'weiterhin gesperrt')

demo.close()
console.log(failures === 0 ? 'WS-VERIFY OK' : `WS-VERIFY: ${failures} Fehler`)
process.exit(failures === 0 ? 0 : 1)
