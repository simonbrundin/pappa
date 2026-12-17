<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import '@milkdown/crepe/theme/common/style.css'
import '@milkdown/crepe/theme/frame-dark.css'
import type { Crepe } from '@milkdown/crepe'

const props = withDefaults(defineProps<{
  modelValue: string
  placeholder?: string
}>(), {
  placeholder: 'Skriv dina regler här...',
})

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
}>()

const root = ref<HTMLDivElement | null>(null)
let crepe: Crepe | null = null
let unmounted = false
// Senaste värdet som komponenten och föräldern är överens om. Används för
// att inte eka tillbaka våra egna uppdateringar till föräldern.
let lastValue = props.modelValue

// Milkdowns preserveSource bevarar tomma stycken som "<br />" i markdownen.
// Regelfilen ska inte få sådana platshållare, så ta bort dem (och de extra
// blankrader de lämnar efter sig) innan markdownen skickas vidare.
function cleanMarkdown(markdown: string): string {
  return markdown
    .replace(/^[ \t]*<br\s*\/?>[ \t]*\n?/gm, '')
    .replace(/\n{3,}/g, '\n\n')
}

onMounted(async () => {
  const { Crepe, CrepeFeature } = await import('@milkdown/crepe')
  if (unmounted || !root.value) return

  crepe = new Crepe({
    root: root.value,
    defaultValue: props.modelValue,
    preserveSource: true,
    features: {
      [CrepeFeature.ImageBlock]: false,
      [CrepeFeature.Latex]: false,
    },
    featureConfigs: {
      [CrepeFeature.Placeholder]: { text: props.placeholder, mode: 'block' },
    },
  })

  crepe.on((listener) => {
    listener.markdownUpdated((_ctx, markdown) => {
      const cleaned = cleanMarkdown(markdown)
      if (cleaned === lastValue) return
      lastValue = cleaned
      emit('update:modelValue', cleaned)
    })
  })

  await crepe.create()
})

watch(() => props.modelValue, (value) => {
  if (!crepe || value === lastValue) return
  lastValue = value
  crepe.setMarkdown(value)
})

onBeforeUnmount(() => {
  unmounted = true
  if (crepe) {
    void crepe.destroy()
    crepe = null
  }
})
</script>

<template>
  <div ref="root" class="rules-editor"></div>
</template>

<style scoped>
.rules-editor {
  min-height: 420px;
}

.rules-editor :deep(.milkdown) {
  --crepe-color-background: transparent;
  --crepe-color-on-background: #cdd6f4;
  --crepe-color-surface: #1e1e2e;
  --crepe-color-surface-low: #181825;
  --crepe-color-on-surface: #cdd6f4;
  --crepe-color-on-surface-variant: #9399b2;
  --crepe-color-outline: #45475a;
  --crepe-color-primary: #89b4fa;
  --crepe-color-secondary: #313244;
  --crepe-color-on-secondary: #cdd6f4;
  --crepe-color-inverse: #cdd6f4;
  --crepe-color-on-inverse: #1e1e2e;
  --crepe-color-inline-code: #f5c2e7;
  --crepe-color-error: #f38ba8;
  --crepe-color-hover: #313244;
  --crepe-color-selected: #45475a;
  --crepe-color-inline-area: #181825;
  --crepe-font-default: 'Inter', ui-sans-serif, system-ui, -apple-system, 'Segoe UI', sans-serif;
  --crepe-font-title: 'Inter', ui-sans-serif, system-ui, -apple-system, 'Segoe UI', sans-serif;
  --crepe-font-code: 'Monaco', 'Menlo', 'Ubuntu Mono', monospace;
}

.rules-editor :deep(.milkdown .ProseMirror) {
  padding: 1rem 1.25rem;
  min-height: 420px;
  outline: none;
}

.rules-editor :deep(.milkdown h1) {
  color: #c6a0f6;
}

.rules-editor :deep(.milkdown h2) {
  color: #89b4fa;
}

.rules-editor :deep(.milkdown h3) {
  color: #89dceb;
}
</style>
