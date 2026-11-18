import { getDb } from '../utils/db'
import { isMissingSchema, throwMissingSchema } from '../utils/schema'
import type { CvEntry, Person, PersonRelation } from '#shared/types/people'

export default defineEventHandler(async () => {
  const sql = getDb()

  let rows: Person[]
  try {
    rows = await sql<Person[]>`
    select
      p.id,
      p.external_id,
      p.full_name,
      p.title,
      p.seniority,
      o.name as organization,
      o.kind as organization_kind,
      p.location,
      p.location_confidence,
      p.data_confidence,
      p.email,
      p.phone,
      p.contact_published,
      p.contact_state,
      p.do_not_contact,
      p.retention_until,
      p.it_experience_years,
      p.it_experience_basis,
      p.available_from,
      p.spoken_languages,
      fn_documented_experience(p.id)::int as documented_months,
      (select count(*) from person_employment e where e.person_id = p.id)::int as employment_count,
      coalesce(
        (select array_agg(c.tag order by c.tag)
           from person_competence pc join competence c on c.id = pc.competence_id
          where pc.person_id = p.id),
        '{}'::text[]
      ) as competences,
      (select count(*) from person_source ps where ps.person_id = p.id)::int as source_count,
      coalesce(
        (select array_agg(s.url) from person_source ps join source s on s.id = ps.source_id
          where ps.person_id = p.id),
        '{}'::text[]
      ) as source_urls,
      p.linkedin_slug,
      -- Pool-status. En parkad kandidat kommer tillbaka automatiskt när
      -- datumet för genomgång har passerat - då ska hon kunna rekryteras
      -- igen. Beräknas här i stället för i databasen, så att listan är rätt
      -- direkt när datumet passerar utan att något behöver köras.
      (coalesce(p.is_potential, true)
        or (p.potential_review_at is not null and p.potential_review_at <= current_date))
        as is_potential,
      -- Sant om granskningsdatumet har passerat (kandidaten är tillbaka).
      (p.potential_review_at is not null and p.potential_review_at <= current_date)
        as review_passed,
      p.not_relevant_reason,
      p.potential_review_at::text as potential_review_at,
      coalesce(
        (select array_agg(distinct cp.stage::text)
           from candidate_pipeline cp where cp.person_id = p.id),
        '{}'::text[]
      ) as pipeline_stages,
      coalesce(
        (select array_agg(distinct cp.role_label)
           from candidate_pipeline cp where cp.person_id = p.id),
        '{}'::text[]
      ) as pipeline_roles
    from person p
    left join organization o on o.id = p.organization_id
    order by o.name nulls last, p.full_name
  `
  } catch (err) {
    // Pipeline-kolumnerna refererar tabeller som kan saknas före första
    // migreringen - då ska kandidaterna ändå gå att visa.
    if (isMissingSchema(err)) throwMissingSchema()
    throw err
  }

  // Anställningshistorik i CV-format: var, vad, hur länge.
  const cvRows = await sql<CvEntry[]>`
    select
      person_id,
      ref,
      title,
      organization,
      organization_kind,
      valid_from,
      valid_to,
      is_current,
      employment_type,
      confidence,
      stack,
      note,
      months,
      source_url,
      competences
    from v_cv
    order by person_id, is_current desc, valid_from desc nulls last
  `

  const cvByPerson = new Map<string, CvEntry[]>()
  for (const row of cvRows) {
    const list = cvByPerson.get(row.person_id) ?? []
    list.push(row)
    cvByPerson.set(row.person_id, list)
  }
  for (const person of rows) {
    person.cv = cvByPerson.get(person.id) ?? []
  }

  // Relationer - "känner varandra". Symmetriska par: samma rad gäller
  // åt båda hållen, så varje person får samma lista oavsett om man
  // tittar på "den ena" eller "den andra" i paret.
  type RelationRow = {
    person_id: string
    related_person_id: string
    strength: number
    relation_type: string | null
    note: string | null
    owner_name: string | null
    updated_by: string | null
    updated_at: string | null
    id: string
    a_name: string
    a_title: string | null
    a_org: string | null
    b_name: string
    b_title: string | null
    b_org: string | null
  }

  let relationRows: RelationRow[] = []
  try {
    relationRows = await sql<RelationRow[]>`
      select r.person_id,
             r.related_person_id,
             r.strength,
             r.relation_type,
             r.note,
             r.owner_name,
             r.updated_by,
             r.updated_at::text as updated_at,
             r.id,
             pa.full_name as a_name,
             pa.title as a_title,
             oa.name as a_org,
             pb.full_name as b_name,
             pb.title as b_title,
             ob.name as b_org
        from person_relation r
        join person pa on pa.id = r.person_id
        join person pb on pb.id = r.related_person_id
        left join organization oa on oa.id = pa.organization_id
        left join organization ob on ob.id = pb.organization_id
    `
  } catch (err) {
    // Före första migreringen finns tabellen inte - då är det bara
    // inga relationer än, inte ett fel.
    if (!isMissingSchema(err)) throw err
  }

  const relationsByPerson = new Map<string, PersonRelation[]>()
  for (const row of relationRows) {
    const push = (personId: string, relation: PersonRelation) => {
      const list = relationsByPerson.get(personId) ?? []
      list.push(relation)
      relationsByPerson.set(personId, list)
    }
    const base = {
      id: row.id,
      person_id: row.person_id,
      related_person_id: row.related_person_id,
      strength: row.strength,
      relation_type: row.relation_type,
      note: row.note,
      owner_name: row.owner_name,
      updated_by: row.updated_by,
      updated_at: row.updated_at,
    }
    push(row.person_id, {
      ...base,
      related_full_name: row.b_name,
      related_title: row.b_title,
      related_organization: row.b_org,
    })
    push(row.related_person_id, {
      ...base,
      related_full_name: row.a_name,
      related_title: row.a_title,
      related_organization: row.a_org,
    })
  }
  for (const person of rows) {
    person.relations = relationsByPerson.get(person.id) ?? []
  }

  // Kompetenser grupperade efter kategori - 107 taggar blir annars oläsligt.
  const competenceRows = await sql<{ tag: string; category: string | null }[]>`
    select c.tag, c.category
    from competence c
    where exists (select 1 from person_competence pc where pc.competence_id = c.id)
    order by c.category nulls last, c.tag
  `
  const competenceGroups: Record<string, string[]> = {}
  for (const row of competenceRows) {
    const key = row.category || 'övrigt'
    ;(competenceGroups[key] ??= []).push(row.tag)
  }

  const organizations = [...new Set(rows.map(r => r.organization).filter(Boolean))].sort()
  const competences = [...new Set(rows.flatMap(r => r.competences))].sort()
  const locations = [...new Set(rows.map(r => r.location).filter(Boolean))].sort()
  const seniorities = [...new Set(rows.map(r => r.seniority).filter(Boolean))].sort()
  const spokenLanguages = [
    ...new Set(rows.flatMap(r => r.spoken_languages ?? [])),
  ].sort()

  return {
    people: rows,
    facets: {
      organizations,
      competences,
      locations,
      seniorities,
      spokenLanguages,
      competenceGroups,
    },
    count: rows.length,
  }
})
