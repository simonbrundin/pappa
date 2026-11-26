<script setup lang="ts">
import type { MarknadResponse } from '#shared/types/marknad'

/**
 * Marknadsläge - hur stor är populationen och hur mycket av den har vi?
 *
 * Populationen är SCB:s Yrkesregister (anställda i IT-yrken). Den
 * innehåller inte egenföretagande konsulter, så siffran är en lägre
 * gräns. Databassidan är hur många vi faktiskt har registrerat.
 */
const { data, status } = useFetch<MarknadResponse>('/api/marknad', {
  key: 'marknad',
  default: (): MarknadResponse => ({
    scb: {
      year: '2024',
      retrieved: '',
      definition: '',
      caveat: '',
      regioner: [],
      sundsvall_history: [],
      foretagstjanster_sundsvall: 0,
      naring_sundsvall: {
        information_komunikation: 0,
        foretagstjanster: 0,
        offentlig_forvaltning: 0,
        finans_forsakring: 0,
        tillverkning: 0,
        handel: 0,
      },
      sektor_sundsvall: {
        naringslivet: 0,
        staten: 0,
        kommun: 0,
        region: 0,
      },
      it_bolag_sundsvall: 0,
      telia_sundsvall_anstallda: 0,
      egenforetagare_mellersta_norrland: {
        year: '2024',
        it_chefer: 0,
        it_specialister: 0,
        drift_support: 0,
        total: 0,
      },
    },
    db: { total: 0, by_location: [], sundsvall_by_org_kind: [] },
  }),
})

const numberFormat = new Intl.NumberFormat('sv-SE')

function format(value: number): string {
  return numberFormat.format(value)
}

/** SCB-siffrorna för Sundsvall. */
const sundsvall = computed(() => data.value?.scb.regioner.find(r => r.id === 'Sundsvall'))

/** Databasens personer i Sundsvall (ortmatchning, okänslig för versaler). */
const dbSundsvall = computed(() => {
  const row = data.value?.db.by_location.find(
    r => r.location.trim().toLowerCase() === 'sundsvall',
  )
  return { total: row?.total ?? 0, potential: row?.potential ?? 0 }
})

/** Andelen av populationen som finns i databasen. */
const coverage = computed(() => {
  const total = sundsvall.value?.total ?? 0
  if (!total) return 0
  return (dbSundsvall.value.total / total) * 100
})

/** Dela upp populationen på de tre yrkesgrupperna. */
const breakdown = computed(() => {
  const region = sundsvall.value
  if (!region) return []
  return [
    { label: 'IT-specialister', value: region.it_specialister, tone: 'brand' },
    { label: 'Drift/support/nätverk', value: region.drift_support, tone: 'mint' },
    { label: 'IT-chefer', value: region.it_chefer, tone: 'amber' },
  ]
})

// ---------------------------------------------------------------------------
// Var arbetar de? (SCB, uppmätt)
//
// Näringsgrenen finns bara på "grov nivå" per kommun: J = information och
// kommunikation (telekom + IT-företag), O = offentlig förvaltning,
// K = finans, M+N = övriga företagstjänster, B+C = tillverkning.
// ---------------------------------------------------------------------------

const naring = computed(() => data.value?.scb.naring_sundsvall)

/** Näringsgrensfördelningen, som stapel. */
const naringStapel = computed(() => {
  const n = naring.value
  const total = sundsvall.value?.total ?? 0
  if (!n || !total) return []
  const poster = [
    { label: 'Information & kommunikation', value: n.information_komunikation, tone: 'brand' },
    { label: 'Offentlig förvaltning', value: n.offentlig_forvaltning, tone: 'amber' },
    { label: 'Finans & försäkring', value: n.finans_forsakring, tone: 'ink' },
    { label: 'Företagstjänster', value: n.foretagstjanster, tone: 'mint' },
    { label: 'Tillverkning', value: n.tillverkning, tone: 'ink' },
    { label: 'Handel', value: n.handel, tone: 'ink' },
  ]
  const känd = poster.reduce((sum, p) => sum + p.value, 0)
  poster.push({
    label: 'Övriga näringsgrenar',
    value: Math.max(total - känd, 0),
    tone: 'ink',
  })
  return poster
})

/** Privat näringsliv vs offentlig sektor. */
const sektor = computed(() => {
  const s = data.value?.scb.sektor_sundsvall
  if (!s) return null
  const offentlig = s.staten + s.kommun + s.region
  return {
    privat: s.naringslivet,
    offentlig,
    staten: s.staten,
    kommun: s.kommun,
    region: s.region,
  }
})

// ---------------------------------------------------------------------------
// Hur många är konsulter? (uppskattning - inte en mätning)
//
// SCB:s tabeller per kommun ger näringsgrenen på GROV nivå, så "antal
// IT-konsulter" går inte att mäta. Det går att peka ut var konsultbolagen
// ligger: SNI 62 (information och kommunikation) - det är där både
// datakonsultbolagen (6201/6202) och telekomen (61) och media (63) sitter.
//
// Uppskattningen nedan är därför ett INTERVALL, inte en siffra:
//   övre gräns  = hela "information och kommunikation"
//   nedre gräns = J minus telekom (Telia) minus media
// Antagandena om telekom och media är just antaganden - de är skrivna
// ut här så att det går att se vad som flyttar svaret.
// ---------------------------------------------------------------------------

/** Antagande: hur många av Telias anställda i Sundsvall som är i IT-yrken. */
const antagandeTeliaIt = { min: 100, max: 150 }

/** Antagande: media och annat i "information och kommunikation". */
const antagandeMedia = { min: 0, max: 50 }

/** Intervall för anställda i IT-konsultbolag. */
const konsultIntervall = computed(() => {
  const j = naring.value?.information_komunikation ?? 0
  const min = j - antagandeTeliaIt.max - antagandeMedia.max
  const max = j - antagandeTeliaIt.min - antagandeMedia.min
  return { min: Math.max(min, 0), max, middle: Math.round((Math.max(min, 0) + max) / 2) }
})

/** Konsulentens andel av populationen, i mitten av intervallet. */
const konsultAndel = computed(() => {
  const total = sundsvall.value?.total ?? 0
  if (!total) return 0
  return (konsultIntervall.value.middle / total) * 100
})

/** Egenföretagande IT-personer - de som driver eget bolag. */
const egenforetagare = computed(() => data.value?.scb.egenforetagare_mellersta_norrland)

// ---------------------------------------------------------------------------
// Samma sak i databasen - men mätt i stället för uppskattat.
// ---------------------------------------------------------------------------

const orgKindLabels: Record<string, string> = {
  consultancy: 'Konsultbolag',
  public_sector: 'Offentlig sektor',
  academia: 'Akademi',
  vendor: 'Leverantör',
  industry: 'Privat industri',
  other: 'Övrigt',
}

const dbOrgKinds = computed(() => data.value?.db.sundsvall_by_org_kind ?? [])

/** Personer i Sundsvall som arbetar i konsultbolag. */
const dbKonsulter = computed(
  () => dbOrgKinds.value.find(row => row.kind === 'consultancy')?.count ?? 0,
)

/** Personer i Sundsvall i alla andra organisationstyper. */
const dbOvriga = computed(() => Math.max(dbSundsvall.value.total - dbKonsulter.value, 0))

/** Personer i Sundsvall per organisationstyp, med etikett. */
const dbOrgKindList = computed(() =>
  dbOrgKinds.value.map(row => ({
    label: row.kind ? (orgKindLabels[row.kind] ?? row.kind) : 'Okänd organisation',
    value: row.count,
  })),
)
</script>

<template>
  <section class="card mb-8 p-5">
    <div class="mb-4 flex flex-wrap items-baseline justify-between gap-2">
      <h2 class="text-sm font-semibold tracking-wide text-ink-100 uppercase">
        Marknadsläge · Sundsvall
      </h2>
      <p v-if="data?.scb.year" class="text-xs text-ink-400">
        SCB Yrkesregister {{ data.scb.year }}
      </p>
    </div>

    <div class="grid gap-4 sm:grid-cols-3">
      <!-- Uppskattad population -->
      <div class="rounded-xl border border-white/10 bg-white/5 p-4">
        <p class="text-xs text-ink-400">Uppskattad population</p>
        <p class="mt-1 text-3xl font-semibold text-white">
          {{ status === 'pending' ? '…' : `≈ ${format(sundsvall?.total ?? 0)}` }}
        </p>
        <p class="mt-1 text-xs text-ink-400">
          anställda i IT-yrken i Sundsvalls kommun
        </p>
      </div>

      <!-- Vad finns i databasen -->
      <div class="rounded-xl border border-white/10 bg-white/5 p-4">
        <p class="text-xs text-ink-400">I din databas</p>
        <p class="mt-1 text-3xl font-semibold text-mint-400">
          {{ status === 'pending' ? '…' : format(dbSundsvall.total) }}
        </p>
        <p class="mt-1 text-xs text-ink-400">
          personer registrerade i Sundsvall
          <template v-if="dbSundsvall.total">
            · {{ dbSundsvall.potential }} i poolen
          </template>
        </p>
      </div>

      <!-- Täckning -->
      <div class="rounded-xl border border-white/10 bg-white/5 p-4">
        <p class="text-xs text-ink-400">Täckning</p>
        <p class="mt-1 text-3xl font-semibold text-brand-400">
          {{ status === 'pending' ? '…' : `${coverage.toFixed(1)} %` }}
        </p>
        <p class="mt-1 text-xs text-ink-400">
          av den uppskattade IT-populationen
        </p>
      </div>
    </div>

    <!-- Fördelning av populationen -->
    <div v-if="sundsvall" class="mt-5">
      <div class="mb-2 flex items-center justify-between text-xs text-ink-400">
        <span>Fördelning i populationen</span>
        <span>{{ format(sundsvall.total) }} totalt</span>
      </div>
      <div class="flex h-2 overflow-hidden rounded-full bg-white/5">
        <div
          v-for="part in breakdown"
          :key="part.label"
          class="h-full"
          :class="{
            'bg-brand-500': part.tone === 'brand',
            'bg-mint-400': part.tone === 'mint',
            'bg-amber-soft': part.tone === 'amber',
          }"
          :style="{ width: `${(part.value / sundsvall.total) * 100}%` }"
          :title="`${part.label}: ${format(part.value)}`"
        />
      </div>
      <div class="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-xs text-ink-300">
        <span v-for="part in breakdown" :key="part.label" class="inline-flex items-center gap-1.5">
          <span
            class="size-2 rounded-full"
            :class="{
              'bg-brand-500': part.tone === 'brand',
              'bg-mint-400': part.tone === 'mint',
              'bg-amber-soft': part.tone === 'amber',
            }"
          />
          {{ part.label }}: {{ format(part.value) }}
        </span>
      </div>
    </div>

    <!-- Var arbetar de? - mätt -->
    <div v-if="naringStapel.length" class="mt-6">
      <div class="mb-2 flex items-center justify-between text-xs text-ink-400">
        <span>Var arbetar de? · SCB, näringsgren</span>
        <span v-if="sektor">
          privat näringsliv {{ format(sektor.privat) }} · offentlig sektor
          {{ format(sektor.offentlig) }}
        </span>
      </div>
      <div class="flex h-2 overflow-hidden rounded-full bg-white/5">
        <div
          v-for="part in naringStapel"
          :key="part.label"
          class="h-full"
          :class="{
            'bg-brand-500': part.tone === 'brand',
            'bg-mint-400': part.tone === 'mint',
            'bg-amber-soft': part.tone === 'amber',
            'bg-ink-600': part.tone === 'ink',
          }"
          :style="{
            width: `${(part.value / (sundsvall?.total ?? 1)) * 100}%`,
          }"
          :title="`${part.label}: ${format(part.value)}`"
        />
      </div>
      <div class="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-xs text-ink-300">
        <span
          v-for="part in naringStapel"
          :key="part.label"
          class="inline-flex items-center gap-1.5"
        >
          <span
            class="size-2 rounded-full"
            :class="{
              'bg-brand-500': part.tone === 'brand',
              'bg-mint-400': part.tone === 'mint',
              'bg-amber-soft': part.tone === 'amber',
              'bg-ink-600': part.tone === 'ink',
            }"
          />
          {{ part.label }}: {{ format(part.value) }}
        </span>
      </div>
    </div>

    <!-- Konsulter -->
    <div class="mt-6 grid gap-4 lg:grid-cols-2">
      <!-- Populationen: uppskattning -->
      <div class="rounded-xl border border-white/10 bg-white/5 p-4">
        <p class="text-xs text-ink-400">Konsulter i populationen · uppskattning</p>
        <p class="mt-1 text-2xl font-semibold text-white">
          ≈ {{ format(konsultIntervall.middle) }}
          <span class="text-base font-normal text-ink-400">
            ({{ konsultAndel.toFixed(0) }} %)</span>
        </p>
        <p class="mt-1 text-xs text-ink-400">
          anställda i IT-konsultbolag · intervall
          {{ format(konsultIntervall.min) }}–{{ format(konsultIntervall.max) }}
        </p>

        <p class="mt-3 text-xs leading-relaxed text-ink-400">
          <span class="text-ink-300">Det här är en uppskattning, inte en mätning.</span>
          SCB ger näringsgrenen per kommun bara på grov nivå. Alla IT-konsultbolag
          ligger i "information och kommunikation"
          ({{ format(naring?.information_komunikation ?? 0) }}), men där sitter också
          telekom och media. Intervallet fås genom att dra bort telekom och media:
          Telia har {{ format(data?.scb.telia_sundsvall_anstallda ?? 0) }} anställda i
          Sundsvall, varav {{ antagandeTeliaIt.min }}–{{ antagandeTeliaIt.max }} antas
          vara i IT-yrken, plus {{ antagandeMedia.min }}–{{ antagandeMedia.max }} i media
          och annat.
        </p>
        <p class="mt-2 text-xs leading-relaxed text-ink-400">
          De
          {{ format(naring?.foretagstjanster ?? 0) }} i "företagstjänster" är övriga
          konsultbranscher – revision, bemanning, säkerhet – inte IT, trots SCB:s
          etikett. De {{ format(sektor?.offentlig ?? 0) }} i offentlig sektor är
          anställda, inte konsulter.
        </p>
        <p class="mt-2 text-xs leading-relaxed text-ink-300">
          Utöver det: {{ format(egenforetagare?.total ?? 0) }} egenföretagande
          IT-personer i Mellersta Norrland
          ({{ egenforetagare?.year }}) – de som driver eget bolag, de klassiska
          konsulterna. De ingår inte i de {{ format(sundsvall?.total ?? 0) }}.
        </p>
      </div>

      <!-- Databasen: uppmätt -->
      <div class="rounded-xl border border-white/10 bg-white/5 p-4">
        <p class="text-xs text-ink-400">Konsulter i din databas · uppmätt</p>
        <p class="mt-1 text-2xl font-semibold text-mint-400">
          {{ format(dbKonsulter) }} av {{ format(dbSundsvall.total) }}
        </p>
        <p class="mt-1 text-xs text-ink-400">
          personer i Sundsvall sitter i organisationer av typen konsultbolag
          ({{ dbSundsvall.total ? ((dbKonsulter / dbSundsvall.total) * 100).toFixed(0) : 0 }} %)
        </p>

        <div class="mt-3 flex h-2 overflow-hidden rounded-full bg-white/5">
          <div
            class="h-full bg-mint-400"
            :style="{
              width: `${dbSundsvall.total ? (dbKonsulter / dbSundsvall.total) * 100 : 0}%`,
            }"
            :title="`Konsultbolag: ${format(dbKonsulter)}`"
          />
          <div
            class="h-full bg-brand-500"
            :style="{
              width: `${dbSundsvall.total ? (dbOvriga / dbSundsvall.total) * 100 : 0}%`,
            }"
            :title="`Övriga: ${format(dbOvriga)}`"
          />
        </div>

        <dl class="mt-3 space-y-1 text-xs text-ink-300">
          <div
            v-for="row in dbOrgKindList"
            :key="row.label"
            class="flex justify-between gap-3"
          >
            <dt>{{ row.label }}</dt>
            <dd class="font-medium text-ink-100">{{ format(row.value) }}</dd>
          </div>
        </dl>

        <p class="mt-3 text-xs text-ink-400">
          Databasen är en frölista, inte ett register – den är skev mot
          konsultbolag, eftersom det är där man hittar personer att rekrytera.
        </p>
      </div>
    </div>

    <!-- Kontext och förbehåll -->
    <p class="mt-5 text-xs leading-relaxed text-ink-400">
      Källa: SCB Yrkesregister (BAS), tabell AM0208D/YREG56BAS (näringsgren),
      YREG59BAS (sektor), AM0208S/YREG02EGF12BAS (egna företagare), hämtat
      {{ data?.scb.retrieved }}.
      {{ data?.scb.caveat }}
      <template v-if="sundsvall">
        Jämförelse: Västernorrlands län {{ format(data?.scb.regioner[1]?.total ?? 0) }}, riket
        {{ format(data?.scb.regioner[2]?.total ?? 0) }}.
      </template>
    </p>
  </section>
</template>
