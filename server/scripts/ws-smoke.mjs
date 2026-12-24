// WebSocket-Smoke-Test gegen einen laufenden Server (Node >= 21, globales WebSocket).
// Authentifizierung wie im Client: erste Nachricht auth.login mit Token.
// Token wird aus der Umgebung gelesen — niemals ins Repo schreiben.
//
//   TALVIX_TOKEN=<session-token> node server/scripts/ws-smoke.mjs
//   TALVIX_WS_URL=ws://localhost:8080/ws TALVIX_TOKEN=... node server/scripts/ws-smoke.mjs
//
// Ablauf: auth.login → auth.ok → txn.start (dialog) → screen.input → auth.logout.
// Exit 0, sobald der Server auf jede Stufe antwortet (auch AUTHZ_DENIED bei
// fehlender Transaktions-Berechtigung gilt als Protokoll-ok).

const url = process.env.TALVIX_WS_URL || 'ws://localhost:8080/ws'
const token = process.env.TALVIX_TOKEN
if (!token) {
  console.error('TALVIX_TOKEN ist erforderlich (Session-Token aus POST /api/v1/auth/login)')
  process.exit(2)
}

const ws = new WebSocket(url)
const waiters = new Map()
let seq = 0

function send(op, channel, payload) {
  const reqId = `smoke-${++seq}`
  ws.send(JSON.stringify({ op, req_id: reqId, channel, payload }))
  return new Promise((resolve, reject) => {
    waiters.set(reqId, { resolve, reject })
    setTimeout(() => reject(new Error(`timeout waiting for ${op}`)), 10000)
  })
}

ws.addEventListener('message', (event) => {
  const msg = JSON.parse(event.data)
  if (msg.op === 'auth.ok') {
    waiters.get('auth-1')?.resolve(msg)
    waiters.delete('auth-1')
    return
  }
  const waiter = waiters.get(msg.req_id)
  if (waiter) {
    waiters.delete(msg.req_id)
    waiter.resolve(msg)
  }
})

function authSend() {
  ws.send(JSON.stringify({ op: 'auth.login', req_id: 'auth-1', channel: 'dialog', payload: { token } }))
  return new Promise((resolve, reject) => {
    waiters.set('auth-1', { resolve, reject })
    setTimeout(() => reject(new Error('timeout waiting for auth.ok')), 10000)
  })
}

ws.addEventListener('open', async () => {
  try {
    await authSend()
    console.log('auth.ok — Session akzeptiert')

    const start = await send('txn.start', 'dialog', { action_code: 'MM.PUR.001' })
    console.log('txn.start →', start.op, start.error ? `${start.error.code}: ${start.error.message}` : `txn_id=${start.payload?.txn_id}`)

    if (start.payload?.txn_id) {
      const input = await send('screen.input', 'dialog', {
        txn_id: start.payload.txn_id,
        ok_code: 'ENTER',
        field_values: { LIFNR: '0000100001' },
      })
      console.log('screen.input →', input.op, input.error ? input.error.code : 'ok')
    }

    const logout = await send('auth.logout', 'dialog', {})
    console.log('auth.logout →', logout.op, logout.error ? logout.error.code : 'ok')
    console.log('SMOKE OK')
    ws.close()
    process.exit(0)
  } catch (err) {
    console.error('SMOKE FAILED:', err.message)
    ws.close()
    process.exit(1)
  }
})

ws.addEventListener('error', () => {
  console.error('SMOKE FAILED: WebSocket-Fehler (läuft der Server auf', url, '?)')
  process.exit(1)
})

setTimeout(() => {
  console.error('SMOKE FAILED: Gesamt-Timeout')
  process.exit(1)
}, 30000)
