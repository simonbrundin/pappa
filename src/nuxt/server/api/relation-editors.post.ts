import { getDb } from '../utils/db'
import { requireAdmin } from '../utils/requireAdmin'

interface EditorBody {
  name?: string
  role?: 'editor' | 'lead'
  id?: string
  op?: 'add' | 'deactivate' | 'activate'
}

/**
 * Lägg till eller stäng av en redigerare.
 *
 * Namnlistan ersätter inloggning tills vidare - relationens ägare väljer
 * sitt namn i listan, och det namnet sparas som ägare.
 */
export default defineEventHandler(async event => {
  requireAdmin(event)

  const body = await readBody<EditorBody>(event)
  const sql = getDb()

  if (body.op === 'deactivate' || body.op === 'activate') {
    if (!body.id) {
      throw createError({
        statusCode: 400,
        statusMessage: 'Felaktig begäran',
        message: 'Redigeraren saknas.',
      })
    }
    await sql`
      update relation_editor set active = ${body.op === 'activate'} where id = ${body.id}::uuid
    `
    return { ok: true }
  }

  const name = body.name?.trim()
  if (!name) {
    throw createError({
      statusCode: 400,
      statusMessage: 'Felaktig begäran',
      message: 'Namnet saknas.',
    })
  }
  if (name.length > 60) {
    throw createError({
      statusCode: 400,
      statusMessage: 'Felaktig begäran',
      message: 'Namnet får vara högst 60 tecken.',
    })
  }

  const role: 'editor' | 'lead' = body.role === 'lead' ? 'lead' : 'editor'

  const [row] = await sql<{ id: string; name: string; role: 'editor' | 'lead'; person_id: string | null }[]>`
    insert into relation_editor (name, role, person_id)
    values (${name}, ${role}, (select id from person where normalized_name = fn_normalize(${name}) limit 1))
    on conflict (name) do update
       set role = excluded.role,
           active = true,
           person_id = coalesce(relation_editor.person_id,
             (select id from person where normalized_name = fn_normalize(${name}) limit 1))
    returning id, name, role, person_id
  `

  return row
})
