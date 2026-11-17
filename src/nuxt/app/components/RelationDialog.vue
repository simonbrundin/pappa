<script setup lang="ts">
import type { Person, PersonRelation } from '#shared/types/people'
import {
  MAX_STRENGTH,
  MIN_STRENGTH,
  RELATION_TYPES,
  canEditRelation,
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
const { actorName, actor, editors, allEditors, refresh: refreshEditors } = useRelationActor()

const busy = ref(false)
const message = ref<{ tone: 'ok' | 'error'; text: string } | null>(null)

// --- ny relation -----------------------------------------------------------
const search = ref('')
const picked = ref<Person | null>(null)
const strength = ref(5)
const relationType = ref<string>('')
const note = ref('')

// Par-läge: dialogen öppnas utan en vald person (från relationsöversikten).
// Då väljer man BÅDA parterna själv.
const searchB = ref('')
const pickedA = ref<Person | null>(null)
const pickedB = ref<Person | null>(null)

/** Är dialogen i par-läge? */
const pairMode = computed(() => !props.person)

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

/**
 * Personer att välja i par-läge: sökning, utan den andra parten och
 * utan par som redan finns.
 */
const candidatesA = computed(() => {
  const term = search.value.trim().toLowerCase()
  return people.value
    .filter(p => p.id !== pickedB.value?.id)
    .filter(p => {
      if (!term) return true
      return [p.full_name, p.title, p.organization]
        .filter(Boolean)
        .some(field => String(field).toLowerCase().includes(term))
    })
    .slice(0, 25)
})

const candidatesB = computed(() => {
  const term = searchB.value.trim().toLowerCase()
  return people.value
    .filter(p => p.id !== pickedA.value?.id)
    .filter(p => {
      if (!term) return true
      return [p.full_name, p.title, p.organization]
        .filter(Boolean)
        .some(field => String(field).toLowerCase().includes(term))
    })
    .slice(0, 25)
})

/**
 * Finns relationen redan? I par-läge ska den inte kunna skapas två
 * gånger. /api/people ger varje person sina symmetriska relationer, så
 * det räcker att titta på en av parterna.
 */
function pairExists(a: string, b: string): boolean {
  const [low, high] = normalizeRelationPair(a, b)
  return people.value.some(p =>
    (p.relations ?? []).some(r => {
      const [rl, rh] = normalizeRelationPair(r.person_id, r.related_person_id)
      return rl === low && rh === high
    }),
  )
}

function pickA(person: Person) {
  pickedA.value = person
  search.value = ''
  message.value = null
}

function pickB(person: Person) {
  pickedB.value = person
  searchB.value = ''
  message.value = null
}



/**
 * Får den valde identiteten ändra relationen?
 *
 * En relation med en ägare får bara ändras av ägaren eller av en chef.
 * Relationer utan ägare (skapade via CLI) är gemensamma.
 */
function permissionFor(relation: PersonRelation) {
  return canEditRelation(relation, actor.value)
}

/** Ändrad av X, datum. */
function changedBy(relation: PersonRelation): string | null {
  if (!relation.updated_by) return null
  const when = relation.updated_at ? relation.updated_at.slice(0, 10) : null
  return when ? `${relation.updated_by}, ${when}` : relation.updated_by
}

/** Styrkan som prickar: "●●●●○○○○○○". */
function dots(value: number): string {
  return '●'.repeat(value) + '○'.repeat(MAX_STRENGTH - value)
}

function band(value: number): string {
  return strengthBand(value)
}

async function saveRelation() {
  // Person-läge: den valda personen + den man precis valde.
  // Par-läge: två personer man själv valt.
  const person = props.person ?? pickedA.value
  const other = pairMode.value ? pickedB.value : picked.value
  if (!person || !other) return

  if (pairMode.value && pairExists(person.id, other.id)) {
    message.value = {
      tone: 'error',
      text: `${person.full_name} och ${other.full_name} har redan en relation.`,
    }
    return
  }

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
        actor: actorName.value || null,
      },
    })
    message.value = { tone: 'ok', text: `${person.full_name} och ${other.full_name} känner varandra nu.` }
    picked.value = null
    pickedA.value = null
    pickedB.value = null
    search.value = ''
    searchB.value = ''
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
        actor: actorName.value || null,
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
        actor: actorName.value || null,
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

// --- redigerare ------------------------------------------------------------
const newEditorName = ref('')
const newEditorRole = ref<'editor' | 'lead'>('editor')
const editorMessage = ref<string | null>(null)

async function addEditor() {
  const name = newEditorName.value.trim()
  if (!name) return
  editorMessage.value = null
  try {
    await $fetch('/api/relation-editors', {
      method: 'POST',
      body: { name, role: newEditorRole.value },
    })
    newEditorName.value = ''
    await refreshEditors()
    editorMessage.value = `${name} kan nu redigera relationer.`
  } catch (err: unknown) {
    const e = err as { data?: { message?: string }; statusMessage?: string }
    editorMessage.value = e.data?.message ?? e.statusMessage ?? 'Kunde inte lägga till redigeraren.'
  }
}

async function toggleEditor(id: string, active: boolean) {
  editorMessage.value = null
  try {
    await $fetch('/api/relation-editors', {
      method: 'POST',
      body: { id, op: active ? 'deactivate' : 'activate' },
    })
    await refreshEditors()
  } catch (err: unknown) {
    const e = err as { data?: { message?: string }; statusMessage?: string }
    editorMessage.value = e.data?.message ?? e.statusMessage ?? 'Kunde inte ändra redigeraren.'
  }
}

// Statusen på adminsessionen måste hämtas när dialogen öppnas - annars
// vet den inte om man får skriva (i par-läge triggas ingen person-watch).
onMounted(() => {
  refreshAdmin()
})

// Följer PERSONEN, inte objektet. Listan laddas om efter varje sparning,
// och då byts personobjektet - men dialogen ska inte nollställas då,
// bara när en helt annan person öppnas.
watch(
  () => props.person?.id,
  id => {
    if (id) {
      refreshAdmin()
      picked.value = null
      pickedA.value = null
      pickedB.value = null
      search.value = ''
      searchB.value = ''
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
  <!--
    Dialogen kan öppnas med eller utan en vald person. Utan person
    (par-läge) väljer man själv båda parterna - det används från
    relationsöversikten.
  -->
  <div
    class="fixed inset-0 z-50 grid place-items-center bg-ink-950/80 p-4"
    @click.self="emit('close')"
  >
    <div class="card max-h-[85vh] w-full max-w-lg space-y-4 overflow-y-auto p-5">
      <div>
        <h2 class="text-lg font-semibold text-white">
          {{ person ? `Vem känner ${person.full_name}?` : 'Lägg till en relation' }}
        </h2>
        <p class="text-sm text-ink-400">
          <template v-if="person">
            <span v-if="person.organization">· {{ person.organization }}</span>
            Relationen gäller åt båda hållen - den syns hos båda kandidaterna.
          </template>
          <template v-else>
            Välj de två personerna. Relationen gäller åt båda hållen - den syns
            hos båda kandidaterna.
          </template>
        </p>
      </div>

      <!-- Vem redigerar? Namnlistan ersätter inloggning. -->
      <label class="flex flex-wrap items-center gap-2 rounded-lg bg-white/5 px-3 py-2 text-sm">
        <span class="text-xs uppercase tracking-wide text-ink-500">Redigerar som</span>
        <select
          v-model="actorName"
          class="rounded-lg border border-white/10 bg-ink-950/60 px-2 py-1 text-sm text-ink-100 focus:border-brand-500 focus:outline-none"
        >
          <option value="">Välj dig…</option>
          <option v-for="editor in editors" :key="editor.id" :value="editor.name">
            {{ editor.name }} ({{ editor.role === 'lead' ? 'chef' : 'redigerare' }})
          </option>
        </select>
        <span v-if="actor" class="text-xs text-ink-400">
          {{
            actor.role === 'lead'
              ? 'Du får ändra alla relationer.'
              : 'Du får ändra dina egna relationer.'
          }}
        </span>
        <span v-else class="text-xs text-amber-soft">
          Välj vem du är för att spara. Utan val sparas relationen som gemensam.
        </span>
      </label>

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
      <section v-if="person" class="space-y-2">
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
              <span class="chip text-[11px]" :title="'Ägare av relationen'">
                {{ relation.owner_name ? `ägs av ${relation.owner_name}` : 'gemensam' }}
              </span>
            </div>
            <div class="mt-1 flex flex-wrap items-center gap-2 text-xs text-ink-400">
              <span :title="`${relation.strength}/${MAX_STRENGTH} - ${band(relation.strength)}`">
                {{ dots(relation.strength) }}
                <span class="ml-1 tabular-nums">{{ relation.strength }}/{{ MAX_STRENGTH }}</span>
              </span>
              <span v-if="relation.note" class="text-ink-500">{{ relation.note }}</span>
              <span v-if="changedBy(relation)" class="text-ink-500">
                · ändrad av {{ changedBy(relation) }}
              </span>
            </div>
            <p
              v-if="adminAuth && !permissionFor(relation).allowed"
              class="mt-2 rounded-lg bg-amber-soft/10 px-2 py-1 text-[11px] text-amber-soft"
            >
              {{ permissionFor(relation).reason }}
            </p>
            <div
              v-else-if="adminAuth"
              class="mt-2 flex flex-wrap items-center gap-2"
            >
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

        <!-- Par-läge: välj båda parterna -->
        <template v-if="pairMode">
          <div class="space-y-2">
            <div>
              <p class="mb-1 text-xs text-ink-400">
                Person 1
                <template v-if="pickedA">
                  - <span class="text-ink-100">{{ pickedA.full_name }}</span>
                  <button
                    type="button"
                    class="ml-1 text-ink-500 underline hover:text-white"
                    @click="pickedA = null"
                  >
                    byt
                  </button>
                </template>
              </p>
              <template v-if="!pickedA">
                <input
                  v-model="search"
                  type="search"
                  placeholder="Sök person..."
                  class="w-full rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2 text-sm text-white placeholder:text-ink-400 focus:border-brand-500 focus:outline-none"
                />
                <ul class="max-h-40 space-y-1 overflow-y-auto">
                  <li v-for="candidate in candidatesA" :key="candidate.id">
                    <button
                      type="button"
                      class="w-full rounded-lg bg-white/5 px-3 py-2 text-left text-sm text-ink-200 transition hover:bg-white/10"
                      @click="pickA(candidate)"
                    >
                      {{ candidate.full_name }}
                      <span class="text-xs text-ink-400">
                        <template v-if="candidate.title">· {{ candidate.title }}</template>
                        <template v-if="candidate.organization">· {{ candidate.organization }}</template>
                      </span>
                    </button>
                  </li>
                  <li v-if="!candidatesA.length" class="px-3 py-2 text-sm text-ink-400">
                    Ingen träff.
                  </li>
                </ul>
              </template>
            </div>

            <div>
              <p class="mb-1 text-xs text-ink-400">
                Person 2
                <template v-if="pickedB">
                  - <span class="text-ink-100">{{ pickedB.full_name }}</span>
                  <button
                    type="button"
                    class="ml-1 text-ink-500 underline hover:text-white"
                    @click="pickedB = null"
                  >
                    byt
                  </button>
                </template>
              </p>
              <template v-if="!pickedB">
                <input
                  v-model="searchB"
                  type="search"
                  placeholder="Sök person..."
                  class="w-full rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2 text-sm text-white placeholder:text-ink-400 focus:border-brand-500 focus:outline-none"
                />
                <ul class="max-h-40 space-y-1 overflow-y-auto">
                  <li v-for="candidate in candidatesB" :key="candidate.id">
                    <button
                      type="button"
                      class="w-full rounded-lg bg-white/5 px-3 py-2 text-left text-sm text-ink-200 transition hover:bg-white/10"
                      @click="pickB(candidate)"
                    >
                      {{ candidate.full_name }}
                      <span class="text-xs text-ink-400">
                        <template v-if="candidate.title">· {{ candidate.title }}</template>
                        <template v-if="candidate.organization">· {{ candidate.organization }}</template>
                      </span>
                    </button>
                  </li>
                  <li v-if="!candidatesB.length" class="px-3 py-2 text-sm text-ink-400">
                    Ingen träff.
                  </li>
                </ul>
              </template>
            </div>
          </div>

          <template v-if="pickedA && pickedB">
            <p v-if="pairExists(pickedA.id, pickedB.id)" class="text-xs text-amber-soft">
              De här två har redan en relation - ändra den i stället.
            </p>
            <RelationFields
              v-model:strength="strength"
              v-model:relation-type="relationType"
              v-model:note="note"
            />
            <div class="flex justify-end gap-2">
              <button
                type="button"
                class="rounded-lg border border-white/10 px-3 py-2 text-sm text-ink-300 hover:text-white"
                :disabled="busy"
                @click="pickedA = null; pickedB = null"
              >
                Avbryt
              </button>
              <button
                type="button"
                class="rounded-lg bg-brand-500 px-4 py-2 text-sm font-medium text-white hover:bg-brand-600 disabled:opacity-40"
                :disabled="busy || !adminAuth || pairExists(pickedA.id, pickedB.id)"
                :title="actorName ? '' : 'Välj vem du är först - uppe i dialogen.'"
                @click="saveRelation"
              >
                {{ busy ? 'Sparar...' : 'Spara relation' }}
              </button>
            </div>
          </template>
        </template>

        <template v-else-if="!picked">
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

          <RelationFields
            v-model:strength="strength"
            v-model:relation-type="relationType"
            v-model:note="note"
          />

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
              :title="actorName ? '' : 'Välj vem du är först - uppe i dialogen.'"
              @click="saveRelation"
            >
              {{ busy ? 'Sparar...' : 'Spara relation' }}
            </button>
          </div>
        </template>
      </section>

      <!-- Vem får redigera relationer? -->
      <section class="space-y-2 border-t border-white/8 pt-3">
        <h3 class="text-xs uppercase tracking-wide text-ink-500">
          Redigerare ({{ editors.length }})
        </h3>
        <ul class="flex flex-wrap gap-2 text-xs">
          <li
            v-for="editor in allEditors"
            :key="editor.id"
            class="flex items-center gap-1.5 rounded-lg px-2 py-1"
            :class="editor.active ? 'bg-white/5 text-ink-200' : 'bg-white/5 text-ink-500 line-through'"
          >
            {{ editor.name }}
            <span class="text-ink-500">{{ editor.role === 'lead' ? 'chef' : 'redigerare' }}</span>
            <button
              v-if="adminAuth"
              type="button"
              class="text-ink-500 transition hover:text-white"
              :title="editor.active ? 'Stäng av' : 'Aktivera'"
              @click="toggleEditor(editor.id, editor.active)"
            >
              {{ editor.active ? '✕' : '↺' }}
            </button>
          </li>
          <li v-if="!allEditors.length" class="text-ink-400">Ingen redigerare ännu.</li>
        </ul>

        <form
          v-if="adminAuth"
          class="flex flex-wrap items-center gap-2"
          @submit.prevent="addEditor"
        >
          <input
            v-model="newEditorName"
            type="text"
            placeholder="Namn"
            class="flex-1 rounded-lg border border-white/10 bg-ink-950/60 px-2 py-1 text-xs text-white placeholder:text-ink-400 focus:border-brand-500 focus:outline-none"
          />
          <select
            v-model="newEditorRole"
            class="rounded-lg border border-white/10 bg-ink-950/60 px-2 py-1 text-xs text-ink-100 focus:border-brand-500 focus:outline-none"
          >
            <option value="editor">Redigerare</option>
            <option value="lead">Chef</option>
          </select>
          <button
            type="button"
            class="rounded-lg border border-white/10 px-2 py-1 text-xs text-ink-300 transition hover:border-brand-500/50 hover:text-white"
            @click="addEditor"
          >
            Lägg till
          </button>
        </form>
        <p v-if="editorMessage" class="text-[11px] text-ink-400">{{ editorMessage }}</p>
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
