import { getDb } from '../utils/db'
import { requireAdmin } from '../utils/requireAdmin'
import { cleanCandidateInput, splitName } from '#shared/utils/candidate'
import type { NewCandidateInput } from '#shared/utils/candidate'

/**
 * Lägg till en person manuellt.
 *
 * Masterdatabasen fylls normalt från YAML-importen, men ibland vet vi
 * om någon innan hen finns där - en kandidat från ett samtal, en
 * namnkunnig som tipsar om en kollega. Då skapas personen här.
 *
 * Skrivning kräver adminsession, precis som resten av databasen.
 */
export default defineEventHandler(async event => {
  requireAdmin(event)

  const body = await readBody<NewCandidateInput>(event)
  const cleaned = cleanCandidateInput(body ?? {})

  if (!cleaned.ok) {
    throw createError({
      statusCode: 400,
      statusMessage: 'Felaktig begäran',
      message: cleaned.errors.join(' '),
    })
  }

  const person = cleaned.value
  const sql = getDb()

  // Dubblettkoll: samma namn (nästan) = samma person. Vi säger nej i
  // stället för att skapa en dubblett - dubblettpanelen finns för att
  // hantera de oundvikliga fallen.
  const [existing] = await sql<{ id: string; full_name: string }[]>`
    select p.id, p.full_name
      from person p
     where similarity(p.normalized_name, fn_normalize(${person.full_name})) >= 0.92
     order by similarity(p.normalized_name, fn_normalize(${person.full_name})) desc
     limit 1
  `
  if (existing) {
    throw createError({
      statusCode: 409,
      statusMessage: 'Finns redan',
      message: `${existing.full_name} finns redan i registret.`,
      data: { existing_id: existing.id },
    })
  }

  // Organisationen kan vara ny - då skapas den, annars återanvänds den
  // som finns (normalized_name är unik).
  let organizationId: string | null = null
  if (person.organization) {
    const [org] = await sql<{ id: string }[]>`
      insert into organization (name, normalized_name)
      values (${person.organization}, fn_normalize(${person.organization}))
      on conflict (normalized_name) do update
        set name = excluded.name,
            updated_at = now()
      returning id
    `
    organizationId = org?.id ?? null
  }

  const { given, family } = splitName(person.full_name)

  const [created] = await sql<{ id: string }[]>`
    insert into person
      (full_name, normalized_name, given_name, family_name, title, seniority,
       organization_id, location, email, phone, linkedin_slug, notes,
       data_confidence, contact_state, extra)
    values
      (${person.full_name}, fn_normalize(${person.full_name}), ${given || null},
       ${family || null}, ${person.title}, ${person.seniority},
       ${organizationId}, ${person.location}, ${person.email}, ${person.phone},
       ${person.linkedin_slug}, ${person.notes},
       'medium', 'lead', ${sql.json({ added_manually: true })})
    returning id
  `

  if (!created) {
    throw createError({
      statusCode: 500,
      statusMessage: 'Kunde inte spara',
      message: 'Personen kunde inte skapas.',
    })
  }

  const personId = created.id

  // En aktuell anställning, så att CV:t inte är tomt. Uppgifterna kommer
  // från en människa - därför "medium" på konfidensen, inte "high".
  if (person.title || organizationId) {
    await sql`
      insert into person_employment
        (person_id, organization_id, title, is_current, employment_type, confidence)
      values (${personId}, ${organizationId}, ${person.title}, true, 'employment', 'medium')
    `
  }

  // Kompetenser - nya taggar skapas här, gamla återanvänds.
  for (const tag of person.competences) {
    await sql`
      insert into competence (tag) values (${tag})
      on conflict (tag) do nothing
    `
    await sql`
      insert into person_competence (person_id, competence_id)
      select ${personId}, c.id from competence c where c.tag = ${tag}
      on conflict (person_id, competence_id) do nothing
    `
  }

  // Källan säger varför personen finns: manuellt tillagd, inte importerad.
  await sql`
    insert into source (url, title, kind, note)
    values (${`manual://person/${personId}`}, 'Tillagd manuellt i appen', 'manual',
            'Personen lades in manuellt, inte via YAML-importen.')
    on conflict (url) do nothing
  `
  const [manualSource] = await sql<{ id: string }[]>`
    select id from source where url = ${`manual://person/${personId}`}
  `
  if (manualSource) {
    await sql`
      insert into person_source (person_id, source_id)
      values (${personId}, ${manualSource.id})
      on conflict (person_id, source_id) do nothing
    `
  }

  return { ok: true, id: personId }
})
