import { describeApiError } from '#shared/utils/api-error'

export function useMailRulesEditor() {
  const base = useMailApiBase()

  const showEditor = ref(false)
  const content = ref('')
  const loading = ref(false)
  const saving = ref(false)
  const error = ref<string | null>(null)
  const success = ref<string | null>(null)

  async function open() {
    showEditor.value = true
    error.value = null
    success.value = null
    loading.value = true

    try {
      const res = await $fetch<{ content: string }>(`${base}/rules`)
      content.value = res.content
    } catch (e: any) {
      error.value = describeApiError(e, `${base}/rules`)
    } finally {
      loading.value = false
    }
  }

  function close() {
    showEditor.value = false
    error.value = null
    success.value = null
  }

  /**
   * Sparar reglerna och verifierar att servern faktiskt har dem.
   *
   * Svarar servern "ok" men har inte sparat (t.ex. för att containern
   * startades om mitt i) så visas ett fel i stället för en falsk bekräftelse.
   */
  async function save() {
    saving.value = true
    error.value = null
    success.value = null

    const sent = content.value
    const url = `${base}/rules`

    try {
      const response = await $fetch<{ success: boolean; message: string; rulesCount?: number }>(url, {
        method: 'PUT',
        body: { content: sent }
      })

      // Läs tillbaka det som ligger kvar på servern.
      const stored = await $fetch<{ content: string }>(url)
      if (stored.content !== sent) {
        error.value =
          'Servern sparade inte regler exakt som du skickade. Ladda om sidan för att se vad som ligger kvar.'
        content.value = stored.content
        return
      }

      content.value = stored.content
      success.value = response.message || `Regler sparade! (${response.rulesCount || '?'} regler)`
    } catch (e: any) {
      console.error('Rules save error:', e)
      error.value = describeApiError(e, url)
    } finally {
      saving.value = false
    }
  }

  function handleTab(e: KeyboardEvent) {
    const textarea = e.target as HTMLTextAreaElement
    const start = textarea.selectionStart
    const end = textarea.selectionEnd
    const value = textarea.value

    textarea.value = value.substring(0, start) + '  ' + value.substring(end)
    textarea.selectionStart = textarea.selectionEnd = start + 2
    content.value = textarea.value
  }

  return {
    showEditor,
    content,
    loading,
    saving,
    error,
    success,
    open,
    close,
    save,
    handleTab
  }
}
