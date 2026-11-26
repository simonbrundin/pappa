/**
 * Beskriver ett API-fel på ett sätt som går att felsöka på.
 *
 * Utan HTTP-status och URL är ett felmeddelande som "Failed to fetch"
 * omöjligt att hitta i loggarna. Därför läggs båda på alltid.
 */
export function describeApiError(error: unknown, url: string): string {
  const e = error as any
  const status = e?.statusCode ?? e?.response?.status
  const detail =
    e?.data?.error ||
    e?.data?.message ||
    e?.statusMessage ||
    e?.message ||
    'Okänt fel'

  const where = ` (${url})`
  return status ? `${detail} [HTTP ${status}]${where}` : `${detail}${where}`
}
