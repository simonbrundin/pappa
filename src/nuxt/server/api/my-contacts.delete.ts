import { getDb } from '../utils/db'
import { requireAdmin } from '../utils/requireAdmin'
import { assertOwnerOrLead, resolveRelationActor } from '../utils/relations'

interface DeleteBody {
  id?: string
  /** Vem som tar bort - hämtas ur redigerarlistan. */
  actor?: string | null
}

/**
 * Ta bort en kontakt. Kopplingarna till kandidater försvinner med
 * (cascade), relationerna mellan kandidater rörs inte.
 */
export default defineEventHandler(async event => {
  requireAdmin(event)

  const body = await readBody<DeleteBody>(event)
  if (!body.id) {
    throw createError({
      statusCode: 400,
      statusMessage: 'Felaktig begäran',
      message: 'Kontakten saknas.',
    })
  }

  const sql = getDb()
  const actor = await resolveRelationActor(sql, body.actor)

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

  await sql`delete from my_contact where id = ${body.id}::uuid`

  return { deleted: true }
})
