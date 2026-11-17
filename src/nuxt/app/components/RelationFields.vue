<script setup lang="ts">
import { MAX_STRENGTH, MIN_STRENGTH, RELATION_TYPES, strengthBand } from '#shared/utils/relations'

/**
 * Fälten för en relation: styrka, typ och anteckning.
 *
 * Utdraget till en egen komponent så att dialogen kan använda samma
 * fält både när man lägger till en relation till en vald kandidat och
 * när man skapar ett par från gränssnittet.
 */
const strength = defineModel<number>('strength', { required: true })
const relationType = defineModel<string>('relationType', { required: true })
const note = defineModel<string>('note', { required: true })

/** Styrkan som prickar: "●●●●○○○○○○". */
function dots(value: number): string {
  return '●'.repeat(value) + '○'.repeat(MAX_STRENGTH - value)
}
</script>

<template>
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
      {{ dots(strength) }} - {{ strengthBand(strength) }}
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
</template>
