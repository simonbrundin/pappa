import { getDb } from '../utils/db'
import { requireAdmin } from '../utils/requireAdmin'
import { assertOwnerOrLead, resolveRelationActor } from '../utils/relations'
import { isValidStrength } from '#shared/utils/relations'

interface LinkBody {
  id?: string
  contact_id?: string
  person_id?: string
  strength?: number
  note?: string | null
  /** Vem som sparar - hämtas ur redigerarlistan. */
  actor?: string | null
}

/**
 * Länka en kontakt till en kandidat - "kontakten känner kandidaten".
 *
 * Det är introduktionen: jag känner kontakten, kontakten känner
 * kandidaten. Styrkan på länken är hur väl kontakten känner kandidaten.
 */
export default defineEventHandler(async event => {
  requireAdmin(event)

  const body = await readBody<LinkBody>(event)
  const sql = getDb()

  if (!body.contact_id || !body.person_id) {
    throw createError({
      statusCode: 400,
      statusMessage: 'Felaktig begäran',
      message: 'Både kontakt och kandidat måste anges.',
    })
  }
  if (!isValidStrength(body.strength)) {
    throw createError({
      statusCode: 400,
      statusMessage: 'Felaktig begäran',
      message: 'Styrkan måste vara ett heltal mellan 1 och 10.',
    })
  }

  const actor = await resolveRelationActor(sql, body.actor)

  const [contact] = await sql<{ owner_name: string | null; person_id: string | null }[]>`
    select owner_name, person_id from my_contact where id = ${body.contact_id}::uuid
  `
  if (!contact) {
    throw createError({
      statusCode: 404,
      statusMessage: 'Hittades inte',
      message: 'Kontakten finns inte.',
    })
  }
  assertOwnerOrLead(contact.owner_name, actor, 'Kontakten')

  if (contact.person_id === body.person_id) {
    throw createError({
      statusCode: 400,
      statusMessage: 'Felaktig begäran',
      message: 'Kontakten är samma person som kandidaten - ingen länk behövs.',
    })
  }

  const note = body.note?.trim() || null

  if (body.id) {
    await sql`
      update my_contact_relation
         set person_id = ${body.person_id}::uuid,
             strength = ${body.strength},
             note = ${note}
       where id = ${body.id}::uuid
    `
    return { ok: true }
  }

  await sql`
    insert into my_contact_relation (contact_id, person_id, strength, note)
    values (${body.contact_id}::uuid, ${body.person_id}::uuid, ${body.strength}, ${note})
    on conflict (contact_id, person_id) do update
       set strength = excluded.strength,
           note = excluded.note
  `

  return { ok: true }
})
