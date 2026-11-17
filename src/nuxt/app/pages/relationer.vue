<script setup lang="ts">
import type { RelationEditor } from '#shared/types/people'
import { MAX_STRENGTH, strengthBand } from '#shared/utils/relations'

/**
 * Översikt över alla relationer - "vem känner vem".
 *
 * Frågan som sidan svarar på är "var ser jag alla mina relationer?".
 * Därför är filtret personen, inte kandidaten: välj vem du är i
 * redigerarlistan och se relationerna DU har lagt in - plus de
 * gemensamma, som ingen äger.
 *
 * Relationerna är symmetriska, så varje par syns en gång.
 */
interface RelationRow {
  person_id: string
  related_person_id: string
  strength: number
  relation_type: string | null
  note: string | null
  owner_name: string | null
  updated_by: string | null
  updated_at: string | null
  person_full_name: string
  person_organization: string | null
  related_full_name: string
  related_title: string | null
  related_organization: string | null
}

const { data, status, refresh } = useFetch<RelationRow[]>('/api/relations', {
  key: 'relations',
  default: (): RelationRow[] => [],
})

/** Vem är jag? - samma val som i relationsdialogen. */
const { actorName, actor, editors } = useRelationActor()

/** Vilka relationer visas: mina, gemensamma eller alla. */
type Filter = 'mina' | 'gemensamma' | 'alla'

// Först visas allt - sidan ska inte vara tom när man kommer in. Väljer
// man sig själv i listan hoppar vyn till "Mina", eftersom det är det
// man nästan alltid är ute efter.
const filter = ref<Filter>('alla')

watch(actorName, (name, previous) => {
  if (name && name !== previous) filter.value = 'mina'
})

const search = ref('')

/** Dialogen för att lägga till ett nytt par. */
const showCreator = ref(false)

/** Vilken vy: relationerna mellan kandidater, eller min kontaktlista. */
type View = 'relationer' | 'kontakter'
const view = ref<View>('relationer')

const relations = computed(() => data.value ?? [])

/**
 * Ägandet ligger på PARET, så "mina" är relationer där ägaren är jag.
 * Relationer utan ägare är gemensamma - de tillhör ingen, så de syns
 * i sitt eget filter.
 */
const filtered = computed(() => {
  const term = search.value.trim().toLowerCase()

  return relations.value
    .filter(r => {
      if (filter.value === 'mina') {
        return !!actor.value && r.owner_name === actor.value.name
      }
      if (filter.value === 'gemensamma') return !r.owner_name
      return true
    })
    .filter(r => {
      if (!term) return true
      return [
        r.person_full_name,
        r.person_organization,
        r.related_full_name,
        r.related_organization,
        r.relation_type,
        r.note,
        r.owner_name,
      ]
        .filter(Boolean)
        .some(field => String(field).toLowerCase().includes(term))
    })
    .sort((a, b) => b.strength - a.strength || a.person_full_name.localeCompare(b.person_full_name))
})

/** Antal per filter - visar direkt om "Mina" är tomt. */
const counts = computed(() => {
  const mine = actor.value
    ? relations.value.filter(r => r.owner_name === actor.value!.name).length
    : 0
  const shared = relations.value.filter(r => !r.owner_name).length
  return { mine, shared, all: relations.value.length }
})

/** Andra ägare - grupperar "allt"-vyn per ägare. */
const owners = computed<RelationEditor[]>(() => {
  const names = new Map<string, RelationEditor>()
  for (const editor of editors.value) names.set(editor.name, editor)
  for (const relation of relations.value) {
    if (!relation.owner_name) continue
    if (!names.has(relation.owner_name)) {
      names.set(relation.owner_name, {
        id: relation.owner_name,
        name: relation.owner_name,
        role: 'editor',
        active: true,
      })
    }
  }
  return [...names.values()].sort((a, b) => a.name.localeCompare(b.name))
})

function dots(value: number): string {
  return '●'.repeat(value) + '○'.repeat(MAX_STRENGTH - value)
}

/** Ändrad av vem, och när. */
function changedBy(relation: RelationRow): string | null {
  if (!relation.updated_by) return null
  const when = relation.updated_at ? relation.updated_at.slice(0, 10) : null
  return when ? `${relation.updated_by} · ${when}` : relation.updated_by
}

/** Öppna kandidatens detaljvy. */
function openPerson(id: string) {
  navigateTo({ path: '/personer', query: { person: id } })
}

useHead({ title: 'Pappa – Relationer' })
</script>

<template>
  <div class="mx-auto max-w-[80rem] px-5 py-10 sm:px-8">
    <header class="mb-6 space-y-4">
      <div class="flex flex-wrap items-center gap-3">
        <span
          class="grid size-10 place-items-center rounded-xl bg-gradient-to-br from-brand-500 to-mint-400 text-lg font-bold text-ink-950 shadow-lg shadow-brand-500/25"
        >
          💞
        </span>
        <div>
          <h1 class="text-2xl font-semibold tracking-tight text-white sm:text-3xl">Relationer</h1>
          <p class="text-sm text-ink-400">
            {{ relations.length }} par · {{ counts.mine }} ägda av dig · {{ counts.shared }} gemensamma
          </p>
        </div>

        <label class="ml-auto flex items-center gap-2 text-sm text-ink-300">
          <span>Redigerar som</span>
          <select
            v-model="actorName"
            class="rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2 text-sm text-ink-100 focus:border-brand-500 focus:outline-none"
          >
            <option value="">Välj dig…</option>
            <option v-for="editor in editors" :key="editor.id" :value="editor.name">
              {{ editor.name }} ({{ editor.role === 'lead' ? 'chef' : 'redigerare' }})
            </option>
          </select>
        </label>

        <button
          type="button"
          class="rounded-lg bg-brand-500 px-3 py-1.5 text-xs font-medium text-white transition hover:bg-brand-600"
          @click="showCreator = true"
        >
          ＋ Lägg till relation
        </button>

        <button
          type="button"
          class="rounded-lg border border-white/10 px-3 py-1.5 text-xs text-ink-300 transition hover:border-brand-500/50 hover:text-white"
          @click="refresh()"
        >
          ↻ Uppdatera
        </button>
      </div>

      <!-- Vyer -->
      <div class="flex flex-wrap items-center gap-2 border-b border-white/8 pb-3">
        <button
          v-for="option in ([['relationer', 'Relationer'], ['kontakter', 'Personer jag känner']] as [View, string][])"
          :key="option[0]"
          type="button"
          class="rounded-lg px-3 py-1.5 text-xs transition"
          :class="
            view === option[0]
              ? 'bg-brand-500 text-white'
              : 'border border-white/10 text-ink-300 hover:border-brand-500/50 hover:text-white'
          "
          @click="view = option[0]"
        >
          {{ option[1] }}
        </button>
      </div>

      <!-- Filter -->
      <div v-if="view === 'relationer'" class="flex flex-wrap items-center gap-2">
        <button
          v-for="option in (['mina', 'gemensamma', 'alla'] as Filter[])"
          :key="option"
          type="button"
          class="rounded-lg px-3 py-1.5 text-xs transition"
          :class="
            filter === option
              ? 'bg-brand-500 text-white'
              : 'border border-white/10 text-ink-300 hover:border-brand-500/50 hover:text-white'
          "
          @click="filter = option"
        >
          {{ option === 'mina' ? 'Mina' : option === 'gemensamma' ? 'Gemensamma' : 'Alla' }}
          <span class="opacity-70">
            ({{ option === 'mina' ? counts.mine : option === 'gemensamma' ? counts.shared : counts.all }})
          </span>
        </button>

        <input
          v-model="search"
          type="search"
          placeholder="Sök person, organisation, typ..."
          class="ml-auto w-full max-w-xs rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2 text-sm text-white placeholder:text-ink-400 focus:border-brand-500 focus:outline-none"
        />
      </div>

      <p v-if="view === 'relationer' && filter === 'mina' && !actor" class="text-xs text-amber-soft">
        Välj vem du är ovan för att se dina egna relationer. Utan val visas inget.
      </p>
      <p v-else-if="view === 'relationer' && filter === 'mina' && actor && counts.mine === 0" class="text-xs text-ink-400">
        Du har inga egna relationer ännu. Lägg in en från ett kandidatkort (💞 n kända)
        eller via <NuxtLink to="/personer" class="underline">Personer</NuxtLink>.
      </p>
    </header>

    <!-- Min kontaktlista -->
    <ContactsPanel v-if="view === 'kontakter'" @changed="refresh()" />

    <ul v-else class="space-y-2">
      <li
        v-for="relation in filtered"
        :key="`${relation.person_id}-${relation.related_person_id}`"
        class="rounded-xl bg-white/5 px-4 py-3"
      >
        <div class="flex flex-wrap items-baseline gap-x-3 gap-y-1">
          <button
            type="button"
            class="font-medium text-brand-400 underline decoration-dotted underline-offset-2 hover:text-white"
            @click="openPerson(relation.person_id)"
          >
            {{ relation.person_full_name }}
          </button>
          <span class="text-ink-500">↔</span>
          <button
            type="button"
            class="font-medium text-brand-400 underline decoration-dotted underline-offset-2 hover:text-white"
            @click="openPerson(relation.related_person_id)"
          >
            {{ relation.related_full_name }}
          </button>
          <span v-if="relation.related_title" class="text-xs text-ink-400">
            {{ relation.related_title }}
          </span>
          <span v-if="relation.relation_type" class="chip text-[11px]">
            {{ relation.relation_type }}
          </span>
          <span class="ml-auto text-xs text-ink-400" :title="`Styrka ${relation.strength}/${MAX_STRENGTH} - ${strengthBand(relation.strength)}`">
            {{ dots(relation.strength) }}
            <span class="ml-1 tabular-nums">{{ relation.strength }}/{{ MAX_STRENGTH }}</span>
          </span>
        </div>

        <div class="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-ink-400">
          <span v-if="relation.person_organization">{{ relation.person_organization }}</span>
          <span v-if="relation.note" class="text-ink-500">{{ relation.note }}</span>
          <span class="chip text-[11px]" title="Vem som lade in relationen">
            {{ relation.owner_name ? `ägs av ${relation.owner_name}` : 'gemensam' }}
          </span>
          <span v-if="changedBy(relation)" class="text-ink-500">ändrad av {{ changedBy(relation) }}</span>
        </div>
      </li>
      <li v-if="!filtered.length" class="rounded-xl bg-white/5 px-4 py-6 text-center text-sm text-ink-400">
        Inga relationer att visa.
      </li>
    </ul>

    <!-- Ägare -->
    <section v-if="view === 'relationer' && filter === 'alla' && owners.length" class="mt-8 border-t border-white/8 pt-4">
      <h2 class="text-xs uppercase tracking-wide text-ink-500">Ägare</h2>
      <ul class="mt-2 flex flex-wrap gap-2 text-xs">
        <li v-for="owner in owners" :key="owner.id" class="rounded-lg bg-white/5 px-2 py-1 text-ink-200">
          {{ owner.name }}
          <span class="text-ink-500">
            ({{ relations.filter(r => r.owner_name === owner.name).length }})
          </span>
        </li>
        <li class="rounded-lg bg-white/5 px-2 py-1 text-ink-300">
          gemensamma
          <span class="text-ink-500">({{ counts.shared }})</span>
        </li>
      </ul>
    </section>

    <p v-if="status === 'pending'" class="mt-6 text-sm text-ink-400">Laddar…</p>

    <!-- Lägg till ett nytt par -->
    <RelationDialog
      v-if="showCreator"
      :person="null"
      @close="showCreator = false"
      @changed="refresh()"
    />
  </div>
</template>
