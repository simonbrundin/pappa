/**
 * Hjälpare för att visa personuppgifter.
 *
 * Utskrifterna bor här så att personkortet och detaljvyn visar samma
 * perioder och mått - inte två varianter av sanning.
 */

/** "2011–2017", "2024–" (pågående), "Period okänd". */
export function formatPeriod(entry: {
  valid_from: string | null
  valid_to: string | null
}): string {
  const from = entry.valid_from?.slice(0, 4)
  const to = entry.valid_to?.slice(0, 4)
  if (from && to) return `${from}–${to}`
  if (from) return `${from}–`
  if (to) return `–${to}`
  return 'Period okänd'
}

/**
 * Bygger en LinkedIn-länk av en slug.
 *
 * Slugs lagras avskalade ("anders-höglund-a9869813"). Länken måste
 * URL-kodas - annars blir "ö" trasigt i href:en.
 */
export function linkedinUrl(slug?: string | null): string | null {
  const text = (slug ?? '').trim()
  if (!text) return null
  const clean = text.replace(/^\/+|\/+$/g, '')
  if (!clean) return null
  return `https://www.linkedin.com/in/${encodeURIComponent(clean)}/`
}

/** Längd i läsbar form: "7 år", "6 mån", "okänt". */
export function formatMonths(months: number | null | undefined): string {
  if (months === null || months === undefined) return 'okänt'
  if (months < 12) return `${months} mån`
  const years = Math.floor(months / 12)
  const rest = months % 12
  return rest ? `${years} år ${rest} mån` : `${years} år`
}
