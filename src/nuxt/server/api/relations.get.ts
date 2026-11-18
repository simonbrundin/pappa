import { getDb } from '../utils/db'
import { isMissingSchema } from '../utils/schema'

export interface RelationSummary {
  id: string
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

/**
 * Alla relationer mellan kandidater - "de känner varandra".
 *
 * Läsning kräver ingen inloggning, precis som resten av personregistret.
 * Relationen är symmetrisk, så varje par förekommer en gång.
 */
export default defineEventHandler(async () => {
  const sql = getDb()

  try {
    return await sql<RelationSummary[]>`
      select r.id,
             r.person_id,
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
       order by pa.full_name, pb.full_name
    `
  } catch (err) {
    // Tabellen kanske inte finns än - då är det bara inga relationer än.
    if (isMissingSchema(err)) return []
    throw err
  }
})
