/**
 * Hjälpare för relationer mellan kandidater.
 *
 * En relation är symmetrisk: A och B känner varandra, eller känner de inte.
 * Styrkan (1-10) säger hur väl de känner varandra - "känner du X?" ger
 * en helt annan träffkraft när svaret är "ja, vi jobbade ihop i tre år".
 *
 * Paret lagras EN gång, alltid med den lägsta uuid:en först. Det är samma
 * ordning som Postgres använder för uuid, så klienten och databasen
 * landar i samma rad.
 */

/** Minimal styrka - "känner igen". */
export const MIN_STRENGTH = 1
/** Maximal styrka - "nära vän/familj". */
export const MAX_STRENGTH = 10

/** Vanliga typer av relationer. Fri text är tillåten utöver listan. */
export const RELATION_TYPES = [
  'Kollega',
  'Chef',
  'Underordnad',
  'Vän',
  'Mentor',
  'Kund',
  'Leverantör',
  'Familj',
  'Annat',
] as const

/** Är värdet en giltig styrka (heltal 1-10)? */
export function isValidStrength(value: unknown): value is number {
  return (
    typeof value === 'number' &&
    Number.isInteger(value) &&
    value >= MIN_STRENGTH &&
    value <= MAX_STRENGTH
  )
}

/**
 * Ordna ett par så att den lägsta uuid:en kommer först.
 *
 * Postgres jämför uuid som bytes, vilket är samma sak som att jämföra
 * de kanoniska hexsträngarna lexikografiskt. Par som lagras "bakvänt"
 * skulle skapa två rader om samma relation, så canonicaliseringen är
 * inte kosmetisk - den är ett krav.
 */
export function normalizeRelationPair(a: string, b: string): [string, string] {
  return a <= b ? [a, b] : [b, a]
}

/** Korta etiketter för styrkan - 1-3, 4-6, 7-10. */
export function strengthBand(strength: number): 'svagt' | 'medel' | 'starkt' {
  if (strength <= 3) return 'svagt'
  if (strength <= 6) return 'medel'
  return 'starkt'
}

/** Text som visas för en styrka, t.ex. "7/10 - starkt". */
export function strengthLabel(strength: number): string {
  return `${strength}/${MAX_STRENGTH} - ${strengthBand(strength)}`
}

/**
 * Finns relationen redan mellan två personer?
 *
 * Används av UI:t för att inte erbjuda att lägga till samma person igen.
 */
export function hasRelation<T extends { person_id: string; related_person_id: string }>(
  relations: T[],
  a: string,
  b: string,
): boolean {
  const [low, high] = normalizeRelationPair(a, b)
  return relations.some(
    r =>
      normalizeRelationPair(r.person_id, r.related_person_id)[0] === low &&
      normalizeRelationPair(r.person_id, r.related_person_id)[1] === high,
  )
}

/**
 * Den andra personen i en relation, sett från personens eget perspektiv.
 */
export function otherPersonId(
  relation: { person_id: string; related_person_id: string },
  personId: string,
): string {
  return relation.person_id === personId ? relation.related_person_id : relation.person_id
}
