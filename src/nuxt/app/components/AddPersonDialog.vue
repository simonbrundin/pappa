<script setup lang="ts">
import { SENIORITY_LEVELS } from '#shared/utils/candidate'
import type { NewCandidateInput } from '#shared/utils/candidate'

/**
 * Dialogen för att lägga till en person manuellt.
 *
 * Personerna i registret kommer normalt från importen, men ibland vet
 * vi om någon innan hen finns där. Formuläret är därför medvetet
 * enkelt: för- och efternamn är obligatoriska, resten fylls i när vi
 * vet mer.
 */
const props = withDefaults(
  defineProps<{
    /** Befintliga kompetenser - används som förslag. */
    suggestions?: string[]
    /** Sant om adminsessionen är giltig (skrivning kräver den). */
    authenticated?: boolean
  }>(),
  { suggestions: () => [], authenticated: false },
)

const emit = defineEmits<{
  close: []
  /** Personen skapades - id:t skickas med. */
  created: [id: string]
  /** En person med samma namn finns redan - id:t skickas med. */
  existing: [id: string]
}>()

const form = reactive<NewCandidateInput>({
  given_name: '',
  family_name: '',
  title: '',
  organization: '',
  location: '',
  seniority: '',
  email: '',
  phone: '',
  linkedin_slug: '',
  notes: '',
})

/** Kompetenser har sin egen lista - TagInput v-modelarar en array. */
const competences = ref<string[]>([])

const busy = ref(false)
const error = ref<string | null>(null)

async function submit() {
  if (busy.value) return
  busy.value = true
  error.value = null
  try {
    const result = await $fetch<{ ok: boolean; id: string }>('/api/people', {
      method: 'POST',
      body: { ...form, competences: competences.value },
    })
    emit('created', result.id)
  } catch (err: unknown) {
    const e = err as {
      data?: { message?: string; data?: { existing_id?: string }; statusCode?: number }
      statusMessage?: string
    }
    const existingId = e.data?.data?.existing_id
    if (existingId) {
      emit('existing', existingId)
      return
    }
    const base = e.data?.message ?? e.statusMessage ?? 'Kunde inte lägga till personen.'
    error.value =
      e.data?.statusCode === 401
        ? `${base} Logga in på /admin.`
        : base
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div
    class="fixed inset-0 z-50 grid place-items-center bg-ink-950/80 p-4"
    @click.self="emit('close')"
  >
    <div class="card max-h-[90vh] w-full max-w-lg space-y-4 overflow-y-auto p-5">
      <div>
        <h2 class="text-lg font-semibold text-white">Lägg till person</h2>
        <p class="text-sm text-ink-400">
          En person som inte finns i importen - t.ex. från ett samtal eller en tipset.
        </p>
      </div>

      <p
        v-if="!authenticated"
        class="rounded-lg border border-amber-soft/30 bg-amber-soft/10 px-3 py-2 text-xs text-amber-soft"
      >
        Skrivning kräver adminsession -
        <a href="/admin" class="underline">logga in på /admin</a>.
      </p>

      <div class="grid gap-3 sm:grid-cols-2">
        <label class="block space-y-1.5 text-sm">
          <span class="text-ink-300">Förnamn *</span>
          <input
            v-model="form.given_name"
            type="text"
            placeholder="T.ex. Anna"
            class="w-full rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2.5 text-sm text-white placeholder:text-ink-400 focus:border-brand-500 focus:outline-none"
          />
        </label>

        <label class="block space-y-1.5 text-sm">
          <span class="text-ink-300">Efternamn *</span>
          <input
            v-model="form.family_name"
            type="text"
            placeholder="T.ex. Lind"
            class="w-full rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2.5 text-sm text-white placeholder:text-ink-400 focus:border-brand-500 focus:outline-none"
          />
        </label>

        <label class="block space-y-1.5 text-sm">
          <span class="text-ink-300">Titel</span>
          <input
            v-model="form.title"
            type="text"
            placeholder="T.ex. Backend-utvecklare"
            class="w-full rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2.5 text-sm text-white placeholder:text-ink-400 focus:border-brand-500 focus:outline-none"
          />
        </label>

        <label class="block space-y-1.5 text-sm">
          <span class="text-ink-300">Organisation</span>
          <input
            v-model="form.organization"
            type="text"
            placeholder="T.ex. Northwind"
            class="w-full rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2.5 text-sm text-white placeholder:text-ink-400 focus:border-brand-500 focus:outline-none"
          />
        </label>

        <label class="block space-y-1.5 text-sm">
          <span class="text-ink-300">Ort</span>
          <input
            v-model="form.location"
            type="text"
            placeholder="T.ex. Sundsvall"
            class="w-full rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2.5 text-sm text-white placeholder:text-ink-400 focus:border-brand-500 focus:outline-none"
          />
        </label>

        <label class="block space-y-1.5 text-sm">
          <span class="text-ink-300">Senioritet</span>
          <select
            v-model="form.seniority"
            class="w-full rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2.5 text-sm text-ink-100 focus:border-brand-500 focus:outline-none"
          >
            <option value="">Okänd</option>
            <option v-for="level in SENIORITY_LEVELS" :key="level" :value="level">
              {{ level }}
            </option>
          </select>
        </label>

        <label class="block space-y-1.5 text-sm">
          <span class="text-ink-300">E-post</span>
          <input
            v-model="form.email"
            type="email"
            placeholder="anna@exempel.se"
            class="w-full rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2.5 text-sm text-white placeholder:text-ink-400 focus:border-brand-500 focus:outline-none"
          />
        </label>

        <label class="block space-y-1.5 text-sm">
          <span class="text-ink-300">Telefon</span>
          <input
            v-model="form.phone"
            type="tel"
            placeholder="070-123 45 67"
            class="w-full rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2.5 text-sm text-white placeholder:text-ink-400 focus:border-brand-500 focus:outline-none"
          />
        </label>

        <label class="block space-y-1.5 text-sm sm:col-span-2">
          <span class="text-ink-300">LinkedIn</span>
          <input
            v-model="form.linkedin_slug"
            type="text"
            placeholder="linkedin.com/in/anna-lind"
            class="w-full rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2.5 text-sm text-white placeholder:text-ink-400 focus:border-brand-500 focus:outline-none"
          />
        </label>

        <div class="space-y-1.5 text-sm sm:col-span-2">
          <span class="text-ink-300">Kompetenser</span>
          <TagInput
            v-model="competences"
            :suggestions="props.suggestions"
            placeholder="Skriv och tryck Enter"
          />
        </div>

        <label class="block space-y-1.5 text-sm sm:col-span-2">
          <span class="text-ink-300">Anteckningar</span>
          <textarea
            v-model="form.notes"
            rows="3"
            placeholder="T.ex. träffad på Tech Meetup, söker nytt uppdrag"
            class="w-full rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2.5 text-sm text-white placeholder:text-ink-400 focus:border-brand-500 focus:outline-none"
          />
        </label>
      </div>

      <p v-if="error" class="text-sm text-rose-soft">{{ error }}</p>

      <div class="flex justify-end gap-2">
        <button
          type="button"
          class="rounded-lg border border-white/10 px-3 py-2 text-sm text-ink-300 hover:text-white"
          :disabled="busy"
          @click="emit('close')"
        >
          Avbryt
        </button>
        <button
          type="button"
          class="rounded-lg bg-brand-500 px-4 py-2 text-sm font-medium text-white hover:bg-brand-600 disabled:opacity-40"
          :disabled="busy || !authenticated || !form.given_name?.trim() || !form.family_name?.trim()"
          @click="submit"
        >
          {{ busy ? 'Sparar…' : 'Lägg till' }}
        </button>
      </div>
    </div>
  </div>
</template>
