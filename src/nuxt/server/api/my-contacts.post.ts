import { getDb } from '../utils/db'
import { requireAdmin } from '../utils/requireAdmin'
import { assertOwnerOrLead, resolveRelationActor } from '../utils/relations'
import { isValidStrength } from '#shared/utils/relations'

interface ContactBody {
  id?: string
  name?: string
  /** Om kontakten finns i kandidatregistret. */
  person_id?: string | null
  organization?: string | null
  title?: string | null
  strength?: number
  relation_type?: string | null
  note?: string | null
  /** Vem som sparar - hämtas ur redigerarlistan. */
  actor?: string | null
}

/** Normalisera ett namn för jämförelse (samma som i personregistret). */
function normalizeName(name: string): string {
  return name.trim().toLowerCase().replace(/\s+/g, ' ')
}

/**
 * Lägg till eller ändra en kontakt - en person jag känner.
 *
 * Kontakten kan vara en kandidat i registret (då skickas person_id) eller
 * någon utanför det (då räcker namn, organisation och titel). Är det en
 * kandidat hämtas namnet ur registret, så kontakten och kandidaten är
 * samma person - samma nod i grafen.
 */
export default defineEventHandler(async event => {
  requireAdmin(event)

  const body = await readBody<ContactBody>(event)
  const sql = getDb()

  const actor = await resolveRelationActor(sql, body.actor)

  if (!isValidStrength(body.strength)) {
    throw createError({
      statusCode: 400,
      statusMessage: 'Felaktig begäran',
      message: 'Styrkan måste vara ett heltal mellan 1 och 10.',
    })
  }

  const personId = body.person_id?.trim() || null

  let name = body.name?.trim() || ''
  let organization = body.organization?.trim() || null
  let title = body.title?.trim() || null

  if (personId) {
    const [person] = await sql<
      { full_name: string; title: string | null; organization: string | null }[]
    >`
      select p.full_name, p.title, o.name as organization
        from person p
        left join organization o on o.id = p.organization_id
       where p.id = ${personId}::uuid
    `
    if (!person) {
      throw createError({
        statusCode: 400,
        statusMessage: 'Felaktig begäran',
        message: 'Personen finns inte i registret.',
      })
    }
    // Namnet kommer från registret - annars skulle samma person få två namn.
    name = person.full_name
    title = title ?? person.title
    organization = organization ?? person.organization
  }

  if (!name) {
    throw createError({
      statusCode: 400,
      statusMessage: 'Felaktig begäran',
      message: 'Namnet saknas.',
    })
  }

  const relationType = body.relation_type?.trim() || null
  const note = body.note?.trim() || null

  // Ändrar någon en kontakt som tillhör en annan? Då stoppas det.
  if (body.id) {
    const [existing] = await sql<{ owner_name: string | null }[]>`
      select owner_name from my_contact where id = ${body.id}::uuid
    `
    if (!existing) {
      throw createError({
        statusCode: 404,
        statusMessage: 'Hittades inte',
        message: 'Kontakten finns inte.',
      })
    }
    assertOwnerOrLead(existing.owner_name, actor, 'Kontakten')
  }

  if (body.id) {
    const rows = await sql<{ id: string }[]>`
      update my_contact
         set person_id = ${personId ? personId : null}::uuid,
             name = ${name},
             normalized_name = ${normalizeName(name)},
             organization = ${organization},
             title = ${title},
             strength = ${body.strength},
             relation_type = ${relationType},
             note = ${note},
             updated_by = coalesce(${actor?.name ?? null}, my_contact.updated_by)
       where id = ${body.id}::uuid
      returning id
    `
    return { id: rows[0]?.id ?? body.id }
  }

  const rows = await sql<{ id: string }[]>`
    insert into my_contact (person_id, name, normalized_name, organization, title,
                            strength, relation_type, note, owner_name, updated_by)
    values (${personId ? personId : null}::uuid, ${name}, ${normalizeName(name)},
            ${organization}, ${title}, ${body.strength}, ${relationType}, ${note},
            ${actor?.name ?? null}, ${actor?.name ?? null})
    returning id
  `

  return { id: rows[0]?.id ?? '' }
})
