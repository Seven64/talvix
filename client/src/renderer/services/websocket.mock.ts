// Mock WebSocket service for demo mode (works without backend)
import { UiError } from '../i18n'
import { useUiStore } from '../stores/uiStore'
import { DEMO_DE } from './demoTexts'
import type { Operations, ScreenInputRequest, ScreenModel, ValueOption } from '@shared/types'

type OperationKey = keyof Operations
type RequestPayload<Op extends OperationKey> = Operations[Op] extends { request: infer R } ? R : never
type ResponsePayload<Op extends OperationKey> = Operations[Op] extends { response: infer R } ? R : never
type EventPayload<Op extends OperationKey> = Operations[Op] extends { event: infer R } ? R : never

type EventHandler<Op extends OperationKey> = (payload: EventPayload<Op>) => void
type ErrorHandler = (error: WSError) => void

interface PendingRequest {
  resolve: (value: unknown) => void
  reject: (error: Error) => void
  timeout: ReturnType<typeof setTimeout>
}

interface WSError {
  code: string
  message: string
  details?: unknown
}

// Demo tenant and user data
const DEMO_TENANT = {
  id: '11111111-1111-1111-1111-111111111111',
  name: 'DEMO',
}

const DEMO_USER = {
  id: '22222222-2222-2222-2222-222222222222',
  username: 'demo',
  tenant_id: DEMO_TENANT.id,
}

const DEMO_SESSION = {
  token: 'demo-token-' + Date.now(),
  session_id: '33333333-3333-3333-3333-333333333333',
  user_id: DEMO_USER.id,
  tenant_id: DEMO_TENANT.id,
  expires_at: new Date(Date.now() + 8 * 60 * 60 * 1000).toISOString(),
}

// Angaben, die in den Demo-Daten stehen, die Darstellung aber nicht nutzt
interface Unused { row?: number; col?: number; hasF4?: boolean }

interface DemoScreen {
  screen: {
    name: string
    title: string
    program: string
    status: string
    fields: Array<Unused & { name: string; type: string; label: string; value: string; width: number; required?: boolean; options?: ValueOption[] }>
    tables: Array<{
      name: string
      title: string
      columns: Array<Unused & { field: string; header: string; type: string; width?: number; align?: string; options?: ValueOption[] }>
      rows: Array<Record<string, string>>
      toolbar: Array<{ code: string; text: string; icon: string }>
    }>
    buttons: Array<{ code: string; text: string; type: string }>
  }
  messages: Array<{ type: string; text: string; id?: string }>
}

const say = (text: string): string => (useUiStore.getState().language === 'de' ? DEMO_DE[text] ?? text : text)
const sayOptions = (options?: ValueOption[]) => options?.map((o) => ({ ...o, text: say(o.text) }))

// Wie der Server: gespeichert wird die Maske unübersetzt, ausgeliefert in der aktuellen Sprache.
function localize(screen: ScreenModel): ScreenModel {
  return {
    ...screen,
    title: say(screen.title),
    fields: screen.fields.map((f) => ({ ...f, label: say(f.label), options: sayOptions(f.options) })),
    table_controls: screen.table_controls.map((t) => ({
      ...t, title: say(t.title ?? ''), columns: t.columns.map((c) => ({ ...c, header: say(c.header), options: sayOptions(c.options) })),
    })),
    gui_status: { functions: screen.gui_status.functions.map((f) => ({ ...f, text: say(f.text) })) },
    messages: screen.messages.map((m) => ({ ...m, text: say(m.text) })),
  }
}

// Demo-Masken in die Form des Protokolls bringen (ScreenModel)
function toScreenModel({ screen, messages }: DemoScreen): ScreenModel {
  return {
    screen_id: screen.name,
    title: screen.title,
    fields: screen.fields.map((f) => ({
      name: f.name, label: f.label, type: f.type === 'SELECT' ? 'SELECT' : 'CHAR', value: f.value,
      required: f.required, readonly: f.type === 'OUTPUT', options: f.options,
    })),
    table_controls: screen.tables.map((t) => ({
      name: t.name,
      title: t.title,
      editable: true,
      columns: t.columns.map((c) => ({
        field: c.field, header: c.header, type: c.type === 'SELECT' ? 'SELECT' : c.align === 'right' ? 'DEC' : 'CHAR', width: c.width,
        decimals: c.align !== 'right' ? undefined : c.field.startsWith('NET') ? 2 : 3,
        align: c.align === 'right' ? 'right' : 'left', editable: c.type !== 'OUTPUT', options: c.options,
      })),
      rows: t.rows.map((row) => t.columns.map((c) => row[c.field] ?? '')),
    })),
    gui_status: {
      functions: screen.buttons.map((b) => ({
        code: b.code, text: b.text, icon: '', enabled: true, type: b.type === 'EMPHASIZED' ? 'recommended' : 'normal',
      })),
    },
    messages: messages as ScreenModel['messages'],
  }
}

// Demo screens for different action codes
const DEMO_SCREENS: Record<string, DemoScreen> = {
  ME21N: {
    screen: {
      name: 'ME21N',
      title: 'Create Purchase Order',
      program: 'SAPMM06E',
      status: 'CREATE',
      fields: [
        { name: 'EBELN', type: 'OUTPUT', label: 'Purchase Order', value: '', row: 1, col: 1, width: 20 },
        { name: 'BSTYP', type: 'SELECT', label: 'Document Type', value: 'F', required: true, row: 1, col: 2, width: 15, options: [{ value: 'F', text: 'Standard PO' }, { value: 'K', text: 'Consignment' }, { value: 'S', text: 'Third-party' }] },
        { name: 'BUKRS', type: 'INPUT', label: 'Company Code', value: '1000', required: true, row: 2, col: 1, width: 10 },
        { name: 'LIFNR', type: 'INPUT', label: 'Vendor', value: '', required: true, row: 2, col: 2, width: 15, hasF4: true },
        { name: 'WAERS', type: 'SELECT', label: 'Currency', value: 'EUR', row: 3, col: 1, width: 10, options: [{ value: 'EUR', text: 'EUR' }, { value: 'USD', text: 'USD' }, { value: 'GBP', text: 'GBP' }] },
        { name: 'ZTERM', type: 'INPUT', label: 'Payment Terms', value: '0001', row: 3, col: 2, width: 10, hasF4: true },
        { name: 'INCO1', type: 'INPUT', label: 'Incoterms', value: '', row: 4, col: 1, width: 10, hasF4: true },
        { name: 'INCO2', type: 'INPUT', label: 'Incoterms Location', value: '', row: 4, col: 2, width: 20 },
      ],
      tables: [
        {
          name: 'PO_ITEMS',
          title: 'Item Overview',
          columns: [
            { field: 'POSNR', header: 'Item', type: 'OUTPUT', width: 60 },
            { field: 'MATNR', header: 'Material', type: 'INPUT', width: 120, hasF4: true },
            { field: 'TXZ01', header: 'Short Text', type: 'OUTPUT', width: 250 },
            { field: 'MENGE', header: 'Qty', type: 'INPUT', width: 80, align: 'right' },
            { field: 'MEINS', header: 'UoM', type: 'SELECT', width: 60, options: [{ value: 'PC', text: 'PC' }, { value: 'KG', text: 'KG' }, { value: 'M', text: 'M' }] },
            { field: 'NETPR', header: 'Net Price', type: 'INPUT', width: 100, align: 'right' },
            { field: 'PEINH', header: 'Per', type: 'INPUT', width: 50, align: 'right' },
            { field: 'WERKS', header: 'Plant', type: 'INPUT', width: 60, hasF4: true },
            { field: 'LGORT', header: 'Stor. Loc.', type: 'INPUT', width: 80, hasF4: true },
          ],
          rows: [
            { POSNR: '00010', MATNR: '', TXZ01: '', MENGE: '1', MEINS: 'PC', NETPR: '100.00', PEINH: '1', WERKS: '1000', LGORT: '0001' },
          ],
          toolbar: [
            { code: 'NEW', text: 'New', icon: '+' },
            { code: 'DELETE', text: 'Delete', icon: '🗑' },
            { code: 'COPY', text: 'Copy', icon: '📋' },
          ],
        },
      ],
      buttons: [
        { code: 'SAVE', text: 'Save', type: 'EMPHASIZED' },
        { code: 'BACK', text: 'Back', type: 'DEFAULT' },
        { code: 'EXIT', text: 'Exit', type: 'DEFAULT' },
      ],
    },
    messages: [{ type: 'S', text: 'Enter purchase order data', id: 'msg1' }],
  },
  ME22N: {
    screen: {
      name: 'ME22N',
      title: 'Change Purchase Order',
      program: 'SAPMM06E',
      status: 'CHANGE',
      fields: [
        { name: 'EBELN', type: 'INPUT', label: 'Purchase Order', value: '', required: true, row: 1, col: 1, width: 20, hasF4: true },
        { name: 'BSTYP', type: 'OUTPUT', label: 'Document Type', value: 'F', row: 1, col: 2, width: 15 },
        { name: 'BUKRS', type: 'OUTPUT', label: 'Company Code', value: '1000', row: 2, col: 1, width: 10 },
        { name: 'LIFNR', type: 'OUTPUT', label: 'Vendor', value: '0000100001', row: 2, col: 2, width: 15 },
        { name: 'WAERS', type: 'OUTPUT', label: 'Currency', value: 'EUR', row: 3, col: 1, width: 10 },
      ],
      tables: [
        {
          name: 'PO_ITEMS',
          title: 'Item Overview',
          columns: [
            { field: 'POSNR', header: 'Item', type: 'OUTPUT', width: 60 },
            { field: 'MATNR', header: 'Material', type: 'OUTPUT', width: 120 },
            { field: 'TXZ01', header: 'Short Text', type: 'OUTPUT', width: 250 },
            { field: 'MENGE', header: 'Qty', type: 'INPUT', width: 80, align: 'right' },
            { field: 'MEINS', header: 'UoM', type: 'OUTPUT', width: 60 },
            { field: 'NETPR', header: 'Net Price', type: 'INPUT', width: 100, align: 'right' },
            { field: 'WERKS', header: 'Plant', type: 'INPUT', width: 60, hasF4: true },
            { field: 'LGORT', header: 'Stor. Loc.', type: 'INPUT', width: 80, hasF4: true },
          ],
          rows: [
            { POSNR: '00010', MATNR: 'MAT-001', TXZ01: 'Laptop Computer', MENGE: '5', MEINS: 'PC', NETPR: '850.00', WERKS: '1000', LGORT: '0001' },
            { POSNR: '00020', MATNR: 'MAT-002', TXZ01: 'Monitor 24"', MENGE: '10', MEINS: 'PC', NETPR: '250.00', WERKS: '1000', LGORT: '0001' },
          ],
          toolbar: [
            { code: 'NEW', text: 'New', icon: '+' },
            { code: 'DELETE', text: 'Delete', icon: '🗑' },
            { code: 'COPY', text: 'Copy', icon: '📋' },
          ],
        },
      ],
      buttons: [
        { code: 'SAVE', text: 'Save', type: 'EMPHASIZED' },
        { code: 'BACK', text: 'Back', type: 'DEFAULT' },
        { code: 'EXIT', text: 'Exit', type: 'DEFAULT' },
      ],
    },
    messages: [{ type: 'S', text: 'Change purchase order 4500000001', id: 'msg1' }],
  },
  VA01: {
    screen: {
      name: 'VA01',
      title: 'Create Sales Order',
      program: 'SAPMV45A',
      status: 'CREATE',
      fields: [
        { name: 'VBELN', type: 'OUTPUT', label: 'Sales Order', value: '', row: 1, col: 1, width: 20 },
        { name: 'AUART', type: 'SELECT', label: 'Order Type', value: 'OR', required: true, row: 1, col: 2, width: 15, options: [{ value: 'OR', text: 'Standard Order' }, { value: 'CS', text: 'Cash Sale' }, { value: 'RE', text: 'Return' }] },
        { name: 'VKORG', type: 'INPUT', label: 'Sales Org.', value: '1000', required: true, row: 2, col: 1, width: 10, hasF4: true },
        { name: 'VTWEG', type: 'INPUT', label: 'Distr. Channel', value: '10', required: true, row: 2, col: 2, width: 10, hasF4: true },
        { name: 'SPART', type: 'INPUT', label: 'Division', value: '00', required: true, row: 3, col: 1, width: 10, hasF4: true },
        { name: 'KUNNR', type: 'INPUT', label: 'Sold-to Party', value: '', required: true, row: 3, col: 2, width: 15, hasF4: true },
      ],
      tables: [
        {
          name: 'SO_ITEMS',
          title: 'Item Overview',
          columns: [
            { field: 'POSNR', header: 'Item', type: 'OUTPUT', width: 60 },
            { field: 'MATNR', header: 'Material', type: 'INPUT', width: 120, hasF4: true },
            { field: 'ARKTX', header: 'Short Text', type: 'OUTPUT', width: 250 },
            { field: 'KWMENG', header: 'Qty', type: 'INPUT', width: 80, align: 'right' },
            { field: 'VRKME', header: 'UoM', type: 'SELECT', width: 60, options: [{ value: 'PC', text: 'PC' }, { value: 'KG', text: 'KG' }] },
            { field: 'NETWR', header: 'Net Value', type: 'OUTPUT', width: 100, align: 'right' },
            { field: 'WERKS', header: 'Plant', type: 'INPUT', width: 60, hasF4: true },
          ],
          rows: [],
          toolbar: [
            { code: 'NEW', text: 'New', icon: '+' },
            { code: 'DELETE', text: 'Delete', icon: '🗑' },
          ],
        },
      ],
      buttons: [
        { code: 'SAVE', text: 'Save', type: 'EMPHASIZED' },
        { code: 'BACK', text: 'Back', type: 'DEFAULT' },
        { code: 'EXIT', text: 'Exit', type: 'DEFAULT' },
      ],
    },
    messages: [{ type: 'S', text: 'Enter sales order data', id: 'msg1' }],
  },
  MM01: {
    screen: {
      name: 'MM01',
      title: 'Create Material',
      program: 'SAPLMGMM',
      status: 'CREATE',
      fields: [
        { name: 'MATNR', type: 'INPUT', label: 'Material', value: '', required: true, row: 1, col: 1, width: 20, hasF4: true },
        { name: 'MTART', type: 'SELECT', label: 'Material Type', value: 'FERT', required: true, row: 1, col: 2, width: 15, options: [{ value: 'FERT', text: 'Finished Product' }, { value: 'ROH', text: 'Raw Material' }, { value: 'HALB', text: 'Semi-finished' }, { value: 'HAWA', text: 'Trading Goods' }] },
        { name: 'MATKL', type: 'INPUT', label: 'Material Group', value: '', required: true, row: 2, col: 1, width: 15, hasF4: true },
        { name: 'MEINS', type: 'SELECT', label: 'Base UoM', value: 'PC', required: true, row: 2, col: 2, width: 10, options: [{ value: 'PC', text: 'PC' }, { value: 'KG', text: 'KG' }, { value: 'M', text: 'M' }] },
        { name: 'WERKS', type: 'INPUT', label: 'Plant', value: '1000', row: 3, col: 1, width: 10, hasF4: true },
        { name: 'DISMM', type: 'INPUT', label: 'MRP Type', value: 'PD', row: 3, col: 2, width: 10 },
      ],
      tables: [],
      buttons: [
        { code: 'SAVE', text: 'Save', type: 'EMPHASIZED' },
        { code: 'BACK', text: 'Back', type: 'DEFAULT' },
        { code: 'EXIT', text: 'Exit', type: 'DEFAULT' },
      ],
    },
    messages: [{ type: 'S', text: 'Create material master record', id: 'msg1' }],
  },
  SU01: {
    screen: {
      name: 'SU01',
      title: 'User Maintenance',
      program: 'SAPMSUU0',
      status: 'DISPLAY',
      fields: [
        { name: 'BNAME', type: 'INPUT', label: 'User', value: '', required: true, row: 1, col: 1, width: 20, hasF4: true },
        { name: 'USTYP', type: 'SELECT', label: 'User Type', value: 'A', required: true, row: 1, col: 2, width: 15, options: [{ value: 'A', text: 'Dialog' }, { value: 'S', text: 'System' }, { value: 'C', text: 'CPIC' }, { value: 'B', text: 'BDE' }] },
        { name: 'GLTGV', type: 'INPUT', label: 'Valid From', value: '', row: 2, col: 1, width: 15 },
        { name: 'GLTGB', type: 'INPUT', label: 'Valid To', value: '', row: 2, col: 2, width: 15 },
        { name: 'CLASS', type: 'INPUT', label: 'License Type', value: 'Professional', row: 3, col: 1, width: 20 },
      ],
      tables: [
        {
          name: 'USER_ROLES',
          title: 'Assigned Roles',
          columns: [
            { field: 'ROLE', header: 'Role', type: 'INPUT', width: 150, hasF4: true },
            { field: 'FROM_DAT', header: 'From', type: 'INPUT', width: 100 },
            { field: 'TO_DAT', header: 'To', type: 'INPUT', width: 100 },
            { field: 'ACTVT', header: 'Activity', type: 'OUTPUT', width: 80 },
          ],
          rows: [
            { ROLE: 'FULL_ACCESS', FROM_DAT: '2024.01.01', TO_DAT: '9999.12.31', ACTVT: '*' },
          ],
          toolbar: [
            { code: 'NEW', text: 'New', icon: '+' },
            { code: 'DELETE', text: 'Delete', icon: '🗑' },
          ],
        },
      ],
      buttons: [
        { code: 'SAVE', text: 'Save', type: 'EMPHASIZED' },
        { code: 'BACK', text: 'Back', type: 'DEFAULT' },
        { code: 'EXIT', text: 'Exit', type: 'DEFAULT' },
      ],
    },
    messages: [{ type: 'S', text: 'User maintenance - enter user name', id: 'msg1' }],
  },
}

const DEMO_GROUPS: Record<string, string> = { ME21N: 'Purchasing', ME22N: 'Purchasing', VA01: 'Sales', MM01: 'Material', SU01: 'Administration' }

export class MockWebSocketService {
  private screens = new Map<string, ScreenModel>() // je Transaktion, für mehrere Tabs
  private requestId = 0
  private pendingRequests = new Map<string, PendingRequest>()
  private eventHandlers = new Map<string, Set<EventHandler<any>>>()
  private errorHandlers = new Set<ErrorHandler>()

  constructor(_url: string, _tenant?: string) {}

  connect(): Promise<void> {
    return new Promise((resolve) => {
      setTimeout(() => {
        // Simulate auth.login response if we have a token request pending
        this.processPendingAuth()
        resolve()
      }, 100)
    })
  }

  private processPendingAuth() {
    // Check if there's a pending auth.login request
    for (const [id] of this.pendingRequests) {
      if (id.startsWith('auth.login')) {
        this.respondAuthLogin(id)
        break
      }
    }
  }

  private respondAuthLogin(reqId: string) {
    const req = this.pendingRequests.get(reqId)
    if (req) {
      this.pendingRequests.delete(reqId)
      clearTimeout(req.timeout)
      req.resolve({
        token: DEMO_SESSION.token,
        session_id: DEMO_SESSION.session_id,
        user_id: DEMO_SESSION.user_id,
        tenant_id: DEMO_SESSION.tenant_id,
        expires_at: DEMO_SESSION.expires_at,
      } as any)
    }
  }

  disconnect() {
    // No-op for mock
  }

  request<Op extends OperationKey>(op: Op, _payload: RequestPayload<Op>): Promise<ResponsePayload<Op>> {
    const id = `${op}-${++this.requestId}`
    return new Promise((resolve, reject) => {
      const timeout = setTimeout(() => {
        this.pendingRequests.delete(id)
        reject(new UiError('errTimeout'))
      }, 5000)

      this.pendingRequests.set(id, { resolve: resolve as (value: unknown) => void, reject, timeout })

      // Process request asynchronously
      setTimeout(() => this.handleRequest(op, id, _payload), 50)
    })
  }

  private handleRequest(op: string, id: string, _payload: any) {
    const req = this.pendingRequests.get(id)
    if (!req) return

    try {
      let response: any

      switch (op) {
        case 'auth.login': {
          response = {
            token: DEMO_SESSION.token,
            session_id: DEMO_SESSION.session_id,
            user_id: DEMO_SESSION.user_id,
            tenant_id: DEMO_SESSION.tenant_id,
            expires_at: DEMO_SESSION.expires_at,
          }
          break
        }

        case 'auth.logout': {
          response = { success: true }
          break
        }

        case 'session.resume': {
          response = {
            token: DEMO_SESSION.token,
            session_id: DEMO_SESSION.session_id,
            user_id: DEMO_SESSION.user_id,
            tenant_id: DEMO_SESSION.tenant_id,
            expires_at: DEMO_SESSION.expires_at,
          }
          break
        }

        case 'txn.start': {
          const code = String(_payload?.action_code ?? '')
          if (!Object.hasOwn(DEMO_SCREENS, code)) {
            throw new UiError('errDemoCode', { code, codes: Object.keys(DEMO_SCREENS).join(', ') })
          }
          const txnId = `txn-${Date.now()}-${this.requestId}`
          const screen = toScreenModel(DEMO_SCREENS[code])
          this.screens.set(txnId, screen)
          response = { txn_id: txnId, screen: localize(screen) }
          break
        }

        case 'txn.catalog': {
          response = {
            familiar: true,
            items: Object.entries(DEMO_SCREENS).map(([code, demo]) => ({ code, alias: '', title: say(demo.screen.title), group: say(DEMO_GROUPS[code]) })),
          }
          break
        }

        case 'screen.render': {
          const last = this.screens.get(_payload?.txn_id)
          if (!last) throw new UiError('errNoTransaction')
          response = localize(last)
          break
        }

        case 'screen.input': {
          // Antwortform wie der Server (ScreenInputResponse): immer mit screen
          const { txn_id: txnId, ok_code: okCode, field_values: values, table_control_data: tables } = _payload as ScreenInputRequest
          const last = this.screens.get(txnId)
          if (!last) throw new UiError('errNoTransaction')
          const text = okCode === 'SAVE' ? 'Document saved successfully' : 'Action processed'
          const screen: ScreenModel = {
            ...last,
            fields: last.fields.map((f) => ({ ...f, value: (values[f.name] ?? f.value) as string })),
            table_controls: last.table_controls.map((t) => ({ ...t, rows: tables?.[t.name] ?? t.rows })),
            messages: [{ type: 'S', text, id: 'proc-msg' }],
          }
          this.screens.set(txnId, screen)
          response = { screen: localize(screen) }
          if (['BACK', 'EXIT', 'CANCEL', '/N', '/NEX'].includes(okCode)) response.navigate = { action: 'back' }
          break
        }

        case 'valuehelp.query': {
          response = { values: [] }
          break
        }

        case 'list.render': {
          response = {
            list_id: _payload?.list_id || 'default',
            columns: [],
            rows: [],
            total: 0,
          }
          break
        }

        case 'list.action': {
          response = { success: true, rows: [] }
          break
        }

        case 'msg.show': {
          response = { success: true }
          break
        }

        case 'admin.create_user': {
          response = { id: 'new-user-' + Date.now() }
          break
        }

        case 'admin.lock_user': {
          response = { success: true }
          break
        }

        default: {
          response = { success: true }
          break
        }
      }

      this.pendingRequests.delete(id)
      clearTimeout(req.timeout)
      req.resolve(response as any)
    } catch (error) {
      this.pendingRequests.delete(id)
      clearTimeout(req.timeout)
      req.reject(error instanceof Error ? error : new Error(String(error)))
    }
  }

  notify<Op extends OperationKey>(_op: Op, _payload: RequestPayload<Op>): boolean {
    return true
  }

  onEvent<Op extends OperationKey>(event: Op, handler: EventHandler<Op>): () => void {
    if (!this.eventHandlers.has(event)) {
      this.eventHandlers.set(event, new Set())
    }
    this.eventHandlers.get(event)!.add(handler)
    return () => {
      this.eventHandlers.get(event)?.delete(handler)
    }
  }

  onConnect(_handler: () => void): () => void {
    return () => {} // Der Mock verliert seine Verbindung nie.
  }

  onError(handler: ErrorHandler): () => void {
    this.errorHandlers.add(handler)
    return () => {
      this.errorHandlers.delete(handler)
    }
  }
}

// Singleton instance
let mockInstance: MockWebSocketService | null = null

export function getMockWebSocketService(url?: string, tenant?: string): MockWebSocketService {
  // Wie in websocket.ts: nur die URL ist Pflicht (Tenant wird nicht verwendet).
  if (!mockInstance && url) {
    mockInstance = new MockWebSocketService(url, tenant)
  }
  if (!mockInstance) {
    throw new UiError('errNotConnected')
  }
  return mockInstance
}

export function resetMockWebSocketService() {
  if (mockInstance) {
    mockInstance.disconnect()
    mockInstance = null
  }
}