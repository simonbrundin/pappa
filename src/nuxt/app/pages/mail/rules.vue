<script setup lang="ts">
import { useMailRulesEditor } from '~/composables/useMailRulesEditor'

const router = useRouter()

const {
  content,
  loading,
  saving,
  error,
  success,
  open,
  save
} = useMailRulesEditor()

onMounted(() => {
  open()
})

function handleBack() {
  router.push('/personer')
}

async function handleSave() {
  // Ingen automatisk navigering - resultatet (eller felet) ska synas innan
  // sidan byts ut, annars ser det ut som att sparningen bara försvann.
  await save()
}
</script>

<template>
  <div class="container">
    <header>
      <h1>📝 Redigera Regler</h1>
    </header>

    <div v-if="loading" class="loading">
      Laddar...
    </div>

    <div v-else class="editor-container">
      <div class="editor-pane">
        <h3>Regler (Markdown)</h3>
        <div class="editor-frame">
          <RulesEditor v-model="content" placeholder="Skriv dina regler här..." />
        </div>
      </div>

      <div v-if="error" class="error">
        ❌ {{ error }}
      </div>

      <div v-if="success" class="success">
        ✅ {{ success }}
      </div>

      <div class="actions">
        <button @click="handleSave" :disabled="saving" class="btn-save">
          {{ saving ? 'Sparar...' : '💾 Spara regler' }}
        </button>
        <button @click="handleBack" class="btn-cancel">
          Tillbaka
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.container {
  max-width: 1200px;
  margin: 0 auto;
  padding: 2rem;
}

header {
  display: flex;
  align-items: center;
  gap: 1.5rem;
  margin-bottom: 2rem;
}

h1 {
  font-size: 1.75rem;
  color: #fff;
}

.loading {
  text-align: center;
  padding: 4rem;
  color: #888;
}

.editor-container {
  display: flex;
  flex-direction: column;
  gap: 1.5rem;
}

.editor-pane {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.editor-pane h3 {
  color: #888;
  font-size: 0.85rem;
  font-weight: 500;
  text-transform: uppercase;
  letter-spacing: 0.05em;
}

.editor-frame {
  border: 1px solid #333;
  border-radius: 12px;
  background: #1a1a1a;
  overflow: hidden;
}

.editor-frame:focus-within {
  border-color: #667eea;
}

.error {
  background: rgba(239, 68, 68, 0.1);
  border: 1px solid #ef4444;
  border-radius: 8px;
  padding: 0.75rem 1rem;
  color: #ef4444;
}

.success {
  background: rgba(34, 197, 94, 0.1);
  border: 1px solid #22c55e;
  border-radius: 8px;
  padding: 0.75rem 1rem;
  color: #22c55e;
}

.actions {
  display: flex;
  gap: 1rem;
  justify-content: flex-end;
}

.btn-save {
  padding: 0.75rem 1.5rem;
  border-radius: 8px;
  border: none;
  background: linear-gradient(135deg, #22c55e 0%, #16a34a 100%);
  color: #fff;
  font-size: 1rem;
  font-weight: 600;
  cursor: pointer;
  transition: transform 0.2s;
}

.btn-save:hover:not(:disabled) {
  transform: translateY(-2px);
}

.btn-save:disabled {
  opacity: 0.7;
  cursor: not-allowed;
}

.btn-cancel {
  padding: 0.75rem 1.5rem;
  border-radius: 8px;
  border: 1px solid #333;
  background: transparent;
  color: #888;
  font-size: 1rem;
  cursor: pointer;
  transition: border-color 0.2s, color 0.2s;
}

.btn-cancel:hover {
  border-color: #666;
  color: #fff;
}
</style>
