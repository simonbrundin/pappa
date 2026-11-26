<script setup lang="ts">
import type { FeedbackMessage } from '~/composables/useMailEmailProcessing'

const props = defineProps<{
  open: boolean
  messages: FeedbackMessage[]
  sending: boolean
  error?: string | null
  rulesUpdated: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'send', message: string): void
}>()

const draft = ref('')
const { render } = useMarkdown()

// Svaren renderas som markdown - AI:t skriver ofta listor och rubriker.
const renderedMessages = computed(() =>
  props.messages.map(message => ({ ...message, html: render(message.content) }))
)

function send() {
  const text = draft.value.trim()
  if (!text || props.sending) return
  emit('send', text)
  draft.value = ''
}
</script>

<template>
  <Teleport to="body">
    <div
      v-if="open"
      class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4 backdrop-blur-sm"
      @click.self="emit('close')"
    >
      <section
        class="card flex max-h-[85vh] w-full max-w-2xl flex-col overflow-hidden border-brand-500/30"
      >
        <header class="flex items-start justify-between gap-4 border-b border-white/8 px-5 py-4">
          <div>
            <h2 class="text-base font-semibold text-white">Justera med AI</h2>
            <p class="mt-0.5 text-xs text-ink-400">
              Berätta vad som inte fungerade. AI:t svarar, uppdaterar reglerna och
              analyserar om mejlet.
            </p>
          </div>
          <button
            type="button"
            class="rounded-xl border border-white/10 px-3 py-1.5 text-xs font-semibold text-ink-300 transition hover:border-brand-500/50 hover:text-white"
            @click="emit('close')"
          >
            Stäng
          </button>
        </header>

        <div class="min-h-0 flex-1 space-y-3 overflow-y-auto px-5 py-4">
          <p
            v-if="messages.length === 0"
            class="text-sm leading-relaxed text-ink-300"
          >
            Vad var det som inte fungerade med analysen eller de rekommenderade
            åtgärderna? Skriv på vanlig svenska - AI:t skriver om reglerna utifrån
            det du säger.
          </p>

          <div
            v-for="(message, index) in renderedMessages"
            :key="index"
            class="flex"
            :class="message.role === 'user' ? 'justify-end' : 'justify-start'"
          >
            <div
              class="max-w-[85%] rounded-2xl px-4 py-3 text-sm leading-relaxed"
              :class="
                message.role === 'user'
                  ? 'bg-brand-500/20 text-ink-100'
                  : 'border border-white/8 bg-ink-950/40 text-ink-100'
              "
            >
              <!-- eslint-disable-next-line vue/no-v-html -->
              <div class="markdown-body" v-html="message.html" />
            </div>
          </div>

          <p v-if="sending" class="text-xs text-ink-400">AI:t tänker…</p>

          <p
            v-if="rulesUpdated"
            class="rounded-xl border border-mint-400/30 bg-mint-400/10 px-3 py-2 text-xs text-mint-400"
          >
            ✅ Reglerna är uppdaterade och mejlet är analyserat om med de nya
            reglerna. Se den nya rekommendationen i granskningsvyn.
          </p>

          <p
            v-if="error"
            class="rounded-xl border border-rose-soft/30 bg-rose-soft/10 px-3 py-2 text-xs text-rose-soft"
          >
            ⚠️ {{ error }}
          </p>
        </div>

        <footer class="border-t border-white/8 px-5 py-4">
          <textarea
            v-model="draft"
            rows="3"
            placeholder="Vad borde AI:t ha gjort i stället?"
            class="w-full resize-none rounded-xl border border-white/10 bg-ink-950/60 px-3 py-2 text-sm text-ink-100 placeholder:text-ink-400 focus:border-brand-500/60 focus:outline-none"
            :disabled="sending"
            @keydown.enter.exact.prevent="send"
          />
          <div class="mt-3 flex items-center justify-end gap-2">
            <button
              type="button"
              class="rounded-xl border border-white/10 px-4 py-2 text-sm font-semibold text-ink-300 transition hover:border-brand-500/50 hover:text-white"
              @click="emit('close')"
            >
              Stäng
            </button>
            <button
              type="button"
              class="rounded-xl bg-gradient-to-br from-brand-500 to-mint-400 px-4 py-2 text-sm font-semibold text-ink-950 transition hover:brightness-110 disabled:cursor-not-allowed disabled:opacity-40"
              :disabled="sending || draft.trim() === ''"
              @click="send"
            >
              Skicka
            </button>
          </div>
        </footer>
      </section>
    </div>
  </Teleport>
</template>

<style scoped>
/*
 * Markdown-innehållet sätts in med v-html, så stylen måste gå förbi scoped-
 * attributet. Därför skrivs reglerna med :deep().
 */
.markdown-body {
  font-size: 0.875rem;
  line-height: 1.7;
  overflow-wrap: break-word;
}

.markdown-body :deep(p) {
  margin: 0 0 0.5rem;
}

.markdown-body :deep(p:last-child) {
  margin-bottom: 0;
}

.markdown-body :deep(ul),
.markdown-body :deep(ol) {
  margin: 0 0 0.5rem;
  padding-left: 1.25rem;
}

.markdown-body :deep(ul) { list-style: disc; }
.markdown-body :deep(ol) { list-style: decimal; }

.markdown-body :deep(strong) {
  color: #fff;
  font-weight: 600;
}

.markdown-body :deep(code) {
  border-radius: 0.375rem;
  background: rgba(255, 255, 255, 0.08);
  padding: 0.1rem 0.35rem;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 0.8rem;
}

.markdown-body :deep(a) {
  color: var(--color-brand-400);
  text-decoration: underline;
}
</style>
