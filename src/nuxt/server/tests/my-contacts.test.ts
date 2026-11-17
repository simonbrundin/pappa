import { describe, expect, test } from 'bun:test'
import {
  buildRelationIndex,
  findMyPaths,
  permissionForOwner,
} from '../../shared/utils/relations'
import type { MyContact, PersonRelation } from '../../shared/types/people'

const A = '11111111-1111-4111-8111-111111111111'
const B = '22222222-2222-4222-8222-222222222222'
const C = '33333333-3333-4333-8333-333333333333'

function relation(person: string, related: string, strength: number): PersonRelation {
  const [person_id, related_person_id] =
    person < related ? [person, related] : [related, person]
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

function contact(overrides: Partial<MyContact> & { id: string; name: string }): MyContact {
  return {
    person_id: null,
    organization: null,
    title: null,
    strength: 5,
    relation_type: null,
    note: null,
    owner_name: 'Michael Brundin',
    updated_by: null,
    updated_at: null,
    links: [],
    ...overrides,
  }
}

const names = new Map([
  [A, 'Kandidat A'],
  [B, 'Kandidat B'],
  [C, 'Kandidat C'],
])

describe('findMyPaths', () => {
  test('kontakt utanför registret som känner kandidaten ger en väg', () => {
    const paths = findMyPaths(
      [contact({ id: 'k1', name: 'Anna', strength: 7, links: [
        { id: 'l1', person_id: A, person_full_name: 'Kandidat A', person_organization: null, strength: 4, note: null },
      ] })],
      A,
      buildRelationIndex([]),
      names,
    )
    expect(paths).toHaveLength(1)
    expect(paths[0]?.kind).toBe('kontakt')
    // Den svagaste länken vinner: 7 hos mig, 4 hos kontakten.
    expect(paths[0]?.strength).toBe(4)
    expect(paths[0]?.steps).toEqual(['Anna', 'Kandidat A'])
  })

  test('kontakt som själv är kandidaten ger en direkt väg', () => {
    const paths = findMyPaths(
      [contact({ id: 'k1', name: 'Kandidat A', person_id: A, strength: 9 })],
      A,
      buildRelationIndex([]),
      names,
    )
    expect(paths).toHaveLength(1)
    expect(paths[0]?.kind).toBe('direkt')
    expect(paths[0]?.strength).toBe(9)
    expect(paths[0]?.steps).toEqual(['Kandidat A'])
  })

  test('kontakt som är kandidat når en annan kandidat via kandidatrelationen', () => {
    const index = buildRelationIndex([
      {
        id: A,
        full_name: 'Kandidat A',
        relations: [relation(A, B, 6)],
      },
    ])
    const paths = findMyPaths(
      [contact({ id: 'k1', name: 'Kandidat A', person_id: A, strength: 8 })],
      B,
      index,
      names,
    )
    expect(paths).toHaveLength(1)
    expect(paths[0]?.kind).toBe('kandidat')
    expect(paths[0]?.strength).toBe(6)
  })

  test('ingen väg när kontakten inte känner kandidaten', () => {
    const paths = findMyPaths(
      [contact({ id: 'k1', name: 'Anna', strength: 7 })],
      A,
      buildRelationIndex([]),
      names,
    )
    expect(paths).toHaveLength(0)
  })

  test('vägar sorteras efter styrka - den starkaste först', () => {
    const paths = findMyPaths(
      [
        contact({ id: 'k1', name: 'Svag', strength: 2, links: [
          { id: 'l1', person_id: A, person_full_name: 'Kandidat A', person_organization: null, strength: 2, note: null },
        ] }),
        contact({ id: 'k2', name: 'Stark', strength: 10, links: [
          { id: 'l2', person_id: A, person_full_name: 'Kandidat A', person_organization: null, strength: 9, note: null },
        ] }),
      ],
      A,
      buildRelationIndex([]),
      names,
    )
    expect(paths.map(p => p.contact_name)).toEqual(['Stark', 'Svag'])
  })
})

describe('permissionForOwner', () => {
  test('ägaren får ändra', () => {
    expect(permissionForOwner('Anna', { name: 'Anna', role: 'editor' }).allowed).toBe(true)
  })

  test('chef får ändra allt', () => {
    expect(permissionForOwner('Anna', { name: 'Bo', role: 'lead' }).allowed).toBe(true)
  })

  test('annan får inte - och får veta varför', () => {
    const result = permissionForOwner('Anna', { name: 'Cecilia', role: 'editor' })
    expect(result.allowed).toBe(false)
    expect(result.reason).toContain('Anna')
  })

  test('utan ägare är allt tillåtet', () => {
    expect(permissionForOwner(null, { name: 'Cecilia', role: 'editor' }).allowed).toBe(true)
  })
})
