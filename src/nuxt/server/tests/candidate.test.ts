import { describe, expect, test } from 'bun:test'
import {
  cleanCandidateInput,
  cleanCompetences,
  cleanLinkedinSlug,
  splitName,
} from '../../shared/utils/candidate'

describe('cleanCandidateInput', () => {
  test('kräver förnamn och efternamn', () => {
    const result = cleanCandidateInput({ given_name: '  ', family_name: '  ' })
    expect(result.ok).toBe(false)
    if (!result.ok) {
      expect(result.errors[0]).toContain('Förnamnet')
      expect(result.errors[1]).toContain('Efternamnet')
    }
  })

  test('kräver efternamn när bara förnamnet finns', () => {
    const result = cleanCandidateInput({ given_name: 'Anna' })
    expect(result.ok).toBe(false)
    if (!result.ok) expect(result.errors[0]).toContain('Efternamnet')
  })

  test('tar bort extra blanksteg i namnen', () => {
    const result = cleanCandidateInput({ given_name: '  Anna ', family_name: ' Lind  ' })
    expect(result.ok).toBe(true)
    if (result.ok) {
      expect(result.value.given_name).toBe('Anna')
      expect(result.value.family_name).toBe('Lind')
      expect(result.value.full_name).toBe('Anna Lind')
    }
  })

  test('ett helt namn splittas i för- och efternamn', () => {
    const result = cleanCandidateInput({ full_name: 'Anna Lind' })
    expect(result.ok).toBe(true)
    if (result.ok) {
      expect(result.value.given_name).toBe('Anna')
      expect(result.value.family_name).toBe('Lind')
      expect(result.value.full_name).toBe('Anna Lind')
    }
  })

  test('ett helt namn med bara ett ord räcker inte', () => {
    const result = cleanCandidateInput({ full_name: 'Anna' })
    expect(result.ok).toBe(false)
    if (!result.ok) expect(result.errors[0]).toContain('Efternamnet')
  })

  test('tomma fält blir null', () => {
    const result = cleanCandidateInput({ given_name: 'Anna', family_name: 'Lind', title: '  ' })
    expect(result.ok).toBe(true)
    if (result.ok) {
      expect(result.value.title).toBeNull()
      expect(result.value.organization).toBeNull()
      expect(result.value.competences).toEqual([])
    }
  })

  test('ogiltig e-post avvisas', () => {
    const result = cleanCandidateInput({
      given_name: 'Anna',
      family_name: 'Lind',
      email: 'inte-epost',
    })
    expect(result.ok).toBe(false)
    if (!result.ok) expect(result.errors[0]).toContain('E-post')
  })

  test('okänd senioritetsnivå avvisas', () => {
    const result = cleanCandidateInput({
      given_name: 'Anna',
      family_name: 'Lind',
      seniority: 'guru',
    })
    expect(result.ok).toBe(false)
    if (!result.ok) expect(result.errors[0]).toContain('senioritetsnivå')
  })

  test('senioritetsnivåer skrivs i gemener', () => {
    const result = cleanCandidateInput({
      given_name: 'Anna',
      family_name: 'Lind',
      seniority: 'Senior',
    })
    expect(result.ok).toBe(true)
    if (result.ok) expect(result.value.seniority).toBe('senior')
  })
})

describe('splitName', () => {
  test('två delar: förnamn och efternamn', () => {
    expect(splitName('Anna Lind')).toEqual({ given: 'Anna', family: 'Lind' })
  })

  test('tre delar: efternamnet får resten', () => {
    expect(splitName('Anna Maria Lind')).toEqual({ given: 'Anna', family: 'Maria Lind' })
  })

  test('ett ord: inget efternamn', () => {
    expect(splitName('Anna')).toEqual({ given: 'Anna', family: '' })
  })

  test('tomt namn', () => {
    expect(splitName('   ')).toEqual({ given: '', family: '' })
  })
})

describe('cleanLinkedinSlug', () => {
  test('tar slugen ur en länk', () => {
    expect(cleanLinkedinSlug('https://www.linkedin.com/in/anna-lind/')).toBe('anna-lind')
  })

  test('accepterar en ren slug', () => {
    expect(cleanLinkedinSlug('Anna-Lind')).toBe('anna-lind')
  })

  test('tomt ger null', () => {
    expect(cleanLinkedinSlug('  ')).toBeNull()
  })
})

describe('cleanCompetences', () => {
  test('gör om till gemener och tar bort dubbletter', () => {
    expect(cleanCompetences(['React', 'react', ' Node.js '])).toEqual(['react', 'node.js'])
  })

  test('tom lista', () => {
    expect(cleanCompetences([])).toEqual([])
    expect(cleanCompetences(null)).toEqual([])
  })
})
