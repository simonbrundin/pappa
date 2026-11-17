import { describe, expect, test } from 'bun:test'
import {
  canEditRelation,
  findEditor,
  sameName,
} from '../../shared/utils/relations'
import type { RelationEditor } from '../../shared/types/people'

const ANNA = { name: 'Anna', role: 'editor' as const }
const BO = { name: 'Bo', role: 'lead' as const }
const CECILIA = { name: 'Cecilia', role: 'editor' as const }

describe('sameName', () => {
  test('jämför case- och whitespace-okänsligt', () => {
    expect(sameName('Anna', ' anna ')).toBe(true)
    expect(sameName('Anna', 'Bo')).toBe(false)
  })

  test('tomma värden är inte samma', () => {
    expect(sameName(null, 'Anna')).toBe(false)
    expect(sameName(undefined, undefined)).toBe(false)
  })
})

describe('canEditRelation', () => {
  test('relation utan ägare är gemensam - alla får ändra', () => {
    expect(canEditRelation({ owner_name: null }, ANNA).allowed).toBe(true)
    expect(canEditRelation({ owner_name: null }, null).allowed).toBe(true)
  })

  test('ägaren får ändra sin egen relation', () => {
    expect(canEditRelation({ owner_name: 'Anna' }, ANNA).allowed).toBe(true)
  })

  test('annan redigerare får INTE ändra - och får veta varför', () => {
    const result = canEditRelation({ owner_name: 'Anna' }, CECILIA)
    expect(result.allowed).toBe(false)
    expect(result.reason).toContain('Anna')
  })

  test('chef får ändra alla relationer', () => {
    expect(canEditRelation({ owner_name: 'Anna' }, BO).allowed).toBe(true)
  })

  test('ingen vald identitet (CLI) får skriva', () => {
    expect(canEditRelation({ owner_name: 'Anna' }, null).allowed).toBe(true)
  })

  test('namn jämförs case-okänsligt', () => {
    expect(canEditRelation({ owner_name: 'anna' }, ANNA).allowed).toBe(true)
  })
})

describe('findEditor', () => {
  const editors: RelationEditor[] = [
    { id: '1', name: 'Anna', role: 'editor', active: true },
    { id: '2', name: 'Bo', role: 'lead', active: false },
  ]

  test('hittar redigeraren på namnet', () => {
    expect(findEditor(editors, 'Anna')?.id).toBe('1')
    expect(findEditor(editors, ' anna ')?.id).toBe('1')
  })

  test('okänt namn ger undefined', () => {
    expect(findEditor(editors, 'Cecilia')).toBeUndefined()
    expect(findEditor(editors, null)).toBeUndefined()
  })
})
