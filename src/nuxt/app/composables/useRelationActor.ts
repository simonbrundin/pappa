import type { RelationEditorsResponse } from '#shared/types/people'
import { findEditor } from '#shared/utils/relations'

/**
 * Vem är jag? - identiteten för den som redigerar relationer.
 *
 * Appen har ingen användarinloggning (samma modell som rörare och grundare
 * i pipen), så man väljer sitt namn ur redigerarlistan. Namnet sparas som
 * ägare när relationen skapas, och rollen hämtas alltid från servern.
 *
 * Valet ligger i useState, så det följer med mellan sidor i webbläsaren.
 */
export function useRelationActor() {
  const actorName = useState<string>('pappa-relation-actor', () => '')

  const { data, refresh } = useFetch<RelationEditorsResponse>('/api/relation-editors', {
    key: 'relation-editors',
    default: (): RelationEditorsResponse => ({ editors: [] }),
  })

  const editors = computed(() => data.value?.editors ?? [])
  /** Bara aktiva kan redigera - en avstängd redigerare ska inte kunna skriva. */
  const activeEditors = computed(() => editors.value.filter(e => e.active))

  const actor = computed(() => {
    const found = findEditor(activeEditors.value, actorName.value)
    return found ? { name: found.name, role: found.role } : null
  })

  return { actorName, actor, editors: activeEditors, allEditors: editors, refresh }
}
