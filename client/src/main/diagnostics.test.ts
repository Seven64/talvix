// Kanäle des Diagnosepakets im Hauptprozess: Absender, Inhalt, Dateiname, Fehler ohne Pfad.
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { registerDiagnostics } from './diagnostics'

const mocks = vi.hoisted(() => ({
  handlers: {} as Record<string, (...args: unknown[]) => unknown>,
  showSaveDialog: vi.fn(),
  writeFile: vi.fn(),
}))
vi.mock('electron', () => ({
  app: { getVersion: () => '0.1.0' },
  dialog: { showSaveDialog: mocks.showSaveDialog },
  ipcMain: { handle: (channel: string, handler: (...args: unknown[]) => unknown) => { mocks.handlers[channel] = handler } },
}))
vi.mock('fs/promises', () => ({ default: { writeFile: mocks.writeFile }, writeFile: mocks.writeFile }))

const mainFrame = {}
const window = { webContents: { mainFrame } }
const call = (channel: string, content?: unknown, senderFrame: unknown = mainFrame) => mocks.handlers[channel]({ senderFrame }, content)

describe('Diagnose im Hauptprozess', () => {
  beforeEach(() => {
    ;(process as { getSystemVersion?: () => string }).getSystemVersion = () => '6.8.0-generic'
    mocks.showSaveDialog.mockReset().mockResolvedValue({ canceled: false, filePath: 'D:/ziel.json' })
    mocks.writeFile.mockReset().mockResolvedValue(undefined)
    registerDiagnostics(() => window as never)
  })

  it('kennt genau zwei Kanäle und antwortet nur dem eigenen Fenster', async () => {
    expect(Object.keys(mocks.handlers)).toEqual(['diagnostics:system', 'diagnostics:save'])
    expect(call('diagnostics:system')).toMatchObject({ version: '0.1.0', osVersion: '6.8.0' })
    expect(call('diagnostics:system', undefined, {})).toBeNull()
    expect(await call('diagnostics:save', {}, {})).toBe('failed')
    expect(mocks.showSaveDialog).not.toHaveBeenCalled()
  })

  it('schreibt nur geprüften Inhalt unter dem vorgegebenen Namen', async () => {
    const content = { filePath: 'C:/Windows/x', password: 'GEHEIM', app: { version: 'GEHEIM' }, settings: { theme: 'dark', token: 'GEHEIM' } }
    expect(await call('diagnostics:save', content)).toBe('saved')
    expect(mocks.showSaveDialog.mock.calls[0][1]).toMatchObject({ defaultPath: 'talvix-diagnose.json' })
    const [path, text] = mocks.writeFile.mock.calls[0]
    expect(path).toBe('D:/ziel.json')
    expect(text).not.toContain('GEHEIM')
    expect(JSON.parse(text)).toMatchObject({ app: { version: '0.1.0' }, settings: { theme: 'dark' } })
  })

  it('meldet Abbruch und Fehler ohne Pfad', async () => {
    mocks.showSaveDialog.mockResolvedValueOnce({ canceled: true, filePath: '' })
    expect(await call('diagnostics:save', {})).toBe('canceled')
    expect(mocks.writeFile).not.toHaveBeenCalled()
    mocks.writeFile.mockRejectedValueOnce(new Error('EACCES D:/ziel.json'))
    expect(await call('diagnostics:save', 'unsinn')).toBe('failed')
  })
})
