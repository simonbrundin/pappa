import { getDb } from '../utils/db'
import { isMissingSchema } from '../utils/schema'

export interface MyContactRow {
  id: string
  person_id: string | null
  name: string
  organization: string | null
  title: string | null
  strength: number
  relation_type: string | null
  note: string | null
  owner_name: string | null
  updated_by: string | null
  updated_at: string | null
}

export interface MyContactLinkRow {
  id: string
  contact_id: string
  person_id: string
  person_full_name: string
  person_organization: string | null
  strength: number
  note: string | null
}

/**
 * Min kontaktlista - personer jag känner.
 *
 * Läsning kräver ingen inloggning, precis som resten av personregistret.
 * En kontakt kan vara en kandidat (då sätts person_id - samma person,
 * samma nod i grafen) eller någon utanför registret.
 */
export default defineEventHandler(async () => {
  const sql = getDb()

  try {
    const contacts = await sql<MyContactRow[]>`
      select id, person_id, name, organization, title, strength,
             relation_type, note, owner_name, updated_by,
             updated_at::text as updated_at
        from my_contact
       order by strength desc, name
    `

    const links = await sql<MyContactLinkRow[]>`
      select l.id, l.contact_id, l.person_id,
             p.full_name as person_full_name,
             o.name as person_organization,
             l.strength, l.note
        from my_contact_relation l
        join person p on p.id = l.person_id
        left join organization o on o.id = p.organization_id
       order by l.strength desc, p.full_name
    `

    const byContact = new Map<string, MyContactLinkRow[]>()
    for (const link of links) {
      const list = byContact.get(link.contact_id) ?? []
      list.push(link)
      byContact.set(link.contact_id, list)
    }

    return contacts.map(contact => ({
      ...contact,
      links: byContact.get(contact.id) ?? [],
    }))
  } catch (err) {
    if (isMissingSchema(err)) return []
    throw err
  }
})
