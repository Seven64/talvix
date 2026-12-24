// Shared types generated from server/proto/messages.json
// This file should be regenerated when the protocol changes

// Envelope types
export type MessageType = 'request' | 'response' | 'event' | 'error'
export type Channel = 'dialog' | 'batch' | 'spool' | 'message' | 'admin'

export interface Envelope<T = unknown> {
  id: string
  type: MessageType
  channel: Channel
  op: string
  payload?: T
  tenant: string
  ts: string
}

export interface ErrorPayload {
  code: string
  message: string
  severity: 'error' | 'warning' | 'info'
  details?: Record<string, unknown>
}

// Auth types
export interface AuthLoginRequest {
  tenant: string
  username: string
  password: string
  mfa_code?: string
}

export interface AuthLoginResponse {
  token: string
  session_id: string
  user_id: string
  tenant_id: string
  expires_at: string
  mfa_required?: boolean
  challenge?: string
}

// Transaction types
export interface TxnStartRequest {
  action_code: string
  params?: Record<string, unknown>
}

export interface TxnStartResponse {
  txn_id: string
  screen: ScreenModel
}

// Screen types
export type FieldType = 
  | 'CHAR' | 'NUMC' | 'DEC' | 'CURR' | 'QUAN' | 'DATS' | 'TIMS' | 'CLNT' | 'LANG' 
  | 'CUKY' | 'UNIT' | 'RAW' | 'LCHR' | 'INT1' | 'INT2' | 'INT4' | 'INT8' 
  | 'FLTP' | 'DF16_DEC' | 'DF34_DEC' | 'DF34_RAW' | 'PREC' | 'ACCP' 
  | 'STRING' | 'XSTRING' | 'GEOM_EWKB' | 'JSON' | 'UUID' | 'SELECT'

export interface ValueOption {
  value: string
  text: string
}

export interface ScreenField {
  name: string
  label: string
  type: FieldType
  length?: number
  decimals?: number
  required?: boolean
  readonly?: boolean
  value?: string | number | boolean | null
  secret?: boolean // Eingabe verdeckt, der Server liefert den Wert nie zurück
  value_help?: string // Name der Wertehilfe für valuehelp.query
  options?: ValueOption[]
}

export interface TableColumn {
  field: string
  header: string
  type: string
  width?: number
  align?: 'left' | 'center' | 'right'
  sortable?: boolean
  filterable?: boolean
  summable?: boolean
  editable?: boolean
  length?: number
  decimals?: number // höchste Zahl der Nachkommastellen
  value_help?: string
  options?: ValueOption[]
}

export interface TableControl {
  name: string
  title?: string
  columns: TableColumn[]
  rows: unknown[][]
  selection_mode?: 'none' | 'single' | 'multiple'
  toolbar?: string[]
  editable?: boolean // Zeilen hinzufügen/entfernen erlaubt
  pickable?: boolean // Doppelklick sendet PICK
  fixed_rows?: boolean // nur Zellen bearbeiten, Zeilen bleiben
}

export interface GuiFunction {
  code: string
  text: string
  icon: string
  enabled: boolean
  type?: 'normal' | 'critical' | 'recommended'
}

export interface GuiStatus {
  functions: GuiFunction[]
  title?: string
}

export type MessageTypeEnum = 'E' | 'W' | 'I' | 'S' | 'A' | 'X'

export interface Message {
  type: MessageTypeEnum
  text: string
  id?: string
  number?: string
  v1?: string
  v2?: string
  v3?: string
  v4?: string
  field?: string
}

export interface ScreenModel {
  screen_id: string
  title: string
  fields: ScreenField[]
  table_controls: TableControl[]
  gui_status: GuiStatus
  messages: Message[]
}

export interface ScreenInputRequest {
  txn_id: string
  ok_code: string
  field_values: Record<string, unknown>
  table_control_data?: Record<string, unknown[][]> // Zeilen in Spaltenreihenfolge
  pick?: TablePick
}

// Zeilenindex in der Reihenfolge, die der Server geliefert hat
export interface TablePick {
  table: string
  row: number
}

export interface ValueHelpRequest {
  txn_id: string
  name: string
  query: string
}

export interface ValueHelpResponse {
  values: ValueOption[]
}

export interface NavigateAction {
  action: 'stay' | 'back' | 'forward' | 'close' | 'new_txn'
  target?: string
}

export interface ScreenInputResponse {
  screen: ScreenModel
  navigate?: NavigateAction
}

export interface ScreenDeltaEvent {
  txn_id: string
  field_updates: Record<string, unknown>
  messages?: Message[]
}

// List types
export interface ListRenderRequest {
  list_id: string
  layout: string
  variant?: string
  filters?: Record<string, unknown>
  sort?: Array<{ field: string; direction: 'asc' | 'desc' }>
  page?: number
  page_size?: number
}

export interface ListRenderResponse {
  columns: TableColumn[]
  rows: unknown[][]
  total_count: number
  layout: string
  sums?: Record<string, unknown>
}

export interface ListActionRequest {
  list_id: string
  action: 'sort' | 'filter' | 'sum' | 'export' | 'layout_save' | 'layout_load'
  params?: Record<string, unknown>
}

// Event types
export interface MsgShowEvent {
  message: Message
}

export interface SessionResumeRequest {
  session_id: string
}

export interface SessionResumeResponse {
  txn_id: string
  screen: ScreenModel
}

// Admin types
export interface AdminCreateUserRequest {
  username: string
  password: string
  roles: string[]
}

export interface AdminCreateUserResponse {
  id: string
}

export interface AdminLockUserRequest {
  user_id: string
}

// Operation mappings
export interface Operations {
  'auth.login': { request: AuthLoginRequest; response: AuthLoginResponse; channel: 'dialog' }
  'session.language': { request: { language: 'de' | 'en' }; response: { language: string }; channel: 'dialog' }
  'auth.logout': { request: Record<string, never>; response: Record<string, never>; channel: 'dialog' }
  'session.resume': { request: SessionResumeRequest; response: SessionResumeResponse; channel: 'dialog' }
  'txn.start': { request: TxnStartRequest; response: TxnStartResponse; channel: 'dialog' }
  'txn.end': { request: { txn_id: string }; response: Record<string, never>; channel: 'dialog' }
  'screen.render': { request: { txn_id: string }; response: ScreenModel; channel: 'dialog' }
  'screen.input': { request: ScreenInputRequest; response: ScreenInputResponse; channel: 'dialog' }
  'screen.delta': { request: Record<string, never>; event: ScreenDeltaEvent; channel: 'dialog' }
  'valuehelp.query': { request: ValueHelpRequest; response: ValueHelpResponse; channel: 'dialog' }
  'list.render': { request: ListRenderRequest; response: ListRenderResponse; channel: 'dialog' }
  'list.action': { request: ListActionRequest; response: Record<string, never>; channel: 'dialog' }
  'msg.show': { event: MsgShowEvent; channel: 'dialog' }
  'admin.create_user': { request: AdminCreateUserRequest; response: AdminCreateUserResponse; channel: 'admin' }
  'admin.lock_user': { request: AdminLockUserRequest; response: Record<string, never>; channel: 'admin' }
}

// Operation channel map - used as runtime value for channel lookup
export const OperationChannels: Record<keyof Operations, Channel> = {
  'auth.login': 'dialog',
  'session.language': 'dialog',
  'auth.logout': 'dialog',
  'session.resume': 'dialog',
  'txn.start': 'dialog',
  'txn.end': 'dialog',
  'screen.render': 'dialog',
  'screen.input': 'dialog',
  'screen.delta': 'dialog',
  'valuehelp.query': 'dialog',
  'list.render': 'dialog',
  'list.action': 'dialog',
  'msg.show': 'dialog',
  'admin.create_user': 'admin',
  'admin.lock_user': 'admin',
}