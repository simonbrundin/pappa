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
    { id: string; name: string; role: 'editor' | 'lead'; active: boolean }[]
  >`
    select id, name, role, active
      from relation_editor
     order by active desc, role desc, name
  `

  return { editors }
})
