/**
 * Hjälpare för att lägga till en person manuellt.
 *
 * Personerna i masterdatabasen kommer normalt från YAML-importen, men
 * ibland vet vi om någon innan hen finns i någon fil - en kandidat från
 * ett samtal, en namnkunnig som tipsar om en kollega. Då läggs personen
 * in manuellt, och då gäller samma krav som för allt annat: för- och
 * efternamn måste finnas, och resten får vara tomt.
 *
 * Reningen sker här, inte i API:et, så att samma regler gäller för
 * webbläsaren och för CLI:er.
 */

/** Senioritetsnivåerna som ligger i databasschemat. */
export const SENIORITY_LEVELS = [
  'junior',
  'mid',
  'senior',
  'lead',
  'chef',
  'cxo',
] as const

export type SeniorityLevel = (typeof SENIORITY_LEVELS)[number]

/** Vad formuläret skickar in. */
export interface NewCandidateInput {
  /** Förnamn - obligatoriskt. */
  given_name?: string | null
  /** Efternamn - obligatoriskt. */
  family_name?: string | null
  /**
   * Hela namnet. Används bara som reserv: om för- och efternamn saknas
   * splittas detta, så äldre anrop fortfarande fungerar.
   */
  full_name?: string | null
  title?: string | null
  organization?: string | null
  location?: string | null
  seniority?: string | null
  email?: string | null
  phone?: string | null
  linkedin_slug?: string | null
  notes?: string | null
  competences?: string[] | null
}

/** Samma fält, men redan putsade och med rätt typer. */
export interface CleanCandidate {
  given_name: string
  family_name: string
  /** Namnet sammansatt av för- och efternamn. */
  full_name: string
  title: string | null
  organization: string | null
  location: string | null
  seniority: SeniorityLevel | null
  email: string | null
  phone: string | null
  linkedin_slug: string | null
  notes: string | null
  competences: string[]
}

/** Resultatet av reningen: antingen färdigt att spara, eller fel. */
export type CleanCandidateResult =
  | { ok: true; value: CleanCandidate }
  | { ok: false; errors: string[] }

/** Enkel e-postkontroll - tillräckligt för att fånga tydliga fel. */
const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

/**
 * Putsar inmatningen och hittar fel.
 *
 * Förnamn och efternamn är de enda obligatoriska fälten - resten får
 * lämnas tomt och fyllas i senare när vi vet mer.
 */
export function cleanCandidateInput(input: NewCandidateInput): CleanCandidateResult {
  const errors: string[] = []

  // Förnamn och efternamn är båda obligatoriska. Ska någon skicka in
  // ett helt namn (äldre anrop) splittas det - men då måste båda
  // delarna finnas, annars är det okänt vilket som saknas.
  let given = squash(input.given_name)
  let family = squash(input.family_name)
  if (!given && !family && input.full_name) {
    const split = splitName(input.full_name)
    given = split.given
    family = split.family
  }
  if (!given) errors.push('Förnamnet måste fyllas i.')
  if (!family) errors.push('Efternamnet måste fyllas i.')

  const email = (input.email ?? '').trim() || null
  if (email && !EMAIL_PATTERN.test(email)) {
    errors.push('E-postadressen ser inte ut att vara korrekt.')
  }

  const seniority = (input.seniority ?? '').trim().toLowerCase() || null
  if (seniority && !SENIORITY_LEVELS.includes(seniority as SeniorityLevel)) {
    errors.push(`Okänd senioritetsnivå: ${seniority}`)
  }

  if (errors.length) return { ok: false, errors }

  return {
    ok: true,
    value: {
      given_name: given,
      family_name: family,
      full_name: `${given} ${family}`,
      title: trimmed(input.title),
      organization: trimmed(input.organization),
      location: trimmed(input.location),
      seniority: seniority as SeniorityLevel | null,
      email,
      phone: trimmed(input.phone),
      linkedin_slug: cleanLinkedinSlug(input.linkedin_slug),
      notes: trimmed(input.notes),
      competences: cleanCompetences(input.competences),
    },
  }
}

/**
 * Delar upp namnet i förnamn och efternamn.
 *
 * Förnamnet är första ordet, efternamnet resten - "Anna Lind" ->
 * ("Anna", "Lind"), "Anna Maria Lind" -> ("Anna", "Maria Lind").
 * Dubbla namn ("Lind Anna") gissar vi inte på: då är allt efternamn.
 */
export function splitName(fullName: string): { given: string; family: string } {
  const parts = fullName.trim().split(/\s+/).filter(Boolean)
  if (!parts.length) return { given: '', family: '' }
  if (parts.length === 1) return { given: parts[0]!, family: '' }
  return { given: parts[0]!, family: parts.slice(1).join(' ') }
}

/** Tar bort extra blanksteg i ett namn. */
function squash(value?: string | null): string {
  return (value ?? '').trim().replace(/\s+/g, ' ')
}

/** Trimmar en sträng och gör null av tomma. */
function trimmed(value?: string | null): string | null {
  const text = (value ?? '').trim()
  return text ? text : null
}

/**
 * Gör om en LinkedIn-länk eller slug till en ren slug.
 *
 * "/in/anna-lind/" och "anna-lind" blir båda "anna-lind".
 */
export function cleanLinkedinSlug(value?: string | null): string | null {
  const text = (value ?? '').trim()
  if (!text) return null

  const match = text.match(/linkedin\.com\/in\/([^/?#]+)/i)
  const slug = (match ? match[1]! : text)
    .replace(/^\/+|\/+$/g, '')
    .toLowerCase()
  return slug ? slug : null
}

/** Taggar: små bokstäver, inga dubbletter, tomma bort. */
export function cleanCompetences(tags?: string[] | null): string[] {
  if (!tags?.length) return []
  return [...new Set(tags.map(t => t.trim().toLowerCase()).filter(Boolean))]
}
