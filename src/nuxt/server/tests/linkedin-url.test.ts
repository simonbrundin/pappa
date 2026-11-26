import { describe, expect, test } from 'bun:test'
import { linkedinUrl } from '../../shared/utils/people'

describe('linkedinUrl', () => {
  test('bygger en länk av en slug', () => {
    expect(linkedinUrl('anna-lind')).toBe('https://www.linkedin.com/in/anna-lind/')
  })

  test('tar bort avslutande och inledande snedstreck', () => {
    expect(linkedinUrl('/anna-lind/')).toBe('https://www.linkedin.com/in/anna-lind/')
  })

  test('URL-kodar icke-ascii', () => {
    // Annars blir href:en trasig för "ö" och "å".
    expect(linkedinUrl('anders-höglund-a9869813')).toBe(
      'https://www.linkedin.com/in/anders-h%C3%B6glund-a9869813/',
    )
  })

  test('tomt värde ger ingen länk', () => {
    expect(linkedinUrl(null)).toBeNull()
    expect(linkedinUrl('')).toBeNull()
    expect(linkedinUrl('   ')).toBeNull()
    expect(linkedinUrl('/')).toBeNull()
  })
})
