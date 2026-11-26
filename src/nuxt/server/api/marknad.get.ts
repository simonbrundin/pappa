import type { MarknadResponse, OrgKindCount, OrtCount } from '#shared/types/marknad'
import { SCB_MARKNAD } from '#shared/utils/marknad'
import { getDb } from '../utils/db'

/**
 * Marknadsläge: SCB:s populationsuppskattning + databasens innehåll.
 *
 * Sidan /personer visar detta högst upp, så att man ser hur stor
 * populationen är jämfört med hur många som faktiskt finns i databasen.
 */
export default defineEventHandler(async (): Promise<MarknadResponse> => {
  const sql = getDb()

  type LocationRow = {
    location: string | null
    total: number
    potential: number
  }

  const rows = await sql<LocationRow[]>`
    select
      p.location,
      count(*)::int as total,
      count(*) filter (
        where coalesce(p.is_potential, true)
           or (p.potential_review_at is not null and p.potential_review_at <= current_date)
      )::int as potential
    from person p
    group by p.location
    order by count(*) desc
  `

  const byLocation: OrtCount[] = rows.map(row => ({
    location: row.location?.trim() || 'okänd',
    total: row.total,
    potential: row.potential,
  }))

  // Organisationstyp per ort - det mäter konsultandelen i databasen.
  // "consultancy" = konsultbolag, "public_sector" = offentlig sektor,
  // "academia" = universitet/högskola, "vendor" = leverantör (t.ex. telekom).
  type OrgKindRow = {
    location: string | null
    kind: string | null
    count: number
  }

  const kindRows = await sql<OrgKindRow[]>`
    select
      p.location,
      o.kind,
      count(*)::int as count
    from person p
    left join organization o on o.id = p.organization_id
    where lower(btrim(coalesce(p.location, ''))) = 'sundsvall'
    group by p.location, o.kind
    order by count(*) desc
  `

  const sundsvallByOrgKind: OrgKindCount[] = kindRows.map(row => ({
    kind: row.kind,
    count: row.count,
  }))

  return {
    scb: SCB_MARKNAD,
    db: {
      total: byLocation.reduce((sum, row) => sum + row.total, 0),
      by_location: byLocation,
      sundsvall_by_org_kind: sundsvallByOrgKind,
    },
  }
})
