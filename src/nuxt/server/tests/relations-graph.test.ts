import { describe, expect, test } from 'bun:test'
import {
  buildRelationIndex,
  findMutualConnections,
  knownBy,
  otherPersonId,
  sharedContacts,
} from '../../shared/utils/relations'
import type { PersonRelation } from '../../shared/types/people'

/**
 * Bygger en relation som den lagras: canonicaliserad med lägsta uuid:en
 * först, och samma rad ligger i båda personernas listor.
 */
function relation(a: string, b: string, strength: number): PersonRelation {
  const [person_id, related_person_id] = a <= b ? [a, b] : [b, a]
  return {
    person_id,
    related_person_id,
    related_full_name: '',
    related_organization: null,
    related_title: null,
    strength,
    relation_type: null,
    note: null,
    owner_name: null,
    updated_by: null,
    updated_at: null,
  }
}

const A = 'aaaaaaaa-0000-4000-8000-000000000001'
const B = 'bbbbbbbb-0000-4000-8000-000000000002'
const C = 'cccccccc-0000-4000-8000-000000000003'
const Y = 'yyyyyyyy-0000-4000-8000-000000000004'
const Z = 'zzzzzzzz-0000-4000-8000-000000000005'

/**
 * A känner Z och Y. B känner Z. C känner Z och Y. Dessutom känner A och B
 * varandra direkt - den relationen ska inte räknas som en gemensam väg.
 */
function setup() {
  const aZ = relation(A, Z, 5)
  const aY = relation(A, Y, 3)
  const bZ = relation(B, Z, 4)
  const cZ = relation(C, Z, 2)
  const cY = relation(C, Y, 9)
  const aB = relation(A, B, 6)

  const people = [
    { id: A, full_name: 'Alfa', organization: 'Bolaget AB', relations: [aZ, aY, aB] },
    { id: B, full_name: 'Beta', organization: 'Bolaget AB', relations: [bZ, aB] },
    { id: C, full_name: 'Gamma', organization: 'Annat AB', relations: [cZ, cY] },
    { id: Y, full_name: 'Ypsilon', organization: null, relations: [aY, cY] },
    { id: Z, full_name: 'Zeta', organization: 'Bolaget AB', relations: [aZ, bZ, cZ] },
  ]
  return { people, index: buildRelationIndex(people) }
}

describe('buildRelationIndex', () => {
  test('indexerar relationerna åt båda hållen', () => {
    const { people, index } = setup()
    expect(index.get(A)?.has(Z)).toBe(true)
    expect(index.get(Z)?.has(A)).toBe(true)
    expect(index.get(A)?.has(B)).toBe(true)
    expect(index.get(B)?.has(A)).toBe(true)
  })

  test('en person utan relationer finns med i indexet', () => {
    const people = [{ id: A, full_name: 'Alfa', relations: [] }]
    const index = buildRelationIndex(people)
    expect(index.get(A)?.size).toBe(0)
  })
})

describe('otherPersonId', () => {
  test('ger den andra personen i paret', () => {
    const rel = relation(A, B, 5)
    expect(otherPersonId(rel, A)).toBe(B)
    expect(otherPersonId(rel, B)).toBe(A)
  })
})

describe('sharedContacts', () => {
  test('hittar kontakter som båda känner', () => {
    const { people, index } = setup()
    const shared = sharedContacts(A, C, people, index)
    expect(shared.map(s => s.person_id).sort()).toEqual([Y, Z].sort())
  })

  test('en direkt relation är inte en gemensam väg', () => {
    const { people, index } = setup()
    // A och B känner varandra direkt - det är inte en väg via Z.
    const shared = sharedContacts(A, B, people, index)
    expect(shared.map(s => s.person_id)).not.toContain(B)
    expect(shared.map(s => s.person_id)).not.toContain(A)
  })

  test('styrkan från båda sidor följer med', () => {
    const { people, index } = setup()
    const shared = sharedContacts(A, C, people, index)
    const zeta = shared.find(s => s.person_id === Z)
    expect(zeta?.strength).toBe(5)
    expect(zeta?.other_strength).toBe(2)
  })

  test('två personer utan gemensam kontakt ger tom lista', () => {
    const people = [
      { id: A, full_name: 'Alfa', relations: [] },
      { id: B, full_name: 'Beta', relations: [] },
    ]
    const index = buildRelationIndex(people)
    expect(sharedContacts(A, B, people, index)).toEqual([])
  })
})

describe('findMutualConnections', () => {
  test('hittar kandidater som kan nås via en gemensam kontakt', () => {
    const { people, index } = setup()
    const found = findMutualConnections(A, people, index)
    expect(found.map(f => f.person_id)).toContain(B)
    expect(found.map(f => f.person_id)).toContain(C)
  })

  test('sorterar flest gemensamma kontakter först', () => {
    const { people, index } = setup()
    const found = findMutualConnections(A, people, index)
    // C delar både Y och Z med A, B delar bara Z.
    expect(found[0]?.person_id).toBe(C)
    expect(found[0]?.shared.length).toBe(2)
    expect(found.find(f => f.person_id === B)?.shared.length).toBe(1)
  })

  test('utelämnar målet själv', () => {
    const { people, index } = setup()
    const found = findMutualConnections(A, people, index)
    expect(found.map(f => f.person_id)).not.toContain(A)
  })

  test('minShared filtrerar bort svaga vägar', () => {
    const { people, index } = setup()
    const found = findMutualConnections(A, people, index, { minShared: 2 })
    expect(found.map(f => f.person_id)).toEqual([C])
  })

  test('vägens styrka är den svagaste länken i bästa vägen', () => {
    const { people, index } = setup()
    const found = findMutualConnections(A, people, index)
    const c = found.find(f => f.person_id === C)
    // Via Z: A(5) och C(2) - flaskhalsen är 2. Via Y: A(3) och C(9) - 3.
    // Bästa vägen är den som går via Y, alltså 3.
    expect(c?.best_strength).toBe(3)
    expect(c?.shared.map(s => Math.min(s.strength, s.other_strength))).toEqual([2, 3])
  })
})

describe('knownBy', () => {
  test('listar kandidater som också känner personen', () => {
    const { people, index } = setup()
    const names = knownBy(Z, people, index).map(p => p.full_name).sort()
    expect(names).toEqual(['Alfa', 'Beta', 'Gamma'])
  })

  test('personen själv ingår inte', () => {
    const { people, index } = setup()
    expect(knownBy(Z, people, index).map(p => p.id)).not.toContain(Z)
  })
})
