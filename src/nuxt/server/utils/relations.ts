import { canEditRelation, permissionForOwner } from '#shared/utils/relations'

/** Den valda identiteten, hämtad ur redigerarlistan - aldrig från klienten. */
export interface ResolvedActor {
  name: string
  role: 'editor' | 'lead'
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
  actorName: string | null | undefined,
): Promise<ResolvedActor | null> {
  const name = actorName?.trim()
  if (!name) return null

  const rows = (await sql`
    select name, role from relation_editor
     where lower(name) = lower(${name}) and active
  `) as { name: string; role: 'editor' | 'lead' }[]

  const row = rows[0]
  if (!row) {
    throw createError({
      statusCode: 403,
      statusMessage: 'Obehörig',
      message: `"${name}" finns inte i redigerarlistan. Lägg till namnet först, eller ändra via en chef.`,
    })
  }

  return { name: row.name, role: row.role }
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
