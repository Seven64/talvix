// Transaction store tests
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { useTransactionStore } from './transactionStore'

// Mock WebSocket service
vi.mock('@/services/websocket', () => ({
  getWebSocketService: vi.fn(() => ({
    request: vi.fn().mockResolvedValue({
      txn_id: 'test-txn-123',
      screen: {
        screen_id: 'TEST_0100',
        title: 'Test Screen',
        fields: [
          { name: 'field1', label: 'Field 1', type: 'CHAR', value: 'test', length: 10 },
          { name: 'field2', label: 'Field 2', type: 'NUMC', value: 123, length: 5 },
        ],
        table_controls: [],
        gui_status: { functions: [], title: 'Test' },
        messages: [],
      },
    }),
  })),
}))

describe('transactionStore', () => {
  beforeEach(() => {
    // Reset store state before each test
    useTransactionStore.setState({
      txnId: null,
      actionCode: null,
      screen: null,
      fieldValues: {},
      tableControlData: {},
      messages: [],
      isLoading: false,
      error: null,
    })
  })

  it('should have correct initial state', () => {
    const state = useTransactionStore.getState()
    expect(state.txnId).toBeNull()
    expect(state.actionCode).toBeNull()
    expect(state.screen).toBeNull()
    expect(state.fieldValues).toEqual({})
    expect(state.tableControlData).toEqual({})
    expect(state.messages).toEqual([])
    expect(state.isLoading).toBe(false)
    expect(state.error).toBeNull()
  })

  it('should have all required actions', () => {
    const state = useTransactionStore.getState()
    expect(typeof state.startTransaction).toBe('function')
    expect(typeof state.sendInput).toBe('function')
    expect(typeof state.applyScreenDelta).toBe('function')
    expect(typeof state.setScreen).toBe('function')
    expect(typeof state.navigate).toBe('function')
    expect(typeof state.clearTransaction).toBe('function')
    expect(typeof state.setError).toBe('function')
  })

  it('should clear transaction when clearTransaction is called', () => {
    useTransactionStore.setState({
      txnId: 'test-txn',
      actionCode: 'TEST',
      screen: { screen_id: 'TEST', title: 'Test', fields: [], table_controls: [], gui_status: { functions: [] }, messages: [] },
      fieldValues: { field1: 'value' },
      tableControlData: { table1: [] },
      messages: [{ type: 'I', text: 'Test message' }],
      error: 'Test error',
    })

    useTransactionStore.getState().clearTransaction()

    const state = useTransactionStore.getState()
    expect(state.txnId).toBeNull()
    expect(state.actionCode).toBeNull()
    expect(state.screen).toBeNull()
    expect(state.fieldValues).toEqual({})
    expect(state.tableControlData).toEqual({})
    expect(state.messages).toEqual([])
    expect(state.error).toBeNull()
  })

  it('should set error when setError is called', () => {
    useTransactionStore.getState().setError('Test error')
    expect(useTransactionStore.getState().error).toBe('Test error')
  })

  it('should store typed field values via setFieldValue (input regression)', () => {
    useTransactionStore.getState().setFieldValue('LIFNR', '0000100001')
    expect(useTransactionStore.getState().fieldValues.LIFNR).toBe('0000100001')
    useTransactionStore.getState().setFieldValue('MENGE', 5)
    expect(useTransactionStore.getState().fieldValues.MENGE).toBe(5)
  })

  it('should append local messages via showMessage', () => {
    useTransactionStore.getState().showMessage('Hinweis vom System')
    useTransactionStore.getState().showMessage('Fehler im Feld', 'E')
    const msgs = useTransactionStore.getState().messages
    expect(msgs).toHaveLength(2)
    expect(msgs[0]).toMatchObject({ type: 'I', text: 'Hinweis vom System' })
    expect(msgs[1]).toMatchObject({ type: 'E', text: 'Fehler im Feld' })
  })

  it('should apply screen delta', () => {
    useTransactionStore.setState({
      fieldValues: { field1: 'old' },
      screen: {
        screen_id: 'TEST',
        title: 'Test',
        fields: [
          { name: 'field1', label: 'Field 1', type: 'CHAR', value: 'old', length: 10 },
        ],
        table_controls: [],
        gui_status: { functions: [] },
        messages: [],
      },
    })

    useTransactionStore.getState().applyScreenDelta({ field1: 'new' })

    const state = useTransactionStore.getState()
    expect(state.fieldValues.field1).toBe('new')
    expect(state.screen?.fields[0].value).toBe('new')
  })
})