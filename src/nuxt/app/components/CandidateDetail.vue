<script setup lang="ts">
import type { MyContact, Person } from '#shared/types/people'
import { formatDate } from '#shared/utils/potential'
import { formatMonths, formatPeriod } from '#shared/utils/people'
import {
  MAX_STRENGTH,
  buildRelationIndex,
  findMutualConnections,
  findMyPaths,
} from '#shared/utils/relations'

/**
 * Detaljvyn för en kandidat.
 *
 * Allt om personen på ett ställe - plus det som gör relationerna
 * användbara: **vägarna**. "Kandidaten känner Z, och Z känner B" är en
 * introduktion att gå via; "kandidaten känner Z" ensam är bara ett namn.
 */
const props = defineProps<{ person: Person | null; people: Person[] }>()

const emit = defineEmits<{
  close: []
  changed: []
  select: [person: Person]
  'edit-relations': [person: Person]
}>()

/** Indexet byggs en gång per people-lista - grafen ändras inte per öppning. */
const index = computed(() => buildRelationIndex(props.people))

/** Andra kandidater som kan nås via en gemensam kontakt. */
const mutuals = computed(() => {
  if (!props.person) return []
  return findMutualConnections(props.person.id, props.people, index.value)
})

/**
 * Min kontaktlista - personer jag känner.
 *
 * Det är min egen nod i grafen. Utan den svarar relationerna bara på
 * "vem känner vem bland kandidaterna" - inte på "vem kan jag nå?".
 */
const { data: contactsData } = useFetch<MyContact[]>('/api/my-contacts', {
  key: 'my-contacts',
  default: (): MyContact[] => [],
})

const myContacts = computed(() => contactsData.value ?? [])

/** Namn per person-id - vägarna ska visas i klartext. */
const personNames = computed(
  () => new Map(props.people.map(p => [p.id, p.full_name])),
)

/** Vagar från mig till den här kandidaten. */
const myPaths = computed(() => {
  if (!props.person) return []
  return findMyPaths(myContacts.value, props.person.id, index.value, personNames.value)
})

/** Initials, samma sätt som på personkortet. */
const initials = computed(() =>
  (props.person?.full_name ?? '')
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map(part => part[0]?.toUpperCase() ?? '')
    .join(''),
)

/** Deterministisk gradient per person - samma som på kortet. */
const hue = computed(() => {
  const text = props.person?.external_id || props.person?.full_name || ''
  let hash = 0
  for (let i = 0; i < text.length; i++) hash = (hash * 31 + text.charCodeAt(i)) % 360
  return hash
})

const stageLabel: Record<string, string> = {
  sourced: '🔍 Sökt',
  teams_check: '🪪 Teams-koll',
  review: '👍 Granskning',
  contacted: '✉️ Kontaktad',
  lunch: '🍽️ Lunch',
  paper: '🥂 Kritat papper',
  hired: '✅ Anställd',
  dropped: '🚫 Bortfall',
}

const kindLabel: Record<string, string> = {
  consultancy: 'Konsult',
  public_sector: 'Offentlig',
  industry: 'Privat',
  academia: 'Akademi',
  vendor: 'Leverantör',
  other: 'Övrigt',
}

const employmentTypeLabel: Record<string, string> = {
  employment: 'Anställd',
  freelance: 'Frilans',
  consultant: 'Konsult',
  project: 'Projekt',
  education: 'Utbildning',
}

function strengthDots(value: number): string {
  return '●'.repeat(value) + '○'.repeat(MAX_STRENGTH - value)
}

/**
 * Vem mer känner en given person? En kontakt kan ju kännas av flera
 * kandidater - och det är just de vägarna som intressant.
 *
 * Räknas fram en gång per lista - grafen är densamma för hela vyn.
 */
const alsoKnown = computed(() => {
  const map = new Map<string, Person[]>()
  for (const person of props.people) {
    for (const [contactId] of index.value.get(person.id) ?? []) {
      const list = map.get(contactId) ?? []
      if (!list.some(p => p.id === person.id)) list.push(person)
      map.set(contactId, list)
    }
  }
  return map
})

/** Personer som kandidaten känner direkt - de är inte "introduktioner". */
const directIds = computed(() => {
  const ids = new Set<string>()
  const person = props.person
  if (!person) return ids
  for (const relation of person.relations ?? []) {
    ids.add(relation.person_id === person.id ? relation.related_person_id : relation.person_id)
  }
  return ids
})

/**
 * Vägarna som är riktiga introductioner - kandidater du INTE känner
 * direkt, men som kan nås via en gemensam kontakt.
 */
const introductions = computed(() =>
  mutuals.value.filter(m => !directIds.value.has(m.person_id)),
)

/**
 * Introduktionerna först - de kandidaterna känner du inte, och det är
 * dem vägarna är till för. Sedan de som känner dig direkt.
 */
const sortedMutuals = computed(() => [
  ...introductions.value,
  ...mutuals.value.filter(m => directIds.value.has(m.person_id)),
])

/** Andra kandidater som känner kontakten (utan personen själv). */
function alsoKnownBy(contactId: string): Person[] {
  return (alsoKnown.value.get(contactId) ?? []).filter(p => p.id !== props.person?.id)
}

/** Gå vidare till en annan kandidat i samma vy. */
function select(personId: string) {
  const target = props.people.find(p => p.id === personId)
  if (target) emit('select', target)
}

const person = computed(() => props.person)
</script>

<template>
  <div
    v-if="person"
    class="fixed inset-0 z-50 overflow-y-auto bg-ink-950/80 p-4"
    @click.self="emit('close')"
  >
    <div class="card mx-auto my-4 max-w-3xl space-y-5 p-6">
      <!-- Huvud -->
      <header class="flex flex-wrap items-start gap-4">
        <div
          class="grid size-14 shrink-0 place-items-center rounded-xl text-lg font-semibold text-white shadow-inner"
          :style="{
            backgroundImage: `linear-gradient(135deg, hsl(${hue} 70% 45%), hsl(${(hue + 40) % 360} 75% 38%))`,
          }"
        >
          {{ initials }}
        </div>

        <div class="min-w-0 flex-1">
          <h2 class="text-xl font-semibold text-white">{{ person.full_name }}</h2>
          <p class="text-sm text-ink-300">
            {{ person.title || '—' }}
            <span v-if="person.seniority" class="text-ink-400">· {{ person.seniority }}</span>
          </p>
          <p class="text-sm text-ink-400">
            {{ person.organization || 'Okänd organisation' }}
            <span v-if="person.organization_kind" class="text-ink-500">
              ({{ kindLabel[person.organization_kind] || person.organization_kind }})
            </span>
            <span v-if="person.location" class="text-ink-500">· {{ person.location }}</span>
          </p>
        </div>

        <button
          type="button"
          class="rounded-lg border border-white/10 px-3 py-1.5 text-xs text-ink-300 transition hover:border-white/30 hover:text-white"
          @click="emit('close')"
        >
          ✕ Stäng
        </button>
      </header>

      <!-- Fakta + chips -->
      <div class="flex flex-wrap items-center gap-2">
        <span class="chip" :title="`Datakonfidens: ${person.data_confidence ?? 'okänt'}`">
          konfidens: {{ person.data_confidence || 'okänt' }}
        </span>
        <span v-if="person.it_experience_years !== null" class="chip">
          {{ person.it_experience_years }}+ år i IT
          <span v-if="person.it_experience_basis === 'seniority'" class="text-ink-400">(uppskattat)</span>
        </span>
        <span v-if="person.documented_months > 0" class="chip">
          {{ formatMonths(person.documented_months) }} dokumenterat
        </span>
        <span v-if="person.available_from" class="chip">
          tillgänglig från {{ person.available_from }}
        </span>
        <span v-if="!person.is_potential" class="chip border-amber-soft/30 bg-amber-soft/10 text-amber-soft">
          ⏸ inte aktuell nu
        </span>
        <span v-for="stage in person.pipeline_stages ?? []" :key="stage" class="chip border-brand-500/40 bg-brand-500/15 text-white">
          {{ stageLabel[stage] ?? stage }}
        </span>
        <span v-for="role in person.pipeline_roles ?? []" :key="role" class="chip">{{ role }}</span>
      </div>

      <ul v-if="person.competences?.length" class="flex flex-wrap gap-1.5">
        <li v-for="competence in person.competences" :key="competence" class="chip">
          {{ competence }}
        </li>
      </ul>

      <!-- Relationer -->
      <section class="space-y-2">
        <div class="flex items-center gap-2">
          <h3 class="text-xs uppercase tracking-wide text-ink-500">
            Känner ({{ person.relations?.length ?? 0 }})
          </h3>
          <button
            type="button"
            class="rounded-lg bg-white/5 px-2 py-1 text-[11px] text-ink-300 transition hover:bg-brand-500/20 hover:text-white"
            @click="emit('edit-relations', person)"
          >
            💞 Redigera
          </button>
        </div>

        <p v-if="!person.relations?.length" class="text-sm text-ink-400">
          Inga relationer registrerade - den kandidaten känner ingen annan i registret.
        </p>

        <ul class="space-y-2">
          <li
            v-for="relation in person.relations ?? []"
            :key="`${relation.person_id}-${relation.related_person_id}`"
            class="rounded-lg bg-white/5 px-3 py-2"
          >
            <div class="flex flex-wrap items-baseline gap-x-2">
              <button
                type="button"
                class="font-medium text-brand-400 underline decoration-dotted underline-offset-2 hover:text-white"
                @click="select(relation.person_id === person.id ? relation.related_person_id : relation.person_id)"
              >
                {{ relation.related_full_name }}
              </button>
              <span v-if="relation.related_organization" class="text-xs text-ink-400">
                {{ relation.related_organization }}
              </span>
              <span v-if="relation.relation_type" class="chip text-[11px]">
                {{ relation.relation_type }}
              </span>
              <span class="chip text-[11px]" title="Vem som lade in relationen">
                {{ relation.owner_name ? `ägs av ${relation.owner_name}` : 'gemensam' }}
              </span>
              <span class="ml-auto text-xs text-ink-400" :title="`Styrka ${relation.strength}/${MAX_STRENGTH}`">
                {{ strengthDots(relation.strength) }}
                <span class="ml-1 tabular-nums">{{ relation.strength }}/{{ MAX_STRENGTH }}</span>
              </span>
            </div>
            <p v-if="relation.note" class="mt-0.5 text-[11px] text-ink-500">{{ relation.note }}</p>
            <p v-if="relation.updated_by" class="mt-0.5 text-[11px] text-ink-500">
              ändrad av {{ relation.updated_by
              }}{{ relation.updated_at ? `, ${relation.updated_at.slice(0, 10)}` : '' }}
            </p>

            <!-- Vem mer känner samma person - det är vägarna som hjälper. -->
            <p
              v-if="alsoKnownBy(relation.person_id === person.id ? relation.related_person_id : relation.person_id).length"
              class="mt-1 text-[11px] text-ink-500"
            >
              känns också av
              <template v-for="(other, i) in alsoKnownBy(relation.person_id === person.id ? relation.related_person_id : relation.person_id)" :key="other.id">
                <span v-if="i > 0">, </span><span class="text-ink-300">{{ other.full_name }}</span>
              </template>
            </p>          </li>
        </ul>
      </section>

      <!-- Mina vägar - från mig till kandidaten -->
      <section v-if="myPaths.length" class="space-y-2">
        <h3 class="text-xs uppercase tracking-wide text-ink-500">
          Nåbar via dig ({{ myPaths.length }})
        </h3>
        <p class="text-[11px] text-ink-500">
          Vagar från dig till {{ person.full_name }} - en kontakt du känner,
          och vad hon eller han känner.
        </p>
        <ul class="space-y-1">
          <li
            v-for="path in myPaths"
            :key="`${path.contact_id}-${path.kind}`"
            class="flex flex-wrap items-baseline gap-x-2 text-sm text-ink-200"
          >
            <span class="text-ink-100">{{ path.contact_name }}</span>
            <span class="text-ink-500">→</span>
            <span>{{ person.full_name }}</span>
            <span class="text-xs text-ink-400" :title="`Styrka ${path.strength}/${MAX_STRENGTH}`">
              {{ strengthDots(path.strength) }}
              <span class="ml-1 tabular-nums">{{ path.strength }}/{{ MAX_STRENGTH }}</span>
            </span>
            <span class="chip text-[11px]">
              {{ path.kind === 'direkt' ? 'du känner henne' : path.kind === 'kontakt' ? 'kontakt' : 'via kandidat' }}
            </span>
          </li>
        </ul>
      </section>

      <!-- Gemensamma vägar -->
      <section class="space-y-2">
        <h3 class="text-xs uppercase tracking-wide text-ink-500">
          Gemensamma vägar ({{ mutuals.length }})
        </h3>
        <p class="text-[11px] text-ink-500">
          Andra kandidater som delar en kontakt med {{ person.full_name }}. En väg är en
          introduktion att gå via - <span class="text-ink-300">kan nås via</span> betyder
          att du inte känner kandidaten direkt.
        </p>

        <p v-if="!mutuals.length" class="text-sm text-ink-400">
          Ingen annan kandidat delar en kontakt med {{ person.full_name }}. En gemensam
          kontakt är det snabbaste sättet att nå en kandidat man inte känner.
        </p>

        <ul class="space-y-2">
          <li
            v-for="mutual in sortedMutuals"
            :key="mutual.person_id"
            class="rounded-lg bg-white/5 px-3 py-2"
          >
            <div class="flex flex-wrap items-baseline gap-x-2">
              <button
                type="button"
                class="font-medium text-brand-400 underline decoration-dotted underline-offset-2 hover:text-white"
                @click="select(mutual.person_id)"
              >
                {{ mutual.full_name }}
              </button>
              <span v-if="mutual.organization" class="text-xs text-ink-400">
                {{ mutual.organization }}
              </span>
              <span v-if="mutual.title" class="text-xs text-ink-500">{{ mutual.title }}</span>
              <span
                v-if="!directIds.has(mutual.person_id)"
                class="chip border-mint-400/40 bg-mint-400/15 text-mint-400"
                title="Du känner inte kandidaten direkt - kontakten är vägen dit"
              >
                kan nås via
              </span>
              <span
                v-else
                class="chip"
                title="Kandidaten känner dig direkt - vägen är ett extra sätt att nå dem"
              >
                känner dig direkt
              </span>
              <span
                class="ml-auto text-xs text-ink-400"
                :title="`Vägens styrka: ${mutual.best_strength}/${MAX_STRENGTH}`"
              >
                {{ strengthDots(mutual.best_strength) }}
                <span class="ml-1 tabular-nums">{{ mutual.best_strength }}/{{ MAX_STRENGTH }}</span>
              </span>
            </div>

            <ul class="mt-1 space-y-0.5">
              <li v-for="contact in mutual.shared" :key="contact.person_id" class="text-[11px] text-ink-500">
                via <span class="text-ink-300">{{ contact.full_name }}</span>
                <span v-if="contact.organization" class="text-ink-500"> ({{ contact.organization }})</span>
                — {{ contact.strength }} hos dig, {{ contact.other_strength }} hos
                {{ contact.full_name.split(' ')[0] }}
              </li>
            </ul>
          </li>
        </ul>
      </section>

      <!-- Anställningshistorik -->
      <section v-if="person.cv?.length" class="space-y-2">
        <h3 class="text-xs uppercase tracking-wide text-ink-500">Anställningshistorik</h3>
        <ul class="space-y-2">
          <li v-for="(entry, i) in person.cv" :key="entry.ref ?? `${entry.title}-${i}`" class="rounded-lg bg-white/5 px-3 py-2">
            <div class="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
              <span class="font-medium text-ink-100">{{ entry.title || entry.organization || 'Okänd roll' }}</span>
              <span v-if="entry.title && entry.organization" class="text-ink-400">{{ entry.organization }}</span>
              <span class="ml-auto tabular-nums text-ink-500">
                {{ formatPeriod(entry) }} · {{ formatMonths(entry.months) }}
              </span>
            </div>
            <div class="mt-1 flex flex-wrap items-center gap-1.5 text-[11px]">
              <span v-if="entry.employment_type" class="text-ink-500">
                {{ employmentTypeLabel[entry.employment_type] ?? entry.employment_type }}
              </span>
              <span v-if="entry.is_current" class="text-mint-400">Pågående</span>
              <span v-if="entry.confidence === 'low'" class="text-amber-soft">osäker</span>
              <span v-for="tag in entry.stack" :key="tag" class="chip">{{ tag }}</span>
              <a
                v-if="entry.source_url"
                :href="entry.source_url"
                target="_blank"
                rel="noopener noreferrer"
                class="text-brand-400/90 hover:underline"
              >källa</a>
            </div>
            <p v-if="entry.note" class="mt-1 text-[11px] text-ink-500">{{ entry.note }}</p>
          </li>
        </ul>
      </section>

      <!-- Källor + kontakt -->
      <section class="space-y-2 border-t border-white/8 pt-4">
        <div class="flex flex-wrap items-center gap-3 text-xs text-ink-400">
          <span>
            {{ person.source_count }} {{ person.source_count === 1 ? 'källa' : 'källor' }}
            <template v-if="person.retention_until"> · sparas till {{ formatDate(person.retention_until) }}</template>
          </span>
          <a
            v-if="person.contact_published && !person.do_not_contact && person.email"
            :href="`mailto:${person.email}`"
            class="rounded-lg bg-brand-500/15 px-2.5 py-1.5 font-medium text-brand-400 transition hover:bg-brand-500/25"
          >
            ✉ {{ person.email }}
          </a>
          <span v-else-if="person.do_not_contact" class="rounded-lg bg-rose-soft/10 px-2.5 py-1.5 text-rose-soft">
            Ingen kontakt
          </span>
          <span v-else class="rounded-lg bg-white/5 px-2.5 py-1.5">Kontaktuppgifter ej publicerade</span>
        </div>

        <ul v-if="person.source_urls?.length" class="space-y-1 text-xs">
          <li v-for="url in person.source_urls" :key="url" class="truncate">
            <a :href="url" target="_blank" rel="noopener noreferrer" class="text-brand-400/90 hover:underline">
              {{ url }}
            </a>
          </li>
        </ul>

        <p v-if="person.not_relevant_reason" class="text-xs text-amber-soft">
          Inte aktuell just nu: {{ person.not_relevant_reason }}
          <template v-if="person.potential_review_at"> · ses över {{ formatDate(person.potential_review_at) }}</template>
        </p>
      </section>
    </div>
  </div>
</template>
