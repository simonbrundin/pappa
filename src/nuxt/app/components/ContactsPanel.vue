<script setup lang="ts">
import type { MyContact, Person } from '#shared/types/people'
import {
  MAX_STRENGTH,
  MIN_STRENGTH,
  RELATION_TYPES,
  strengthBand,
} from '#shared/utils/relations'

/**
 * Min kontaktlista - personer jag känner.
 *
 * Det här är min egen nod i grafen. Kandidatrelationerna svarar på "vem
 * känner vem bland kandidaterna"; kontaktlistan svarar på "vem kan jag
 * nå?" - för det behövs jag själv i grafen.
 *
 * En kontakt kan vara en kandidat i registret (då är det samma person,
 * samma nod) eller någon utanför det. Varje kontakt kan dessutom ha
 * kopplingar till kandidater: "kontakten känner den här kandidaten" -
 * introduktionen jag kan gå via.
 */
const emit = defineEmits<{ changed: [] }>()

const { data: peopleData } = usePeople()
const { actorName, actor } = useRelationActor()

const { data, refresh } = useFetch<MyContact[]>('/api/my-contacts', {
  key: 'my-contacts',
  default: (): MyContact[] => [],
})

const contacts = computed(() => data.value ?? [])
const people = computed(() => peopleData.value?.people ?? [])

const busy = ref(false)
const message = ref<{ tone: 'ok' | 'error'; text: string } | null>(null)

// --- ny kontakt ------------------------------------------------------------
const showForm = ref(false)
const search = ref('')
const picked = ref<Person | null>(null)
const freeName = ref('')
const freeOrg = ref('')
const freeTitle = ref('')
const strength = ref(5)
const relationType = ref<string>('')
const note = ref('')

/** Kandidater som matchar sökningen - kontakter kan vara kandidater. */
const candidates = computed(() => {
  const term = search.value.trim().toLowerCase()
  if (!term) return []
  return people.value
    .filter(p =>
      [p.full_name, p.title, p.organization]
        .filter(Boolean)
        .some(field => String(field).toLowerCase().includes(term)),
    )
    .slice(0, 10)
})

function resetForm() {
  picked.value = null
  search.value = ''
  freeName.value = ''
  freeOrg.value = ''
  freeTitle.value = ''
  strength.value = 5
  relationType.value = ''
  note.value = ''
}

function pickCandidate(person: Person) {
  picked.value = person
  search.value = ''
}

async function saveContact() {
  const name = picked.value?.full_name ?? freeName.value.trim()
  if (!name) {
    message.value = { tone: 'error', text: 'Välj en kandidat eller skriv ett namn.' }
    return
  }
  busy.value = true
  message.value = null
  try {
    await $fetch('/api/my-contacts', {
      method: 'POST',
      body: {
        name,
        person_id: picked.value?.id ?? null,
        organization: picked.value?.organization ?? (freeOrg.value.trim() || null),
        title: picked.value?.title ?? (freeTitle.value.trim() || null),
        strength: strength.value,
        relation_type: relationType.value.trim() || null,
        note: note.value.trim() || null,
        actor: actorName.value || null,
      },
    })
    message.value = { tone: 'ok', text: `${name} finns nu i din kontaktlista.` }
    resetForm()
    showForm.value = false
    await refresh()
    emit('changed')
  } catch (err: unknown) {
    const e = err as { data?: { message?: string }; statusMessage?: string }
    message.value = {
      tone: 'error',
      text: e.data?.message ?? e.statusMessage ?? 'Kunde inte spara kontakten.',
    }
  } finally {
    busy.value = false
  }
}

// --- koppling till kandidat -------------------------------------------------
const linkFor = ref<string | null>(null)
const linkSearch = ref('')
const linkPicked = ref<Person | null>(null)
const linkStrength = ref(5)
const linkNote = ref('')

const linkCandidates = computed(() => {
  const term = linkSearch.value.trim().toLowerCase()
  if (!term) return []
  const contact = contacts.value.find(c => c.id === linkFor.value)
  return people.value
    .filter(p => p.id !== contact?.person_id)
    .filter(p =>
      [p.full_name, p.title, p.organization]
        .filter(Boolean)
        .some(field => String(field).toLowerCase().includes(term)),
    )
    .slice(0, 10)
})

function openLink(contact: MyContact) {
  linkFor.value = linkFor.value === contact.id ? null : contact.id
  linkSearch.value = ''
  linkPicked.value = null
  linkStrength.value = 5
  linkNote.value = ''
}

async function saveLink(contact: MyContact) {
  if (!linkPicked.value) return
  busy.value = true
  message.value = null
  try {
    await $fetch('/api/my-contact-relations', {
      method: 'POST',
      body: {
        contact_id: contact.id,
        person_id: linkPicked.value.id,
        strength: linkStrength.value,
        note: linkNote.value.trim() || null,
        actor: actorName.value || null,
      },
    })
    message.value = {
      tone: 'ok',
      text: `${contact.name} känner nu ${linkPicked.value.full_name}.`,
    }
    linkFor.value = null
    linkPicked.value = null
    linkSearch.value = ''
    await refresh()
    emit('changed')
  } catch (err: unknown) {
    const e = err as { data?: { message?: string }; statusMessage?: string }
    message.value = {
      tone: 'error',
      text: e.data?.message ?? e.statusMessage ?? 'Kunde inte spara kopplingen.',
    }
  } finally {
    busy.value = false
  }
}

async function removeLink(contact: MyContact, linkId: string) {
  busy.value = true
  message.value = null
  try {
    await $fetch('/api/my-contact-relations', {
      method: 'DELETE',
      body: { id: linkId, actor: actorName.value || null },
    })
    await refresh()
    emit('changed')
  } catch (err: unknown) {
    const e = err as { data?: { message?: string }; statusMessage?: string }
    message.value = {
      tone: 'error',
      text: e.data?.message ?? e.statusMessage ?? 'Kunde inte ta bort kopplingen.',
    }
  } finally {
    busy.value = false
  }
}

async function removeContact(contact: MyContact) {
  busy.value = true
  message.value = null
  try {
    await $fetch('/api/my-contacts', {
      method: 'DELETE',
      body: { id: contact.id, actor: actorName.value || null },
    })
    message.value = { tone: 'ok', text: `${contact.name} borttagen från kontaktlistan.` }
    await refresh()
    emit('changed')
  } catch (err: unknown) {
    const e = err as { data?: { message?: string }; statusMessage?: string }
    message.value = {
      tone: 'error',
      text: e.data?.message ?? e.statusMessage ?? 'Kunde inte ta bort kontakten.',
    }
  } finally {
    busy.value = false
  }
}

function dots(value: number): string {
  return '●'.repeat(value) + '○'.repeat(MAX_STRENGTH - value)
}
</script>

<template>
  <section class="space-y-3">
    <div class="flex flex-wrap items-center gap-3">
      <h2 class="text-sm uppercase tracking-wide text-ink-500">
        Personer jag känner ({{ contacts.length }})
      </h2>
      <button
        type="button"
        class="rounded-lg bg-brand-500 px-3 py-1.5 text-xs font-medium text-white transition hover:bg-brand-600"
        @click="showForm = !showForm; resetForm()"
      >
        {{ showForm ? 'Avbryt' : '＋ Lägg till kontakt' }}
      </button>
    </div>

    <p v-if="message" class="text-xs" :class="message.tone === 'ok' ? 'text-mint-400' : 'text-rose-soft'">
      {{ message.text }}
    </p>

    <!-- Ny kontakt -->
    <div v-if="showForm" class="space-y-3 rounded-xl bg-white/5 p-4">
      <p v-if="!actor" class="text-xs text-amber-soft">
        Välj vem du är ("Redigerar som" ovanför) så blir kontakten din.
      </p>

      <div>
        <p class="mb-1 text-xs text-ink-400">
          Sök i kandidatlistan
          <template v-if="picked">
            - vald: <span class="text-ink-100">{{ picked.full_name }}</span>
          </template>
        </p>
        <input
          v-model="search"
          type="search"
          placeholder="Namn på kandidaten..."
          class="w-full rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2 text-sm text-white placeholder:text-ink-400 focus:border-brand-500 focus:outline-none"
        />
        <ul v-if="candidates.length" class="mt-1 space-y-1">
          <li v-for="candidate in candidates" :key="candidate.id">
            <button
              type="button"
              class="w-full rounded-lg bg-white/5 px-3 py-2 text-left text-sm text-ink-200 transition hover:bg-white/10"
              @click="pickCandidate(candidate)"
            >
              {{ candidate.full_name }}
              <span class="text-xs text-ink-400">
                <template v-if="candidate.title">· {{ candidate.title }}</template>
                <template v-if="candidate.organization">· {{ candidate.organization }}</template>
              </span>
            </button>
          </li>
        </ul>
      </div>

      <div v-if="!picked" class="grid gap-2 sm:grid-cols-3">
        <label class="block space-y-1 text-xs">
          <span class="text-ink-400">Namn (om inte i kandidatlistan)</span>
          <input
            v-model="freeName"
            type="text"
            placeholder="T.ex. Anna Sundström"
            class="w-full rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2 text-sm text-white placeholder:text-ink-400 focus:border-brand-500 focus:outline-none"
          />
        </label>
        <label class="block space-y-1 text-xs">
          <span class="text-ink-400">Organisation</span>
          <input
            v-model="freeOrg"
            type="text"
            class="w-full rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2 text-sm text-white focus:border-brand-500 focus:outline-none"
          />
        </label>
        <label class="block space-y-1 text-xs">
          <span class="text-ink-400">Titel</span>
          <input
            v-model="freeTitle"
            type="text"
            class="w-full rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2 text-sm text-white focus:border-brand-500 focus:outline-none"
          />
        </label>
      </div>

      <label class="block space-y-1.5 text-sm">
        <span class="text-ink-300">Hur väl känner du henne? {{ strength }}/{{ MAX_STRENGTH }}</span>
        <input
          v-model.number="strength"
          type="range"
          :min="MIN_STRENGTH"
          :max="MAX_STRENGTH"
          step="1"
          class="w-full accent-brand-500"
        />
        <span class="text-xs text-ink-400">{{ dots(strength) }} - {{ strengthBand(strength) }}</span>
      </label>

      <label class="block space-y-1.5 text-sm">
        <span class="text-ink-300">Typ av kontakt</span>
        <select
          v-model="relationType"
          class="w-full rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2 text-sm text-ink-100 focus:border-brand-500 focus:outline-none"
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
          class="w-full rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2 text-sm text-white placeholder:text-ink-400 focus:border-brand-500 focus:outline-none"
        />
      </label>

      <div class="flex justify-end">
        <button
          type="button"
          class="rounded-lg bg-brand-500 px-4 py-2 text-sm font-medium text-white hover:bg-brand-600 disabled:opacity-40"
          :disabled="busy"
          @click="saveContact"
        >
          {{ busy ? 'Sparar...' : 'Spara kontakt' }}
        </button>
      </div>
    </div>

    <!-- Kontakter -->
    <ul class="space-y-2">
      <li
        v-for="contact in contacts"
        :key="contact.id"
        class="rounded-xl bg-white/5 px-4 py-3"
      >
        <div class="flex flex-wrap items-baseline gap-x-3 gap-y-1">
          <span class="font-medium text-ink-100">{{ contact.name }}</span>
          <span v-if="contact.organization" class="text-xs text-ink-400">
            {{ contact.organization }}
          </span>
          <span v-if="contact.title" class="text-xs text-ink-400">{{ contact.title }}</span>
          <span v-if="contact.relation_type" class="chip text-[11px]">
            {{ contact.relation_type }}
          </span>
          <span
            class="ml-auto text-xs text-ink-400"
            :title="`Styrka ${contact.strength}/${MAX_STRENGTH} - ${strengthBand(contact.strength)}`"
          >
            {{ dots(contact.strength) }}
            <span class="ml-1 tabular-nums">{{ contact.strength }}/{{ MAX_STRENGTH }}</span>
          </span>
        </div>

        <div class="mt-1 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-ink-400">
          <span v-if="contact.note" class="text-ink-500">{{ contact.note }}</span>
          <span class="chip text-[11px]">
            {{ contact.owner_name ? `ägs av ${contact.owner_name}` : 'gemensam' }}
          </span>
          <span v-if="contact.person_id" class="text-ink-500">kandidat i registret</span>
        </div>

        <!-- Kopplingar till kandidater -->
        <div class="mt-2 border-t border-white/8 pt-2">
          <p class="text-[11px] uppercase tracking-wide text-ink-500">
            Känner ({{ contact.links.length }})
          </p>
          <ul class="mt-1 space-y-1">
            <li
              v-for="link in contact.links"
              :key="link.id"
              class="flex flex-wrap items-center gap-2 text-xs text-ink-200"
            >
              <span class="text-ink-100">{{ link.person_full_name }}</span>
              <span v-if="link.person_organization" class="text-ink-400">
                {{ link.person_organization }}
              </span>
              <span class="text-ink-400">{{ dots(link.strength) }}</span>
              <button
                type="button"
                class="ml-auto rounded bg-rose-soft/10 px-1.5 py-0.5 text-[11px] text-rose-soft transition hover:bg-rose-soft/20"
                :disabled="busy"
                @click="removeLink(contact, link.id)"
              >
                Ta bort
              </button>
            </li>
            <li v-if="!contact.links.length" class="text-xs text-ink-500">
              Ingen kandidat kopplad än.
            </li>
          </ul>

          <div v-if="linkFor === contact.id" class="mt-2 space-y-2 rounded-lg bg-ink-950/40 p-2">
            <input
              v-model="linkSearch"
              type="search"
              placeholder="Sök kandidat som kontakten känner..."
              class="w-full rounded-lg border border-white/10 bg-ink-950/60 px-3 py-1.5 text-xs text-white placeholder:text-ink-400 focus:border-brand-500 focus:outline-none"
            />
            <ul v-if="linkCandidates.length" class="space-y-1">
              <li v-for="candidate in linkCandidates" :key="candidate.id">
                <button
                  type="button"
                  class="w-full rounded-lg bg-white/5 px-2 py-1.5 text-left text-xs text-ink-200 transition hover:bg-white/10"
                  @click="linkPicked = candidate; linkSearch = ''"
                >
                  {{ candidate.full_name }}
                  <span v-if="candidate.organization" class="text-ink-400">
                    · {{ candidate.organization }}
                  </span>
                </button>
              </li>
            </ul>
            <p v-if="linkPicked" class="text-xs text-ink-200">
              {{ linkPicked.full_name }}
              <span class="text-ink-400">- hur väl känner kontakten henne?</span>
              <input
                v-model.number="linkStrength"
                type="range"
                :min="MIN_STRENGTH"
                :max="MAX_STRENGTH"
                step="1"
                class="ml-2 inline-block w-32 align-middle accent-brand-500"
              />
              <span class="ml-1 tabular-nums">{{ linkStrength }}/{{ MAX_STRENGTH }}</span>
            </p>
            <div class="flex justify-end gap-2">
              <button
                type="button"
                class="rounded-lg border border-white/10 px-2 py-1 text-[11px] text-ink-300 hover:text-white"
                @click="linkFor = null"
              >
                Avbryt
              </button>
              <button
                type="button"
                class="rounded-lg bg-brand-500 px-3 py-1 text-[11px] font-medium text-white hover:bg-brand-600 disabled:opacity-40"
                :disabled="busy || !linkPicked"
                @click="saveLink(contact)"
              >
                Länka
              </button>
            </div>
          </div>

          <div class="mt-2 flex flex-wrap gap-2">
            <button
              type="button"
              class="rounded-lg border border-white/10 px-2 py-1 text-[11px] text-ink-300 transition hover:border-brand-500/50 hover:text-white"
              @click="openLink(contact)"
            >
              {{ linkFor === contact.id ? 'Avbryt' : '＋ Länka kandidat' }}
            </button>
            <button
              type="button"
              class="ml-auto rounded-lg bg-rose-soft/10 px-2 py-1 text-[11px] text-rose-soft transition hover:bg-rose-soft/20"
              :disabled="busy"
              @click="removeContact(contact)"
            >
              Ta bort kontakt
            </button>
          </div>
        </div>
      </li>

      <li v-if="!contacts.length" class="rounded-xl bg-white/5 px-4 py-6 text-center text-sm text-ink-400">
        Inga kontakter ännu. Lägg till de personer du känner - så kan du se
        vilka kandidater du kan nå via dem.
      </li>
    </ul>
  </section>
</template>
