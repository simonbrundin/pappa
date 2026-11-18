import { getDb } from '../utils/db'

/**
 * Redigerare av relationer - namnlista i stället för inloggning.
 *
 * Samma modell som rörare och grundare i pipen: appen har ingen
 * användarinloggning, så man väljer sitt namn. Läsning kräver ingen
 * inloggning - namnlistan är inte en hemlighet.
 */
export default defineEventHandler(async () => {
  const sql = getDb()

  const editors = await sql<
    { id: string; name: string; role: 'editor' | 'lead'; active: boolean; person_id: string | null }[]
  >`
    select id, name, role, active, person_id
      from relation_editor
     order by active desc, role desc, name
  `

  return { editors }
})
