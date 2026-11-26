import { describe, expect, test } from 'bun:test'
import {
  MAX_BULK_SELECTION,
  isRealIsoDate,
  parseBulkSelection,
} from '../../shared/utils/potential'

const ID_A = '11111111-1111-4111-8111-111111111111'
const ID_B = '22222222-2222-4222-8222-222222222222'

describe('parseBulkSelection', () => {
  test('tar emot en lista med giltiga id', () => {
    const { ids, error } = parseBulkSelection([ID_A, ID_B])
    expect(error).toBeNull()
    expect(ids).toEqual([ID_A, ID_B])
  })

  test('dubbletter tas bort', () => {
    const { ids, error } = parseBulkSelection([ID_A, ID_A, ID_B])
    expect(error).toBeNull()
    expect(ids).toEqual([ID_A, ID_B])
  })

  test('tom lista är ett fel', () => {
    const { ids, error } = parseBulkSelection([])
    expect(ids).toEqual([])
    expect(error).toContain('Inga personer valda')
  })

  test('vad som helst annat än en lista är ett fel', () => {
    expect(parseBulkSelection('ID_A').error).toContain('lista')
    expect(parseBulkSelection(null).error).toContain('lista')
  })

  test('ogiltiga id avvisas', () => {
    expect(parseBulkSelection([ID_A, 'inte-ett-id']).error).toContain('uuid')
    expect(parseBulkSelection([ID_A, 123]).error).toContain('uuid')
  })

  test('listan får inte vara hur lång som helst', () => {
    const many = Array.from({ length: MAX_BULK_SELECTION + 1 }, () => ID_A)
    expect(parseBulkSelection(many).error).toContain('Max')
  })
})

describe('isRealIsoDate', () => {
  test('accepterar ett verkligt datum', () => {
    expect(isRealIsoDate('2026-03-01')).toBe(true)
  })

  test('avvisar omöjliga datum', () => {
    expect(isRealIsoDate('2026-02-30')).toBe(false)
  })

  test('avvisar trasiga format', () => {
    expect(isRealIsoDate('2026-3-1')).toBe(false)
    expect(isRealIsoDate('')).toBe(false)
  })
})
