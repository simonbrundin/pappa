import { getDb } from '../utils/db'
import { requireAdmin } from '../utils/requireAdmin'
import {
  DEFAULT_REVIEW_MONTHS,
  isRealIsoDate,
  parseBulkSelection,
} from '#shared/utils/potential'
import type { PotentialBulkResult, PotentialBulkUpdate } from '#shared/types/people'

/** Dagens datum i UTC - jämförs mot genomgångsdatumet. */
function today(): string {
  return new Date().toISOString().slice(0, 10)
}

/**
 * Parka flera kandidater samtidigt - samma skäl, samma datum.
 *
 * På /personer kan man markera flera kort och parkera hela gruppen i en
 * enda satsning. Det är samma modell som potential.patch.ts, men för
 * flera personer: en uppdatering, en audit-logg per person.
 *
 * Kräver adminsession - samma modell som parkering och pipen.
 */
export default defineEventHandler(async (event) => {
  requireAdmin(event)

  const body = await readBody<PotentialBulkUpdate>(event)

  const { ids, error } = parseBulkSelection(body?.person_ids)
  if (error) {
    throw createError({
      statusCode: 400,
      statusMessage: 'Felaktig begäran',
      message: error,
    })
  }

  if (typeof body.is_potential !== 'boolean') {
    throw createError({
      statusCode: 400,
      statusMessage: 'Felaktig begäran',
      message: 'is_potential måste vara sant eller falskt.',
    })
  }

  let reason: string | null = null
  let reviewAt: string | null = null

  if (!body.is_potential) {
    reason = body.not_relevant_reason?.trim() || 'Ej aktuell just nu'

    const requested = body.potential_review_at?.trim()
    if (requested) {
      if (!isRealIsoDate(requested)) {
        throw createError({
          statusCode: 400,
          statusMessage: 'Felaktig begäran',
          message: 'Genomgångsdatumet måste vara ett giltigt datum (åååå-mm-dd).',
        })
      }
      if (requested < today()) {
        throw createError({
          statusCode: 400,
          statusMessage: 'Felaktig begäran',
          message: 'Genomgångsdatumet kan inte ligga i det förflutna.',
        })
      }
      reviewAt = requested
    } else {
      // Default: om DEFAULT_REVIEW_MONTHS månader.
      const fallback = new Date()
      fallback.setMonth(fallback.getMonth() + DEFAULT_REVIEW_MONTHS)
      reviewAt = fallback.toISOString().slice(0, 10)
    }
  }

  const sql = getDb()
  const action = body.is_potential ? 'potential.reactivated' : 'potential.parked'

  // Allt i en transaktion: antingen uppdateras alla, eller ingen.
  const rows = await sql.begin(async tx => {
    const updated = await tx<{ id: string }[]>`
      update person
         set is_potential = ${body.is_potential},
             not_relevant_reason = ${reason},
             potential_review_at = ${reviewAt}
       where id = any(${ids}::uuid[])
      returning id
    `

    if (!updated.length) return updated

    // Med i loggen så att det går att se varför kandidaterna parkades.
    await tx`
      insert into audit_log (actor, action, table_name, row_id, detail)
      select 'admin',
             ${action},
             'person',
             t.id::text,
             ${tx.json({ reason, review_at: reviewAt, bulk: true })}
        from unnest(${updated.map(row => row.id)}::uuid[]) as t(id)
    `

    return updated
  })

  return {
    updated: rows.length,
    ids: rows.map(row => row.id),
  } satisfies PotentialBulkResult
})
