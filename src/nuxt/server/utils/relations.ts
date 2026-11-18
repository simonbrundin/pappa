import {
  SELF_ACTOR_NAME,
  SELF_PERSON_ID,
  canEditRelation,
  permissionForOwner,
} from '#shared/utils/relations'

/** Den valda identiteten, hämtad ur redigerarlistan - aldrig från klienten. */
export interface ResolvedActor {
  name: string
  role: 'editor' | 'lead'
  person_id: string | null
}

import type postgres from 'postgres'

/** Postgres-klienten - samma typ som i utils/db.ts. */
type Sql = ReturnType<typeof postgres>

/**
 * Slå upp den vala identiteten i redigerarlistan.
 *
 * Klienten skickar bara ett namn; rollen hämtas ur databasen, så en
 * klient inte kan skicka sig till rollen 'lead'. Okänt namn avvisas -
 * annars vore namnlistan inte en lista, utan ett fritt fält.
 */
export async function resolveRelationActor(
  sql: Sql,
  _actorName: string | null | undefined,
): Promise<ResolvedActor | null> {
  // Identiteten är fast i denna installation; klienten får inte välja aktör.
  const name = SELF_ACTOR_NAME

  const rows = (await sql`
    select name, role, person_id from relation_editor
     where lower(name) = lower(${name}) and active
  `) as { name: string; role: 'editor' | 'lead'; person_id: string | null }[]

  const row = rows[0]
  if (!row) {
    throw createError({
      statusCode: 403,
      statusMessage: 'Obehörig',
      message: `"${name}" finns inte i redigerarlistan. Lägg till namnet först, eller ändra via en chef.`,
    })
  }

  return { name: row.name, role: row.role, person_id: row.person_id ?? SELF_PERSON_ID }
}

/**
 * Får aktören ändra relationen mellan de två personerna?
 *
 * Kastar 403 med förklaring om inte - t.ex. "Relationen ägs av Anna".
 */
export async function assertCanEditRelation(
  sql: Sql,
  low: string,
  high: string,
  actor: ResolvedActor | null,
): Promise<void> {
  const rows = (await sql`
    select owner_name from person_relation
     where person_id = ${low}::uuid and related_person_id = ${high}::uuid
  `) as { owner_name: string | null }[]

  const existing = rows[0]
  if (!existing) return

  const permission = canEditRelation(existing, actor)
  if (!permission.allowed) {
    throw createError({
      statusCode: 403,
      statusMessage: 'Obehörig',
      message: permission.reason ?? 'Du får inte ändra den här relationen.',
    })
  }
}

/**
 * Får aktören ändra något med en ägare? Kastar 403 om inte.
 *
 * Samma regel som för relationer: ägaren eller en chef. Används av
 * kontakterna och deras kopplingar till kandidater.
 */
export function assertOwnerOrLead(
  ownerName: string | null,
  actor: ResolvedActor | null,
  label = 'Det',
): void {
  const permission = permissionForOwner(ownerName, actor, label)
  if (!permission.allowed) {
    throw createError({
      statusCode: 403,
      statusMessage: 'Obehörig',
      message: permission.reason ?? 'Du får inte ändra det här.',
    })
  }
}
