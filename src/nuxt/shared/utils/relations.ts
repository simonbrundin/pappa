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
import type { MyContact, PersonRelation, RelationEditor } from '#shared/types/people'

/** Den enda aktören som skriver relationer i den här installationen. */
export const SELF_PERSON_ID = '00000000-0000-4000-8000-000000000001'
export const SELF_ACTOR_NAME = 'Michael Brundin'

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

// ---------------------------------------------------------------------------
// Gemensamma relationer - vem kan nå vem via en gemensam kontakt
//
// Utan detta är relationerna bara två namnlistor. Det intressanta i
// rekryteringen är vägarna: "kandidaten känner Z, och Z känner B" - då
// finns en introduktion att gå via. Det här är den grafen.
// ---------------------------------------------------------------------------

/** En person som relationerna räknas utifrån. */
export interface RelationPerson {
  id: string
  full_name: string
  organization?: string | null
  relations: PersonRelation[]
}

/**
 * Index över relationerna: person -> (känd person -> relationen).
 *
 * Nyckeln är alltid DEN ANDRA personen i paret, oavsett hur raden
 * sparades - relationen är symmetrisk.
 */
export type RelationIndex = Map<string, Map<string, PersonRelation>>

/** Bygg indexet över alla relationer i listan. */
export function buildRelationIndex(people: RelationPerson[]): RelationIndex {
  const index: RelationIndex = new Map()

  for (const person of people) {
    const known = index.get(person.id) ?? new Map<string, PersonRelation>()
    for (const relation of person.relations ?? []) {
      const other = otherPersonId(relation, person.id)
      if (other === person.id) continue
      // Den starkaste relationen vinner om samma par rapporteras två gånger.
      const existing = known.get(other)
      if (!existing || relation.strength > existing.strength) {
        known.set(other, relation)
      }
    }
    index.set(person.id, known)
  }

  return index
}

/** En gemensam kontakt - en person som båda känner. */
export interface SharedContact {
  person_id: string
  full_name: string
  organization: string | null
  /** Styrkan i relationen med den som tittar. */
  strength: number
  /** Styrkan i relationen med den andra kandidaten. */
  other_strength: number
}

/** En väg till en annan kandidat: via en gemensam kontakt. */
export interface MutualConnection {
  person_id: string
  full_name: string
  organization: string | null
  title: string | null
  /** Kontakterna som binds ihop - en eller flera. */
  shared: SharedContact[]
  /** Starkaste vägen: max av styrkorna i de delade kontakterna. */
  best_strength: number
}

/** Personer som både a och b känner - de gemensamma kontakterna. */
export function sharedContacts(
  aId: string,
  bId: string,
  people: RelationPerson[],
  index: RelationIndex,
): SharedContact[] {
  const knownA = index.get(aId)
  const knownB = index.get(bId)
  if (!knownA || !knownB) return []

  const nameOf = new Map(people.map(p => [p.id, p]))
  const shared: SharedContact[] = []

  for (const [contactId, relationA] of knownA) {
    const relationB = knownB.get(contactId)
    if (!relationB) continue
    // En kontakt som är en av parterna är en direkt relation, inte en väg.
    if (contactId === aId || contactId === bId) continue

    const contact = nameOf.get(contactId)
    shared.push({
      person_id: contactId,
      full_name: contact?.full_name ?? 'Okänd',
      organization: contact?.organization ?? null,
      strength: relationA.strength,
      other_strength: relationB.strength,
    })
  }

  return shared.sort(
    (x, y) => y.strength - x.strength || x.full_name.localeCompare(y.full_name),
  )
}

/**
 * Andra kandidater som kan nås via en gemensam kontakt.
 *
 * Sorterar på flest gemensamma kontakter först, sedan på starkaste vägen.
 * En kandidat som känner två av målets kontakter nås lättare än en som
 * känner en svagt.
 */
export function findMutualConnections(
  targetId: string,
  people: RelationPerson[],
  index: RelationIndex,
  options: { minShared?: number; includeSelf?: boolean } = {},
): MutualConnection[] {
  const minShared = options.minShared ?? 1
  const results: MutualConnection[] = []

  for (const person of people) {
    if (person.id === targetId && !options.includeSelf) continue
    const shared = sharedContacts(targetId, person.id, people, index)
    if (shared.length < minShared) continue

    results.push({
      person_id: person.id,
      full_name: person.full_name,
      organization: person.organization ?? null,
      title: 'title' in person ? ((person as { title?: string | null }).title ?? null) : null,
      shared,
      best_strength: Math.max(...shared.map(c => Math.min(c.strength, c.other_strength))),
    })
  }

  return results.sort(
    (a, b) =>
      b.shared.length - a.shared.length ||
      b.best_strength - a.best_strength ||
      a.full_name.localeCompare(b.full_name),
  )
}

/**
 * Vem känner en given person? Används för att visa "också känd av" under
 * en relation - samma kontakt kan ju kännas av flera kandidater.
 */
export function knownBy(
  personId: string,
  people: RelationPerson[],
  index: RelationIndex,
): RelationPerson[] {
  return people.filter(person => {
    if (person.id === personId) return false
    return index.get(person.id)?.has(personId)
  })
}


// ---------------------------------------------------------------------------
// Vem får redigera vilken relation
//
// Appen har ingen användarinloggning, så identiteten är ett valt namn
// (namnlista, samma modell som rörare i pipen). Därför är "vem får göra
// vad" två regler:
//   1. Namnet måste finnas i redigerarlistan - annars är det ingen
//      redigerare.
//   2. En relation med en ägare får bara ändras av ägaren eller av en
//      chef ('lead').
//
// Relationer utan ägare är gemensamma - de får alla redigera.
// ---------------------------------------------------------------------------

/** Roll i redigerarlistan. */
export type RelationEditorRole = 'editor' | 'lead'

/** Svaret på "får jag ändra den här relationen?". */
export interface RelationPermission {
  allowed: boolean
  /** Förklaring - visas i UI:t när det inte är tillåtet. */
  reason: string | null
}

/** Jämför namn case- och whitespace-okänsligt. */
export function sameName(a: string | null | undefined, b: string | null | undefined): boolean {
  if (!a || !b) return false
  return a.trim().toLowerCase() === b.trim().toLowerCase()
}

/**
 * Får aktören ändra relationen?
 *
 * `actor` är den valda identiteten (null = ingen vald, t.ex. CLI).
 */
export function canEditRelation(
  relation: { owner_name: string | null },
  actor: { name: string; role: RelationEditorRole } | null,
): RelationPermission {
  // Ingen vald identitet - skrivningen sparas utan ägare (CLI-väg).
  if (!actor) {
    return { allowed: true, reason: null }
  }

  const owner = relation.owner_name

  // Gemensam relation - ingen ägare, alla får röra den.
  if (!owner) {
    return { allowed: true, reason: null }
  }

  if (sameName(owner, actor.name)) {
    return { allowed: true, reason: null }
  }

  if (actor.role === 'lead') {
    return { allowed: true, reason: null }
  }

  return {
    allowed: false,
    reason: `Relationen ägs av ${owner}. Fråga ${owner} - eller en chef - om den ska ändras.`,
  }
}

/** Finns namnet bland redigerarna? */
export function findEditor(
  editors: RelationEditor[],
  name: string | null | undefined,
): RelationEditor | undefined {
  if (!name) return undefined
  return editors.find(e => sameName(e.name, name))
}


// ---------------------------------------------------------------------------
// Min kontaktlista - vägar från MIG till en kandidat
//
// Kandidatgrafen svarar på "vem känner vem bland kandidaterna". Den
// svarar inte på "vem kan jag nå?" - för det behövs jag själv som nod.
// Kontaktlistan är den noden: en kontakt är en person jag känner, och
// en väg till en kandidat är
//
//   jag -> kontakt -> kandidat        (kontakten känner kandidaten)
//   jag -> kontakt -> kandidat -> ... (kontakten är själv kandidat)
//
// Vägens styrka är den svagaste länken, precis som i kandidatgrafen.
// ---------------------------------------------------------------------------

/** En väg från mig till en kandidat. */
export interface MyPath {
  /** Kontakten jag går via. */
  contact_id: string
  contact_name: string
  /** Om kontakten själv är en kandidat. */
  contact_person_id: string | null
  /**
   * 'direkt'  - jag känner kandidaten (kontakten ÄR kandidaten)
   * 'kontakt' - kontakten känner kandidaten
   * 'kandidat' - kontakten är kandidat och känner kandidaten
   */
  kind: 'direkt' | 'kontakt' | 'kandidat'
  /** Styrkan i den svagaste länken. */
  strength: number
  /** Stegen i vägen - kontaktens namn och sedan kandidatens. */
  steps: string[]
}

/**
 * Vägar från mig till en given kandidat.
 *
 * `index` är kandidatindexet (buildRelationIndex) och `names` mappar
 * person-id -> namn, så att vägen kan visas i klartext.
 */
export function findMyPaths(
  contacts: MyContact[],
  targetId: string,
  index: RelationIndex,
  names: Map<string, string>,
): MyPath[] {
  const paths: MyPath[] = []
  const targetName = names.get(targetId) ?? 'kandidaten'

  for (const contact of contacts) {
    // Jag känner kandidaten direkt.
    if (contact.person_id === targetId) {
      paths.push({
        contact_id: contact.id,
        contact_name: contact.name,
        contact_person_id: contact.person_id,
        kind: 'direkt',
        strength: contact.strength,
        steps: [contact.name],
      })
      continue
    }

    // Kontakten känner kandidaten - introduktionen jag kan gå via.
    for (const link of contact.links ?? []) {
      if (link.person_id !== targetId) continue
      paths.push({
        contact_id: contact.id,
        contact_name: contact.name,
        contact_person_id: contact.person_id,
        kind: 'kontakt',
        strength: Math.min(contact.strength, link.strength),
        steps: [contact.name, targetName],
      })
    }

    // Kontakten är själv kandidat och känner målet.
    if (contact.person_id) {
      const known = index.get(contact.person_id)
      const relation = known?.get(targetId)
      if (relation) {
        paths.push({
          contact_id: contact.id,
          contact_name: contact.name,
          contact_person_id: contact.person_id,
          kind: 'kandidat',
          strength: Math.min(contact.strength, relation.strength),
          steps: [contact.name, targetName],
        })
      }
    }
  }

  return paths.sort((a, b) => b.strength - a.strength || a.contact_name.localeCompare(b.contact_name))
}

/**
 * Får aktören ändra något som har en ägare?
 *
 * Samma regel som för relationer: ägaren eller en chef. Används av
 * kontakterna och deras kopplingar.
 */
export function permissionForOwner(
  ownerName: string | null,
  actor: { name: string; role: RelationEditorRole } | null,
  label = 'Det',
): { allowed: boolean; reason: string | null } {
  if (!actor) return { allowed: true, reason: null }
  if (!ownerName) return { allowed: true, reason: null }
  if (sameName(ownerName, actor.name)) return { allowed: true, reason: null }
  if (actor.role === 'lead') return { allowed: true, reason: null }
  return {
    allowed: false,
    reason: `${label} ägs av ${ownerName}. Fråga ${ownerName} - eller en chef - om den ska ändras.`,
  }
}
