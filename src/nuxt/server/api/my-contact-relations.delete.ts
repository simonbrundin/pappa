import { getDb } from '../utils/db'
import { requireAdmin } from '../utils/requireAdmin'
import { assertOwnerOrLead, resolveRelationActor } from '../utils/relations'

interface DeleteBody {
  id?: string
  /** Vem som tar bort - hämtas ur redigerarlistan. */
  actor?: string | null
}

/**
 * Ta bort en länk mellan kontakt och kandidat.
 *
 * Kopplingen raderas - själva kontakten och kandidatens relationer
 * finns kvar.
 */
export default defineEventHandler(async event => {
  requireAdmin(event)

  const body = await readBody<DeleteBody>(event)
  if (!body.id) {
    throw createError({
      statusCode: 400,
      statusMessage: 'Felaktig begäran',
      message: 'Länken saknas.',
    })
  }

  const sql = getDb()
  const actor = await resolveRelationActor(sql, body.actor)

  const [link] = await sql<
    { id: string; owner_name: string | null }[]
  >`
    select l.id, c.owner_name
      from my_contact_relation l
      join my_contact c on c.id = l.contact_id
     where l.id = ${body.id}::uuid
  `
  if (!link) {
    throw createError({
      statusCode: 404,
      statusMessage: 'Hittades inte',
      message: 'Länken finns inte.',
    })
  }

  assertOwnerOrLead(link.owner_name, actor, 'Kontakten')

  await sql`delete from my_contact_relation where id = ${body.id}::uuid`

  return { deleted: true }
})
