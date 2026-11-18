import type { RelationEditorsResponse } from '#shared/types/people'
import { SELF_ACTOR_NAME, SELF_PERSON_ID, findEditor } from '#shared/utils/relations'

/**
 * Den fasta identiteten för relationer.
 *
 * Appen har en relationsägare i den här installationen: Michael Brundin.
 * Det finns därför inget användarval i UI:t. Rollen hämtas fortfarande från
 * relation_editor på servern, medan person-id:t är stabilt i grafen.
 */
export function useRelationActor() {
  const actorName = computed(() => SELF_ACTOR_NAME)

  const { data, refresh } = useFetch<RelationEditorsResponse>('/api/relation-editors', {
    key: 'relation-editors',
    default: (): RelationEditorsResponse => ({ editors: [] }),
  })

  const editors = computed(() => data.value?.editors ?? [])
  const activeEditors = computed(() => editors.value.filter(e => e.active))

  const actor = computed(() => {
    const found = findEditor(activeEditors.value, SELF_ACTOR_NAME)
    return {
      name: SELF_ACTOR_NAME,
      // Rollen hämtas ur redigerarlistan. Saknas den (t.ex. ett API-fel)
      // faller vi tillbaka på den lägsta rollen - servern avgör ändå vad
      // som får skrivas, så en felaktig roll här ger inte mer rättigheter.
      role: found?.role ?? 'editor',
      // Person-id:t är fast: jag är noden "00000000-0000-4000-8000-000000000001"
      // i grafen, oavsett vad redigerarlistan säger.
      person_id: SELF_PERSON_ID,
    }
  })

  return { actorName, actor, editors: activeEditors, allEditors: editors, refresh }
}
