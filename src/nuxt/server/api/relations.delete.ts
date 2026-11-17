import { getDb } from '../utils/db'
import { requireAdmin } from '../utils/requireAdmin'
import { assertCanEditRelation, resolveRelationActor } from '../utils/relations'
import { normalizeRelationPair } from '#shared/utils/relations'

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

interface RelationBody {
  person_id?: string
  related_person_id?: string
  /** Vem som tar bort - hämtas ur redigerarlistan. */
  actor?: string | null
}

/**
 * Ta bort en relation mellan två kandidater.
 *
 * Kräver adminsession. Parsen raderas oavsett åt vilket håll den sparades,
 * så det räcker att ange de två personerna.
 */
export default defineEventHandler(async event => {
  requireAdmin(event)

  const body = await readBody<RelationBody>(event)
  const a = body.person_id ?? ''
  const b = body.related_person_id ?? ''

  if (!UUID.test(a) || !UUID.test(b) || a === b) {
    throw createError({
      statusCode: 400,
      statusMessage: 'Felaktig begäran',
      message: 'Båda personerna måste ha giltiga id:n, och de måste vara olika.',
    })
  }

  const sql = getDb()
  const [low, high] = normalizeRelationPair(a, b)

  // Vem tar bort? Namnet slås upp i redigerarlistan.
  const actor = await resolveRelationActor(sql, body.actor)

  // Ägaren får ta bort sin egen relation; en chef får ta bort alla.
  await assertCanEditRelation(sql, low, high, actor)

  const rows = await sql<{ id: string }[]>`
    delete from person_relation
     where person_id = ${low}::uuid and related_person_id = ${high}::uuid
    returning id
  `

  const deleted = rows[0]
  if (!deleted) {
    throw createError({
      statusCode: 404,
      statusMessage: 'Hittades inte',
      message: 'Relationen finns inte.',
    })
  }

  await sql`
    insert into audit_log (actor, action, table_name, row_id, detail)
    values (
      'admin',
      'relation.deleted',
      'person_relation',
      ${deleted.id}::uuid,
      ${sql.json({ person_id: low, related_person_id: high, actor: actor?.name ?? null })}
    )
  `

  return { deleted: true }
})
