<script setup lang="ts">
import type { Analysis, Decision, Email, EmailDetail } from '~/composables/useMailEmailProcessing'

const props = defineProps<{
  analysis?: Analysis | null
  detail?: EmailDetail | null
  email?: Email
  body: string
  bodyLoading: boolean
  bodyError?: string | null
  decision?: Decision
  lastDecision?: { uid: number; state: string; message?: string } | null
  deciding: boolean
  analyzing: boolean
  index: number
  total: number
  /** Antal mejl som fortfarande väntar på ett beslut. */
  pending: number
  /** Sant när kön är slut - inga fler mejl att granska. */
  done: boolean
  /** Antal mejl som fått ett beslut (accepterade eller nekade). */
  decidedCount: number
}>()

const emit = defineEmits<{
  (e: 'decide', decision: 'approve' | 'deny'): void
  (e: 'feedback'): void
  (e: 'previous'): void
  (e: 'next'): void
  (e: 'close'): void
}>()

const { render } = useMarkdown()

// Brevtexten är markdown - den renderas så att rubriker, listor och länkar
// ser ut som de ska.
const renderedBody = computed(() => render(props.body))

const decided = computed(
  () => props.decision?.state === 'approved' || props.decision?.state === 'denied'
)

// Acceptera är meningslöst om AI:t inte föreslogit någon åtgärd - då ska
// användaren neka (eller hoppa över) i stället.
const hasActions = computed(() => (props.analysis?.actions?.length ?? 0) > 0)
// Resultatet av det senaste beslutet - visas tills nästa mejl granskas.
const lastDecisionText = computed(() => {
  const d = props.lastDecision
  if (!d) return null
  if (d.state === 'approved') return '✅ Godkänt - åtgärderna kördes.'
  if (d.state === 'denied') return '🚫 Avböjt - inget gjordes med mejlet.'
  if (d.state === 'error') return `❌ ${d.message ?? 'Beslutet kunde inte sparas.'}`
  return null
})
</script>

<template>
  <section class="card p-5 sm:p-6">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <p class="text-xs uppercase tracking-wider text-ink-400">
        <template v-if="done">Klart</template>
        <template v-else>Mejl {{ index + 1 }} av {{ total }}</template>
        <span v-if="!done && pending > 0" class="text-ink-300">
          · {{ pending }} kvar
        </span>
      </p>
      <div class="flex items-center gap-2">
        <button
          type="button"
          class="rounded-xl border border-white/10 px-3 py-1.5 text-xs font-semibold text-ink-300 transition hover:border-brand-500/50 hover:text-white disabled:cursor-not-allowed disabled:opacity-40"
          :disabled="index === 0 || done"
          @click="emit('previous')"
        >
          ← Föregående
        </button>
        <button
          type="button"
          class="rounded-xl border border-white/10 px-3 py-1.5 text-xs font-semibold text-ink-300 transition hover:border-brand-500/50 hover:text-white disabled:cursor-not-allowed disabled:opacity-40"
          :disabled="done || index >= total - 1"
          @click="emit('next')"
        >
          Nästa →
        </button>
        <button
          type="button"
          class="rounded-xl border border-white/10 px-3 py-1.5 text-xs font-semibold text-ink-400 transition hover:border-white/25 hover:text-white"
          @click="emit('close')"
        >
          Stäng
        </button>
      </div>
    </div>

    <!-- Klart - kön är genomgången -->
    <div v-if="done" class="py-10 text-center">
      <p class="text-3xl">🎉</p>
      <p class="mt-3 text-lg font-semibold text-white">Alla mejl är genomgångna</p>
      <p class="mt-1 text-sm text-ink-300">
        Du gick igenom {{ total }} mejl - {{ decidedCount }} beslutade och
        {{ total - decidedCount }} hoppade över.
      </p>
      <button
        type="button"
        class="mt-6 rounded-xl border border-white/10 px-4 py-2 text-sm font-semibold text-ink-200 transition hover:border-brand-500/50 hover:text-white"
        @click="emit('close')"
      >
        Stäng granskningen
      </button>
    </div>

    <!-- Analyserar nästa mejl -->
    <div v-else-if="analyzing" class="py-16 text-center">
      <p class="text-3xl">🤖</p>
      <p class="mt-3 text-sm text-ink-300">Analyserar mejlet…</p>
    </div>

    <!-- Mejlet kunde inte analyseras -->
    <div v-else-if="!analysis" class="py-16 text-center">
      <p class="text-3xl">⚠️</p>
      <p class="mt-3 text-sm text-ink-300">
        Mejlet kunde inte analyseras - gå vidare med nästa.
      </p>
      <button
        type="button"
        class="mt-6 rounded-xl border border-white/10 px-4 py-2 text-sm font-semibold text-ink-200 transition hover:border-brand-500/50 hover:text-white"
        @click="emit('next')"
      >
        Nästa →
      </button>
    </div>

    <!-- Mejlet som granskas -->
    <div v-else class="grid gap-6 lg:grid-cols-[minmax(0,1fr)_15rem]">
      <div class="min-w-0">
        <p
          v-if="lastDecisionText"
          class="mb-4 rounded-xl border border-white/8 bg-ink-950/40 px-3 py-2 text-xs text-ink-300"
        >
          {{ lastDecisionText }}
        </p>

        <!-- Titeln på mejlet -->
        <h2 class="text-xl font-semibold tracking-tight text-white sm:text-2xl">
          {{ analysis?.subject || detail?.subject || email?.subject || '(inget ämne)' }}
        </h2>
        <p class="mt-1 text-sm text-ink-400">
          {{ analysis?.from || detail?.from || email?.from }}
          <span v-if="detail?.date || email?.date">
            · {{ detail?.date || email?.date }}
          </span>
        </p>

        <!-- Resonemanget bakom de rekommenderade åtgärderna -->
        <div class="mt-5">
          <h3 class="text-xs font-bold uppercase tracking-wider text-ink-300">
            Resonemang
          </h3>
          <p
            v-if="analysis?.motivation"
            class="mt-2 text-sm leading-relaxed text-ink-100"
          >
            {{ analysis.motivation }}
          </p>
          <p
            v-else-if="analysis?.description"
            class="mt-2 text-sm leading-relaxed text-ink-300"
          >
            {{ analysis.description }}
          </p>
          <p v-else class="mt-2 text-sm text-ink-400">AI:t gav ingen förklaring.</p>

          <div class="mt-3 flex flex-wrap items-center gap-2">
            <span
              v-if="analysis?.rule"
              class="chip border-brand-500/40 bg-brand-500/15 text-brand-400"
            >
              {{ analysis.rule }}
            </span>
            <span
              v-if="analysis?.confidence"
              class="chip border-white/10 bg-white/5 text-ink-300"
            >
              {{ analysis.confidence }}
            </span>
          </div>

          <p
            v-if="analysis?.condition"
            class="mt-2 text-xs leading-relaxed text-ink-400"
          >
            Villkor: {{ analysis.condition }}
          </p>

          <p v-if="analysis?.error" class="mt-2 text-xs text-rose-soft">
            ⚠️ {{ analysis.error }}
          </p>
        </div>

        <!-- Rekommenderade åtgärder -->
        <div class="mt-5 rounded-xl border border-white/8 bg-ink-950/40 p-4">
          <h3 class="text-xs font-bold uppercase tracking-wider text-ink-300">
            Rekommenderade åtgärder
          </h3>

          <ul v-if="(analysis?.actions?.length ?? 0) > 0" class="mt-2 space-y-1.5">
            <li
              v-for="action in analysis!.actions"
              :key="action.type"
              class="relative pl-4 text-sm leading-relaxed text-ink-100 before:absolute before:left-0 before:text-brand-400 before:content-['▸']"
            >
              {{ action.description }}
            </li>
          </ul>
          <p v-else class="mt-2 text-sm text-ink-400">Inga åtgärder föreslagna.</p>
        </div>

        <!-- Innehållet i mejlet -->
        <div class="mt-5">
          <h3 class="text-xs font-bold uppercase tracking-wider text-ink-300">
            Innehåll
          </h3>

          <div
            v-if="bodyLoading"
            class="mt-2 rounded-xl border border-white/8 bg-ink-950/40 p-4 text-sm text-ink-400"
          >
            ⏳ Hämtar brevtexten…
          </div>

          <p v-else-if="bodyError" class="mt-2 text-sm text-rose-soft">
            ⚠️ {{ bodyError }}
          </p>

          <div
            v-else-if="body"
            class="markdown-body mt-2 max-h-96 overflow-auto rounded-xl border border-white/8 bg-ink-950/40 p-4"
            v-html="renderedBody"
          />

          <p v-else class="mt-2 text-sm text-ink-400">Mejlet saknar brödtext.</p>
        </div>

        <!-- Innehållet bakom länkarna i mejlet -->
        <div v-if="(analysis?.links?.length ?? 0) > 0" class="mt-5">
          <h3 class="text-xs font-bold uppercase tracking-wider text-ink-300">
            Innehåll från länkar
          </h3>
          <p class="mt-1 text-xs text-ink-400">
            Agenten hämtade det här från länkarna i mejlet.
          </p>
          <details
            v-for="link in analysis!.links"
            :key="link.url"
            class="mt-2 rounded-xl border border-white/8 bg-ink-950/40 p-4"
          >
            <summary class="cursor-pointer text-sm font-semibold text-ink-100">
              {{ link.site || 'Länk' }} · {{ link.url }}
            </summary>
            <pre
              class="mt-3 max-h-80 overflow-auto whitespace-pre-wrap break-words text-xs leading-relaxed text-ink-300"
            >{{ link.text }}</pre>
          </details>
        </div>
      </div>

      <!-- Beslutsknappar -->
      <aside class="lg:sticky lg:top-6 lg:self-start">
        <div class="flex flex-row gap-2 lg:flex-col">
          <button
            type="button"
            class="flex-1 rounded-xl bg-gradient-to-br from-mint-400 to-mint-400/70 px-4 py-3 text-sm font-semibold text-ink-950 transition hover:brightness-110 disabled:cursor-not-allowed disabled:opacity-40"
            :disabled="deciding || decided || analyzing"
            :title="hasActions ? undefined : 'AI:t föreslog ingen åtgärd - att acceptera gör inget med mejlet'"
            @click="emit('decide', 'approve')"
          >
            ✓ Acceptera
          </button>
          <button
            type="button"
            class="flex-1 rounded-xl bg-gradient-to-br from-brand-500 to-brand-500/70 px-4 py-3 text-sm font-semibold text-ink-950 transition hover:brightness-110 disabled:cursor-not-allowed disabled:opacity-40"
            :disabled="deciding || decided || analyzing"
            @click="emit('decide', 'deny')"
          >
            ✕ Neka
          </button>
          <button
            type="button"
            class="flex-1 rounded-xl border border-white/10 px-4 py-3 text-sm font-semibold text-ink-200 transition hover:border-brand-500/50 hover:text-white disabled:cursor-not-allowed disabled:opacity-40"
            :disabled="deciding || decided || analyzing"
            @click="emit('feedback')"
          >
            💬 Justera med AI
          </button>
        </div>

        <p
          v-if="decision"
          class="mt-3 text-center text-xs leading-tight"
          :class="{
            'text-mint-400': decision.state === 'approved',
            'text-ink-400': decision.state === 'denied',
            'text-rose-soft': decision.state === 'error',
          }"
        >
          <template v-if="decision.state === 'approved'">✅ Godkänd</template>
          <template v-else-if="decision.state === 'denied'">🚫 Avböjd</template>
          <template v-else-if="decision.state === 'error'">
            ❌ {{ decision.message }}
          </template>
        </p>

        <p class="mt-3 text-center text-xs leading-relaxed text-ink-400">
          <template v-if="hasActions">
            Acceptera kör de rekommenderade åtgärderna, Neka hoppar över mejlet.
            Efter ditt beslut analyseras nästa mejl. Justera med AI startar en
            konversation där du kan säga vad som inte funkade - AI:t uppdaterar
            reglerna och analyserar om mejlet.
          </template>
          <template v-else>
            AI:t föreslog ingen åtgärd för det här mejlet - att acceptera gör
            inget med det. Neka går vidare till nästa mejl.
          </template>
        </p>
      </aside>
    </div>
  </section>
</template>

<style scoped>
/*
 * Markdown-innehållet sätts in med v-html, så stylen måste gå förbi scoped-
 * attributet. Därför skrivs reglerna med :deep().
 */
.markdown-body {
  font-size: 0.875rem;
  line-height: 1.7;
  color: var(--color-ink-100);
  overflow-wrap: break-word;
}

.markdown-body :deep(h1),
.markdown-body :deep(h2),
.markdown-body :deep(h3),
.markdown-body :deep(h4),
.markdown-body :deep(h5),
.markdown-body :deep(h6) {
  margin: 1rem 0 0.5rem;
  font-weight: 600;
  line-height: 1.3;
  color: #fff;
}

.markdown-body :deep(h1) { font-size: 1.35rem; }
.markdown-body :deep(h2) { font-size: 1.2rem; }
.markdown-body :deep(h3) { font-size: 1.05rem; }
.markdown-body :deep(h4) { font-size: 0.95rem; }

.markdown-body :deep(> :first-child) { margin-top: 0; }

.markdown-body :deep(p) { margin: 0 0 0.75rem; }

.markdown-body :deep(ul),
.markdown-body :deep(ol) {
  margin: 0 0 0.75rem;
  padding-left: 1.35rem;
}

.markdown-body :deep(ul) { list-style: disc; }
.markdown-body :deep(ol) { list-style: decimal; }
.markdown-body :deep(li) { margin: 0.2rem 0; }

.markdown-body :deep(a) {
  color: var(--color-brand-400);
  text-decoration: underline;
  text-underline-offset: 2px;
  transition: color 0.15s ease;
}

.markdown-body :deep(a:hover) { color: #fff; }

.markdown-body :deep(strong) { color: #fff; font-weight: 600; }

.markdown-body :deep(em) { font-style: italic; }

.markdown-body :deep(code) {
  border-radius: 0.375rem;
  background: rgba(255, 255, 255, 0.08);
  padding: 0.1rem 0.35rem;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 0.8rem;
}

.markdown-body :deep(pre) {
  margin: 0 0 0.75rem;
  overflow-x: auto;
  border-radius: 0.75rem;
  background: rgba(0, 0, 0, 0.35);
  padding: 0.75rem;
}

.markdown-body :deep(pre code) { background: none; padding: 0; }

.markdown-body :deep(blockquote) {
  margin: 0 0 0.75rem;
  border-left: 3px solid var(--color-brand-500);
  padding-left: 0.85rem;
  color: var(--color-ink-300);
}

.markdown-body :deep(hr) {
  margin: 1rem 0;
  border: 0;
  border-top: 1px solid rgba(255, 255, 255, 0.1);
}

.markdown-body :deep(img) { max-width: 100%; border-radius: 0.75rem; }

.markdown-body :deep(table) {
  width: 100%;
  margin-bottom: 0.75rem;
  border-collapse: collapse;
}

.markdown-body :deep(th),
.markdown-body :deep(td) {
  border: 1px solid rgba(255, 255, 255, 0.1);
  padding: 0.35rem 0.5rem;
  text-align: left;
}
</style>
