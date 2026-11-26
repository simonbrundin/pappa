import { describe, expect, test } from 'bun:test'
import { describeApiError } from '../../shared/utils/api-error'

describe('describeApiError', () => {
  test('tar med HTTP-status och URL', () => {
    const text = describeApiError(
      { statusCode: 500, data: { error: 'kunde inte spara regelfilen' } },
      '/api/mail/rules'
    )

    expect(text).toContain('kunde inte spara regelfilen')
    expect(text).toContain('HTTP 500')
    expect(text).toContain('/api/mail/rules')
  })

  test('hanterar nätverksfel utan status', () => {
    const text = describeApiError(new Error('Failed to fetch'), '/api/mail/rules')

    expect(text).toContain('Failed to fetch')
    expect(text).toContain('/api/mail/rules')
    expect(text).not.toContain('HTTP')
  })

  test('fallback till ett generiskt meddelande', () => {
    const text = describeApiError({}, '/api/mail/rules')

    expect(text).toContain('Okänt fel')
    expect(text).toContain('/api/mail/rules')
  })
})
