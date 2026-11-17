<script setup lang="ts">
import type { Person, PersonRelation } from '#shared/types/people'
import {
  MAX_STRENGTH,
  MIN_STRENGTH,
  RELATION_TYPES,
  normalizeRelationPair,
  strengthBand,
} from '#shared/utils/relations'

/**
 * Dialogen där man registrerar vem som känner vem.
 *
 * Relationen är symmetrisk - den visas för båda personerna, och det
 * räcker att skriva in den ena sidan. Skrivning kräver adminsession
 * (lösenordet sätts på /admin), precis som resten av databasen.
 */
const props = defineProps<{ person: Person | null }>()

const emit = defineEmits<{ close: []; changed: [] }>()

const { data, refresh } = usePeople()
const { authenticated: adminAuth, refresh: refreshAdmin } = useAdminSession()

const busy = ref(false)
const message = ref<{ tone: 'ok' | 'error'; text: string } | null>(null)

// --- ny relation -----------------------------------------------------------
const search = ref('')
const picked = ref<Person | null>(null)
const strength = ref(5)
const relationType = ref<string>('')
const note = ref('')

const people = computed(() => data.value?.people ?? [])

/** Relationer som redan finns - personen ska inte kunna läggas in igen. */
const existing = computed(() => props.person?.relations ?? [])

function alreadyRelated(otherId: string): boolean {
  const person = props.person
  if (!person) return false
  const [low, high] = normalizeRelationPair(person.id, otherId)
  return existing.value.some(r => {
    const [rl, rh] = normalizeRelationPair(r.person_id, r.related_person_id)
    return rl === low && rh === high
  })
}

/**
 * Möjliga personer att välja. Samma organisation kommer först - det är
 * oftast där en relation finns, men beslutet är alltid människans.
 */
const candidates = computed(() => {
  const person = props.person
  if (!person) return []
  const term = search.value.trim().toLowerCase()

  return people.value
    .filter(p => p.id !== person.id && !alreadyRelated(p.id))
    .filter(p => {
      if (!term) return true
      return [p.full_name, p.title, p.organization]
        .filter(Boolean)
        .some(field => String(field).toLowerCase().includes(term))
    })
    .sort((a, b) => {
      const sameOrg = (p: Person) => (p.organization && p.organization === person.organization ? 0 : 1)
      return (
        sameOrg(a) - sameOrg(b) ||
        a.full_name.localeCompare(b.full_name)
      )
    })
    .slice(0, 25)
})

function pick(person: Person) {
  picked.value = person
  strength.value = 5
  relationType.value = ''
  note.value = ''
  message.value = null
}

/** Styrkan som prickar: "●●●●○○○○○○". */
function dots(value: number): string {
  return '●'.repeat(value) + '○'.repeat(MAX_STRENGTH - value)
}

function band(value: number): string {
  return strengthBand(value)
}

async function saveRelation() {
  const person = props.person
  const other = picked.value
  if (!person || !other) return

  busy.value = true
  message.value = null
  try {
    await $fetch('/api/relations', {
      method: 'POST',
      body: {
        person_id: person.id,
        related_person_id: other.id,
        strength: strength.value,
        relation_type: relationType.value.trim() || null,
        note: note.value.trim() || null,
      },
    })
    message.value = { tone: 'ok', text: `${person.full_name} och ${other.full_name} känner varandra nu.` }
    picked.value = null
    search.value = ''
    note.value = ''
    await refresh()
    emit('changed')
  } catch (err: unknown) {
    const e = err as {
      data?: { message?: string; statusCode?: number }
      statusMessage?: string
      statusCode?: number
    }
    const status = e.statusCode ?? e.data?.statusCode
    const base = e.data?.message ?? e.statusMessage ?? 'Kunde inte spara relationen.'
    message.value = {
      tone: 'error',
      text: status === 401 ? `${base} Logga in på /admin.` : base,
    }
  } finally {
    busy.value = false
  }
}

/** Ändra styrkan på en befintlig relation - sparas direkt. */
async function updateStrength(relation: PersonRelation, value: number) {
  const person = props.person
  if (!person) return
  busy.value = true
  message.value = null
  try {
    await $fetch('/api/relations', {
      method: 'POST',
      body: {
        person_id: relation.person_id,
        related_person_id: relation.related_person_id,
        strength: value,
        relation_type: relation.relation_type,
        note: relation.note,
      },
    })
    await refresh()
    emit('changed')
  } catch (err: unknown) {
    const e = err as { data?: { message?: string }; statusMessage?: string }
    message.value = {
      tone: 'error',
      text: e.data?.message ?? e.statusMessage ?? 'Kunde inte spara styrkan.',
    }
  } finally {
    busy.value = false
  }
}

/** Ta bort en relation. */
async function removeRelation(relation: PersonRelation) {
  busy.value = true
  message.value = null
  try {
    await $fetch('/api/relations', {
      method: 'DELETE',
      body: {
        person_id: relation.person_id,
        related_person_id: relation.related_person_id,
      },
    })
    message.value = { tone: 'ok', text: 'Relationen borttagen.' }
    await refresh()
    emit('changed')
  } catch (err: unknown) {
    const e = err as { data?: { message?: string }; statusMessage?: string }
    message.value = {
      tone: 'error',
      text: e.data?.message ?? e.statusMessage ?? 'Kunde inte ta bort relationen.',
    }
  } finally {
    busy.value = false
  }
}

// Följer PERSONEN, inte objektet. Listan laddas om efter varje sparning,
// och då byts personobjektet - men dialogen ska inte nollställas då,
// bara när en helt annan person öppnas.
watch(
  () => props.person?.id,
  id => {
    if (id) {
      refreshAdmin()
      picked.value = null
      search.value = ''
      strength.value = 5
      relationType.value = ''
      note.value = ''
      message.value = null
    }
  },
  { immediate: true },
)
</script>

<template>
  <div
    v-if="person"
    class="fixed inset-0 z-50 grid place-items-center bg-ink-950/80 p-4"
    @click.self="emit('close')"
  >
    <div class="card max-h-[85vh] w-full max-w-lg space-y-4 overflow-y-auto p-5">
      <div>
        <h2 class="text-lg font-semibold text-white">Vem känner {{ person.full_name }}?</h2>
        <p class="text-sm text-ink-400">
          <span v-if="person.organization">· {{ person.organization }}</span>
          Relationen gäller åt båda hållen - den syns hos båda kandidaterna.
        </p>
      </div>

      <p v-if="!adminAuth" class="rounded-lg border border-amber-soft/30 bg-amber-soft/10 px-3 py-2 text-xs text-amber-soft">
        Skrivning kräver adminsession -
        <a href="/admin" class="underline">logga in på /admin</a>.
        Läsningen fungerar utan inloggning.
      </p>

      <p
        v-if="message"
        class="rounded-lg px-3 py-2 text-xs"
        :class="
          message.tone === 'ok'
            ? 'border border-mint-400/30 bg-mint-400/10 text-mint-400'
            : 'border border-rose-soft/30 bg-rose-soft/10 text-rose-soft'
        "
      >
        {{ message.text }}
      </p>

      <!-- Befintliga relationer -->
      <section class="space-y-2">
        <h3 class="text-xs uppercase tracking-wide text-ink-500">
          Känner ({{ existing.length }})
        </h3>
        <p v-if="!existing.length" class="text-sm text-ink-400">
          Ingen relation registrerad än.
        </p>
        <ul class="space-y-2">
          <li
            v-for="relation in existing"
            :key="`${relation.person_id}-${relation.related_person_id}`"
            class="rounded-lg bg-white/5 px-3 py-2 text-sm"
          >
            <div class="flex flex-wrap items-baseline gap-x-2">
              <span class="font-medium text-ink-100">{{ relation.related_full_name }}</span>
              <span v-if="relation.related_organization" class="text-xs text-ink-400">
                {{ relation.related_organization }}
              </span>
              <span v-if="relation.relation_type" class="chip text-[11px]">
                {{ relation.relation_type }}
              </span>
            </div>
            <div class="mt-1 flex flex-wrap items-center gap-2 text-xs text-ink-400">
              <span :title="`${relation.strength}/${MAX_STRENGTH} - ${band(relation.strength)}`">
                {{ dots(relation.strength) }}
                <span class="ml-1 tabular-nums">{{ relation.strength }}/{{ MAX_STRENGTH }}</span>
              </span>
              <span v-if="relation.note" class="text-ink-500">{{ relation.note }}</span>
            </div>
            <div v-if="adminAuth" class="mt-2 flex flex-wrap items-center gap-2">
              <label class="text-[11px] text-ink-400">
                Styrka
                <select
                  class="ml-1 rounded-lg border border-white/10 bg-ink-950/60 px-2 py-1 text-xs text-ink-100 focus:border-brand-500 focus:outline-none"
                  :value="relation.strength"
                  :disabled="busy"
                  @change="updateStrength(relation, Number(($event.target as HTMLSelectElement).value))"
                >
                  <option v-for="n in MAX_STRENGTH" :key="n" :value="n">{{ n }}</option>
                </select>
              </label>
              <button
                type="button"
                class="ml-auto rounded-lg bg-rose-soft/10 px-2 py-1 text-[11px] text-rose-soft transition hover:bg-rose-soft/20"
                :disabled="busy"
                @click="removeRelation(relation)"
              >
                Ta bort
              </button>
            </div>
          </li>
        </ul>
      </section>

      <!-- Lägg till ny -->
      <section class="space-y-2 border-t border-white/8 pt-3">
        <h3 class="text-xs uppercase tracking-wide text-ink-500">Lägg till</h3>

        <template v-if="!picked">
          <input
            v-model="search"
            type="search"
            placeholder="Sök person..."
            class="w-full rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2 text-sm text-white placeholder:text-ink-400 focus:border-brand-500 focus:outline-none"
          />
          <ul class="max-h-52 space-y-1 overflow-y-auto">
            <li v-for="candidate in candidates" :key="candidate.id">
              <button
                type="button"
                class="w-full rounded-lg bg-white/5 px-3 py-2 text-left text-sm text-ink-200 transition hover:bg-white/10"
                @click="pick(candidate)"
              >
                {{ candidate.full_name }}
                <span class="text-xs text-ink-400">
                  <template v-if="candidate.title">· {{ candidate.title }}</template>
                  <template v-if="candidate.organization">· {{ candidate.organization }}</template>
                </span>
              </button>
            </li>
            <li v-if="!candidates.length" class="px-3 py-2 text-sm text-ink-400">
              Ingen träff.
            </li>
          </ul>
        </template>

        <template v-else>
          <p class="text-sm text-ink-200">
            {{ picked.full_name }}
            <span v-if="picked.organization" class="text-xs text-ink-400">· {{ picked.organization }}</span>
          </p>

          <label class="block space-y-1.5 text-sm">
            <span class="text-ink-300">Hur väl känner de varandra? {{ strength }}/{{ MAX_STRENGTH }}</span>
            <input
              v-model.number="strength"
              type="range"
              :min="MIN_STRENGTH"
              :max="MAX_STRENGTH"
              step="1"
              class="w-full accent-brand-500"
            />
            <span class="text-xs text-ink-400">
              {{ dots(strength) }} - {{ band(strength) }}
            </span>
          </label>

          <label class="block space-y-1.5 text-sm">
            <span class="text-ink-300">Typ av relation</span>
            <select
              v-model="relationType"
              class="w-full rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2.5 text-sm text-ink-100 focus:border-brand-500 focus:outline-none"
            >
              <option value="">Välj...</option>
              <option v-for="type in RELATION_TYPES" :key="type" :value="type">{{ type }}</option>
            </select>
          </label>

          <label class="block space-y-1.5 text-sm">
            <span class="text-ink-300">Anteckning (valfritt)</span>
            <input
              v-model="note"
              type="text"
              placeholder="T.ex. jobbade ihop på Visionite"
              class="w-full rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2.5 text-sm text-white placeholder:text-ink-400 focus:border-brand-500 focus:outline-none"
            />
          </label>

          <div class="flex justify-end gap-2">
            <button
              type="button"
              class="rounded-lg border border-white/10 px-3 py-2 text-sm text-ink-300 hover:text-white"
              :disabled="busy"
              @click="picked = null"
            >
              Avbryt
            </button>
            <button
              type="button"
              class="rounded-lg bg-brand-500 px-4 py-2 text-sm font-medium text-white hover:bg-brand-600 disabled:opacity-40"
              :disabled="busy || !adminAuth"
              @click="saveRelation"
            >
              {{ busy ? 'Sparar...' : 'Spara relation' }}
            </button>
          </div>
        </template>
      </section>

      <div class="flex justify-end border-t border-white/8 pt-3">
        <button
          type="button"
          class="rounded-lg border border-white/10 px-3 py-2 text-sm text-ink-300 hover:text-white"
          @click="emit('close')"
        >
          Stäng
        </button>
      </div>
    </div>
  </div>
</template>
