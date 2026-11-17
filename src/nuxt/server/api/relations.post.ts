import { getDb } from '../utils/db'
import { requireAdmin } from '../utils/requireAdmin'
import { assertCanEditRelation, resolveRelationActor } from '../utils/relations'
import { isValidStrength, normalizeRelationPair } from '#shared/utils/relations'

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

/** Relationen med båda personernas namn - symmetrin gör svaret begripligt. */
interface RelationRow {
  person_id: string
  related_person_id: string
  strength: number
  relation_type: string | null
  note: string | null
  owner_name: string | null
  updated_by: string | null
  updated_at: string | null
  person_full_name: string
  person_organization: string | null
  related_full_name: string
  related_title: string | null
  related_organization: string | null
}

interface RelationBody {
  person_id?: string
  related_person_id?: string
  strength?: number
  relation_type?: string | null
  note?: string | null
  /** Vem som sparar - hämtas ur redigerarlistan. */
  actor?: string | null
}

/**
 * Spara en relation mellan två kandidater ("de känner varandra").
 *
 * Relationen är symmetrisk och lagras en gång per par - raden skapas med
 * den lägsta uuid:en först, så A→B och B→A inte kan bli två rader.
 * Skrivning kräver adminsession, precis som resten av skrivningen mot
 * masterdatabasen.
 */
export default defineEventHandler(async event => {
  requireAdmin(event)

  const body = await readBody<RelationBody>(event)
  const a = body.person_id ?? ''
  const b = body.related_person_id ?? ''

  if (!UUID.test(a) || !UUID.test(b)) {
    throw createError({
      statusCode: 400,
      statusMessage: 'Felaktig begäran',
      message: 'Båda personerna måste ha giltiga id:n.',
    })
  }
  if (a === b) {
    throw createError({
      statusCode: 400,
      statusMessage: 'Felaktig begäran',
      message: 'En person kan inte känna sig själv.',
    })
  }
  if (!isValidStrength(body.strength)) {
    throw createError({
      statusCode: 400,
      statusMessage: 'Felaktig begäran',
      message: 'Styrkan måste vara ett heltal mellan 1 och 10.',
    })
  }

  const relationType = body.relation_type?.trim() || null
  if (relationType && relationType.length > 60) {
    throw createError({
      statusCode: 400,
      statusMessage: 'Felaktig begäran',
      message: 'Relationstypen får vara högst 60 tecken.',
    })
  }
  const note = body.note?.trim() || null
  if (note && note.length > 500) {
    throw createError({
      statusCode: 400,
      statusMessage: 'Felaktig begäran',
      message: 'Anteckningen får vara högst 500 tecken.',
    })
  }

  const sql = getDb()

  // Vem sparar? Namnet slås upp i redigerarlistan - rollen kommer därifrån,
  // aldrig från klienten.
  const actor = await resolveRelationActor(sql, body.actor)

  // Finns personerna? Utan kontrollen ger främmande-foreign-key-felet 500.
  const persons = await sql<{ id: string }[]>`
    select id from person where id = any(array[${a}::uuid, ${b}::uuid])
  `
  if (persons.length !== 2) {
    throw createError({
      statusCode: 404,
      statusMessage: 'Hittades inte',
      message: 'Personen finns inte i databasen.',
    })
  }

  const [low, high] = normalizeRelationPair(a, b)

  // Ändrar någon som inte äger relationen? Då stoppas det - "min relation,
  // ändra inte" ska gälla även för styrkan.
  await assertCanEditRelation(sql, low, high, actor)

  await sql`
    insert into person_relation (person_id, related_person_id, strength, relation_type, note,
                                 owner_name, updated_by)
    values (${low}::uuid, ${high}::uuid, ${body.strength}, ${relationType}, ${note},
            ${actor?.name ?? null}, ${actor?.name ?? null})
    on conflict (person_id, related_person_id) do update
       set strength = excluded.strength,
           relation_type = excluded.relation_type,
           note = excluded.note,
           updated_by = coalesce(excluded.updated_by, person_relation.updated_by)
  `

  // Relationen är symmetrisk - därför hämtas båda personerna, så att
  // svaret är begripligt oavsett vilken sida klienten frågade om.
  const [row] = await sql<RelationRow[]>`
    select r.person_id,
           r.related_person_id,
           r.strength,
           r.relation_type,
           r.note,
           r.owner_name,
           r.updated_by,
           r.updated_at::text as updated_at,
           pa.full_name as person_full_name,
           oa.name as person_organization,
           pb.full_name as related_full_name,
           pb.title as related_title,
           ob.name as related_organization
      from person_relation r
      join person pa on pa.id = r.person_id
      join person pb on pb.id = r.related_person_id
      left join organization oa on oa.id = pa.organization_id
      left join organization ob on ob.id = pb.organization_id
     where r.person_id = ${low}::uuid and r.related_person_id = ${high}::uuid
  `

  // Med i loggen - relationer är personuppgifter, så det ska gå att se
  // vem som la in dem och när.
  await sql`
    insert into audit_log (actor, action, table_name, row_id, detail)
    values (
      'admin',
      'relation.upserted',
      'person_relation',
      ${low}::uuid,
      ${sql.json({
        person_id: low,
        related_person_id: high,
        strength: body.strength,
        relation_type: relationType,
        note,
        actor: actor?.name ?? null,
      })}
    )
  `

  return row
})
