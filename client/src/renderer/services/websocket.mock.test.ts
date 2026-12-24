// Demo-Modus: Masken in Protokollform, unbekannte Codes mit klarer Meldung.
import { describe, it, expect } from 'vitest'
import { MockWebSocketService } from './websocket.mock'

describe('MockWebSocketService', () => {
  const ws = new MockWebSocketService('ws://demo')

  it('liefert Masken im Client-Vertrag und wiederholt die Eingaben', async () => {
    const { txn_id, screen } = await ws.request('txn.start', { action_code: 'ME21N' })
    expect(screen.screen_id).toBe('ME21N')
    expect(screen.gui_status.functions.map((f) => f.code)).toContain('SAVE')
    expect(screen.table_controls[0].rows[0]).toHaveLength(screen.table_controls[0].columns.length)
    const next = await ws.request('screen.input', { txn_id, ok_code: 'ENTER', field_values: { LIFNR: '42' } })
    expect(next.screen.fields.find((f) => f.name === 'LIFNR')?.value).toBe('42')
  })

  it('meldet Codes ohne Demo-Maske, statt die Bestellmaske zu zeigen', async () => {
    await expect(ws.request('txn.start', { action_code: 'FB50' })).rejects.toThrow('FB50 ist im Demo-Modus nicht verfügbar')
  })
})
