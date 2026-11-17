import { describe, expect, test } from 'bun:test'
import {
  MAX_STRENGTH,
  MIN_STRENGTH,
  hasRelation,
  isValidStrength,
  normalizeRelationPair,
  otherPersonId,
  strengthBand,
  strengthLabel,
} from '../../shared/utils/relations'

const A = '11111111-1111-4111-8111-111111111111'
const B = '22222222-2222-4222-8222-222222222222'

describe('normalizeRelationPair', () => {
  test('ordnar paret så att den lägsta uuid:en kommer först', () => {
    expect(normalizeRelationPair(A, B)).toEqual([A, B])
    expect(normalizeRelationPair(B, A)).toEqual([A, B])
  })

  test('är symmetrisk - båda hållen ger samma par', () => {
    expect(normalizeRelationPair(B, A)).toEqual(normalizeRelationPair(A, B))
  })
})

describe('isValidStrength', () => {
  test('accepterar heltal 1-10', () => {
    expect(isValidStrength(MIN_STRENGTH)).toBe(true)
    expect(isValidStrength(MAX_STRENGTH)).toBe(true)
    expect(isValidStrength(5)).toBe(true)
  })

  test('avvisar värden utanför 1-10', () => {
    expect(isValidStrength(0)).toBe(false)
    expect(isValidStrength(11)).toBe(false)
    expect(isValidStrength(-1)).toBe(false)
  })

  test('avvisar icke-heltal och annat', () => {
    expect(isValidStrength(5.5)).toBe(false)
    expect(isValidStrength('5')).toBe(false)
    expect(isValidStrength(null)).toBe(false)
    expect(isValidStrength(undefined)).toBe(false)
  })
})

describe('strengthBand', () => {
  test('delas i svagt, medel och starkt', () => {
    expect(strengthBand(1)).toBe('svagt')
    expect(strengthBand(3)).toBe('svagt')
    expect(strengthBand(4)).toBe('medel')
    expect(strengthBand(6)).toBe('medel')
    expect(strengthBand(7)).toBe('starkt')
    expect(strengthBand(10)).toBe('starkt')
  })

  test('styrkan visas som "n/10 - band"', () => {
    expect(strengthLabel(7)).toBe('7/10 - starkt')
  })
})

describe('hasRelation', () => {
  const relations = [{ person_id: A, related_person_id: B }]

  test('hittar relationen oavsett åt vilket håll den sökts', () => {
    expect(hasRelation(relations, A, B)).toBe(true)
    expect(hasRelation(relations, B, A)).toBe(true)
  })

  test('hittar inte en relation som inte finns', () => {
    expect(hasRelation(relations, A, '33333333-3333-4333-8333-333333333333')).toBe(false)
  })
})

describe('otherPersonId', () => {
  test('ger den andra personen i paret', () => {
    const relation = { person_id: A, related_person_id: B }
    expect(otherPersonId(relation, A)).toBe(B)
    expect(otherPersonId(relation, B)).toBe(A)
  })
})
