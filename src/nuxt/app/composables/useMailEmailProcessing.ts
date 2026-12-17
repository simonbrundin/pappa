export interface Email {
  /** Unikt id - "u<uid>" för riktiga mejl, "x<parent>-<depth>-<nr>" för expanderade. */
  id?: string
  uid: number
  subject: string
  from: string
  date: string
  has_attachment: boolean
  folder: string
  /** Sant för mejl som expanderats ur en bifogad .eml-fil. */
  expanded?: boolean
  /** Sant för en kopia av en bifogad .eml-fil som lagts in i mappen. */
  expanded_copy?: boolean
  /** UID:t på moderposten för ett expanderat mejl. */
  parent_uid?: number
  /** Filnamnet på .eml-bilagan som mejlet expanderades ur. */
  attachment?: string
  /** Hur djupt i bilagekedjan mejlet ligger (1 = direkt bilaga). */
  depth?: number
  /** Brödtexten - finns bara för expanderade mejl. */
  body?: string
}

export interface SuggestedAction {
  type: string
  description: string
}

/** Innehållet agenten hämtade bakom en länk i mejlet. */
export interface LinkContent {
  url: string
  site: string
  text: string
}

export interface Analysis {
  uid: number
  subject: string
  from: string
  folder: string
  matched: boolean
  rule: string
  condition: string
  description: string
  motivation: string
  confidence: string
  actions: SuggestedAction[]
  error?: string
  /** Innehållet bakom länkarna i mejlet - tomt om inga länkar hämtades. */
  links?: LinkContent[]
}

/** Ett mejl i sin helhet - används när ett mejl granskas ensamt. */
export interface EmailDetail {
  uid: number
  subject: string
  from: string
  to?: string
  date: string
  body?: string
  has_attachment?: boolean
}

export type DecisionState = 'pending' | 'approved' | 'denied' | 'error'

export interface Decision {
  state: DecisionState
  message?: string
}

/** Svar från GET /accounts/{konto}/state - den sparade granskningen. */
interface PersistedReview {
  folder?: string
  queue?: number[]
  analyses?: Analysis[]
  decisions?: Record<string, Decision>
  skipped?: number[]
  activeIndex?: number
}

/** Ett meddelande i konversationen med AI:t om en analys. */
export interface FeedbackMessage {
  role: 'user' | 'assistant'
  content: string
}

import { describeApiError } from '#shared/utils/api-error'

export function useMailEmailProcessing() {
  const base = useMailApiBase()
  const { currentAccount, folder } = useMailAccounts()

  // Fallback-konto om inget är valt - konfigureras i nuxt.config.ts.
  const defaultAccount = useRuntimeConfig().public.mailDefaultAccount

  const emails = ref<Email[]>([])
  const loading = ref(false)
  const analyzing = ref(false)
  const error = ref<string | null>(null)
  const analyses = ref<Record<number, Analysis>>({})
  const decisions = ref<Record<number, Decision>>({})
  const decidingUid = ref<number | null>(null)

  // Granskning: mejlen processas ett i taget. Kön är UID:er i den ordning
  // de ska granskas - analysen för ett mejl hämtas först när det granskas.
  const reviewing = ref(false)
  const queue = ref<number[]>([])
  const activeIndex = ref(0)
  const analyzingNext = ref(false)
  const details = ref<Record<number, EmailDetail>>({})
  const bodyLoading = ref(false)
  const bodyError = ref<string | null>(null)

  // lastDecision är det senaste beslutet - det visas i granskningsvyn så att
  // användaren ser vad som hände med mejlet hen just tog ställning till.
  const lastDecision = ref<{ uid: number; state: DecisionState; message?: string } | null>(null)

  // Konversationen med AI:t om en analys. Användaren berättar vad som inte
  // fungerade, och AI:t svarar, uppdaterar reglerna och analyserar om mejlet
  // med de nya reglerna.
  const feedbackOpen = ref(false)
  const feedbackUid = ref<number | null>(null)
  const feedbackMessages = ref<FeedbackMessage[]>([])
  const feedbackSending = ref(false)
  const feedbackError = ref<string | null>(null)
  const feedbackRulesUpdated = ref(false)

  // skipped är mejl användaren hoppat över manuellt - de behöver inte
  // granskas, men kan beslutas om man går tillbaka till dem.
  const skipped = ref<Set<number>>(new Set())

  // restoreVersion ökar när en återställning är på väg eller avbryts, så
  // att ett sent svar från servern inte skriver över nyare val.
  let restoreVersion = 0

  // När kontot eller mappen byts: töm listan och återställ den sparade
  // granskningen från servern. Annars visas mejl från det gamla kontot
  // under det nya kontots namn tills användaren trycker "Hämta mejl".
  watch([currentAccount, folder], async () => {
    emails.value = []
    analyses.value = {}
    decisions.value = {}
    error.value = null
    resetReview()
    await restoreReview()
  }, { immediate: true })

  // resetReview stänger granskningen och glömmer hämtade brevtexter.
  function resetReview() {
    restoreVersion++
    reviewing.value = false
    queue.value = []
    activeIndex.value = 0
    details.value = {}
    bodyError.value = null
    lastDecision.value = null
    skipped.value = new Set()
    feedbackOpen.value = false
  }

  // accountPath is the account name used in the API calls. It follows the
  // account selected in the UI.
  function accountPath(): string {
    return currentAccount.value || defaultAccount
  }

  // restoreReview hämtar den sparade granskningen (kö, analyser, beslut,
  // hoppade mejl och position) från servern. Det gör att en omstart av
  // mailagenten eller en omladdning av sidan inte tappar granskningen.
  async function restoreReview() {
    const account = accountPath()
    const currentFolder = folder.value
    if (!account || !currentFolder) return

    const version = ++restoreVersion
    try {
      const res = await $fetch<PersistedReview>(
        `${base}/accounts/${encodeURIComponent(account)}/state`,
        { query: { folder: currentFolder } }
      )
      if (version !== restoreVersion) return
      if (accountPath() !== account || folder.value !== currentFolder) return

      const analysisMap: Record<number, Analysis> = {}
      for (const analysis of res.analyses ?? []) {
        analysisMap[analysis.uid] = analysis
      }
      const decisionMap: Record<number, Decision> = {}
      for (const [uid, decision] of Object.entries(res.decisions ?? {})) {
        decisionMap[Number(uid)] = decision
      }

      analyses.value = analysisMap
      decisions.value = decisionMap
      skipped.value = new Set(res.skipped ?? [])
      queue.value = res.queue ?? []
      activeIndex.value = Math.min(res.activeIndex ?? 0, queue.value.length)
      lastDecision.value = null
      feedbackOpen.value = false

      if (queue.value.length > 0) {
        reviewing.value = true
        await fetchEmails()
        await loadDetail()
      } else {
        reviewing.value = false
        activeIndex.value = 0
      }
    } catch {
      // Ingen sparad granskning än (eller servern svarar inte) - listvyn
      // fungerar som vanligt.
    }
  }

  // saveProgress sparar positionen i kön och manuellt hoppade mejl på
  // servern, så att granskningen kan återupptas efter en omstart.
  async function saveProgress() {
    const account = accountPath()
    if (!account || !folder.value) return

    try {
      await $fetch(`${base}/accounts/${encodeURIComponent(account)}/progress`, {
        method: 'POST',
        body: {
          folder: folder.value,
          activeIndex: activeIndex.value,
          skipped: [...skipped.value]
        }
      })
    } catch {
      // Progress är en bekvämlighet - ett misslyckat anrop ska inte stoppa
      // granskningen. Nästa navigering försöker spara igen.
    }
  }

  async function fetchEmails() {
    loading.value = true
    error.value = null

    try {
      const res = await $fetch<{ emails: Email[] }>(
        `${base}/accounts/${encodeURIComponent(accountPath())}/folders/${encodeURIComponent(folder.value)}/emails`,
        { query: { limit: 50 } }
      )
      emails.value = res.emails
    } catch (e: any) {
      error.value = e.message || 'Failed to fetch emails'
    } finally {
      loading.value = false
    }
  }

  // analyzeEmails starts the processing. The server only analyses the first
  // email in the folder and returns the queue of emails to work through - the
  // next one is analysed when the user has decided on the current one.
  async function analyzeEmails() {
    analyzing.value = true
    error.value = null
    analyses.value = {}
    decisions.value = {}
    resetReview()

    try {
      const res = await $fetch<{ results?: Analysis[]; queue?: number[] }>(
        `${base}/accounts/${encodeURIComponent(accountPath())}/analyze`,
        {
          method: 'POST',
          body: { folder: folder.value, limit: 10 }
        }
      )

      const results = res.results ?? []
      const map: Record<number, Analysis> = {}
      for (const analysis of results) {
        map[analysis.uid] = analysis
      }
      analyses.value = map
      queue.value = res.queue ?? results.map(a => a.uid)

      if (results.length === 0) {
        error.value = 'Inga mejl hittades att analysera i mappen.'
      } else {
        // Granska ett mejl i taget - listan med hela brevlådan döljs.
        reviewing.value = true
        activeIndex.value = 0
        // Brevlådan hämtas också - annars syns ingen lista när granskningen
        // stängs, eftersom listvyn bygger på samma mejl.
        await fetchEmails()
        await loadDetail()
      }
    } catch (e: any) {
      error.value = e.message || 'Failed to analyze emails'
    } finally {
      analyzing.value = false
    }
  }

  // analyzeUid asks the AI to analyse one specific email. The result is
  // cached so that moving back and forth doesn't cost another AI call.
  async function analyzeUid(uid: number): Promise<boolean> {
    if (analyses.value[uid]) return true

    analyzingNext.value = true
    error.value = null
    try {
      const res = await $fetch<{ results?: Analysis[] }>(
        `${base}/accounts/${encodeURIComponent(accountPath())}/analyze`,
        {
          method: 'POST',
          body: { folder: folder.value, uid }
        }
      )
      const analysis = res.results?.[0]
      if (!analysis) {
        error.value = 'Mejlet kunde inte analyseras.'
        return false
      }
      analyses.value = { ...analyses.value, [analysis.uid]: analysis }
      return true
    } catch (e: any) {
      error.value = e.message || 'Failed to analyze email'
      return false
    } finally {
      analyzingNext.value = false
    }
  }

  // activeUid är UID:t på det mejl som granskas just nu.
  const activeUid = computed<number | null>(() => queue.value[activeIndex.value] ?? null)

  // activeAnalysis är analysen av det mejl som granskas just nu.
  const activeAnalysis = computed<Analysis | null>(() => {
    const uid = activeUid.value
    if (uid === null) return null
    return analyses.value[uid] ?? null
  })

  // activeDetail är mejlet i sin helhet - hämtas från servern.
  const activeDetail = computed<EmailDetail | null>(() => {
    const uid = activeUid.value
    if (uid === null) return null
    return details.value[uid] ?? null
  })

  // activeEmail är brevlådans version av det mejl som granskas.
  const activeEmail = computed<Email | undefined>(() => {
    const uid = activeUid.value
    if (uid === null) return undefined
    return emails.value.find(e => e.uid === uid)
  })

  // activeBody är brevtexten - hämtas från servern om den inte redan finns.
  const activeBody = computed<string>(() => activeDetail.value?.body ?? '')

  // loadDetail hämtar hela mejlet (med brödtext) för det som granskas.
  async function loadDetail() {
    const uid = activeUid.value
    if (uid === null) return

    if (details.value[uid]) return

    bodyLoading.value = true
    bodyError.value = null

    try {
      const res = await $fetch<EmailDetail>(
        `${base}/accounts/${encodeURIComponent(accountPath())}/folders/${encodeURIComponent(folder.value)}/emails/${uid}`
      )
      details.value = { ...details.value, [uid]: res }
    } catch (e: any) {
      bodyError.value = e.message || 'Kunde inte hämta brevtexten'
    } finally {
      bodyLoading.value = false
    }
  }

  // goTo flyttar granskningen till ett annat mejl i kön. Mejlet analyseras
  // om det inte redan är gjort. Index lika med kön.length betyder "klart".
  async function goTo(index: number) {
    if (index < 0 || index > queue.value.length) return
    const uid = queue.value[index]

    if (uid === undefined) {
      activeIndex.value = index
      await saveProgress()
      return
    }

    // Visa laddningsläget innan index flyttas - annars blinkar vyn mellan
    // "analyserar" och "kunde inte analyseras".
    if (!analyses.value[uid]) analyzingNext.value = true

    activeIndex.value = index
    await analyzeUid(uid)
    await loadDetail()
    await saveProgress()
  }

  // isDecided reports whether a email already has a decision.
  function isDecided(uid: number): boolean {
    const state = decisions.value[uid]?.state
    return state === 'approved' || state === 'denied'
  }

  // isResolved reports whether an email is done - either it has a decision
  // or the user skipped it.
  function isResolved(uid: number): boolean {
    return isDecided(uid) || skipped.value.has(uid)
  }

  // nextUndecidedIndex finds the next email that still needs a decision,
  // searching forward first and then from the start.
  function nextUndecidedIndex(from: number): number {
    for (let i = from; i < queue.value.length; i++) {
      if (!isResolved(queue.value[i]!)) return i
    }
    for (let i = 0; i < from && i < queue.value.length; i++) {
      if (!isResolved(queue.value[i]!)) return i
    }
    return -1
  }

  // pendingCount is the number of emails that still need a decision.
  const pendingCount = computed(() => queue.value.filter(uid => !isResolved(uid)).length)

  // decidedCount is the number of emails the user has taken a stand on.
  const decidedCount = computed(() => queue.value.filter(uid => isDecided(uid)).length)

  // advance goes to the next email without a decision and analyses it.
  // When every email has been decided the review is finished.
  async function advance() {
    const next = nextUndecidedIndex(activeIndex.value + 1)
    if (next === -1) {
      activeIndex.value = queue.value.length
      await saveProgress()
      return
    }
    await goTo(next)
  }

  // nextEmail lets the user skip ahead manually, without deciding. The email
  // is marked as skipped so it does not come back up in the queue.
  async function nextEmail() {
    const uid = queue.value[activeIndex.value]
    if (uid !== undefined) {
      skipped.value = new Set(skipped.value).add(uid)
    }
    await goTo(activeIndex.value + 1)
  }

  // previousEmail goes back to the email before the current one.
  function previousEmail() {
    return goTo(activeIndex.value - 1)
  }

  // decideEmail approves or denies the proposed actions for one email.
  // After a decision the next email in the queue is analysed and shown.
  async function decideEmail(uid: number, decision: 'approve' | 'deny') {
    decidingUid.value = uid
    error.value = null

    try {
      const res = await $fetch<{ success: boolean; message?: string }>(
        `${base}/accounts/${encodeURIComponent(accountPath())}/decision`,
        {
          method: 'POST',
          body: { folder: folder.value, uid, decision }
        }
      )
      decisions.value = {
        ...decisions.value,
        [uid]: {
          state: res.success ? (decision === 'approve' ? 'approved' : 'denied') : 'error',
          message: res.message
        }
      }
      lastDecision.value = {
        uid,
        state: res.success ? (decision === 'approve' ? 'approved' : 'denied') : 'error',
        message: res.message
      }

      // The mail may have been archived or moved - refresh the list.
      if (res.success && decision === 'approve') {
        await fetchEmails()
      }

      // Nästa mejl i kön analyseras och visas direkt.
      if (res.success) {
        await advance()
      }
    } catch (e: any) {
      error.value = e.message || 'Failed to save the decision'
      decisions.value = {
        ...decisions.value,
        [uid]: { state: 'error', message: e.message || 'Failed to save the decision' }
      }
    } finally {
      decidingUid.value = null
    }
  }

  function analysisFor(uid: number): Analysis | undefined {
    return analyses.value[uid]
  }

  // openFeedback startar en konversation om analysen av ett mejl.
  function openFeedback(uid: number) {
    feedbackUid.value = uid
    feedbackOpen.value = true
    feedbackMessages.value = []
    feedbackError.value = null
    feedbackRulesUpdated.value = false
  }

  // closeFeedback stänger konversationen.
  function closeFeedback() {
    feedbackOpen.value = false
  }

  // sendFeedback skickar användarens synpunkt till AI:t.
  //
  // AI:t kan föreslå nya regler - sparas de ändras reglerna och mejlet
  // analyseras om, så att granskningsvyn visar den nya rekommendationen.
  async function sendFeedback(message: string) {
    const uid = feedbackUid.value
    const text = message.trim()
    if (uid === null || text === '') return

    feedbackSending.value = true
    feedbackError.value = null
    feedbackMessages.value = [...feedbackMessages.value, { role: 'user', content: text }]

    const url = `${base}/accounts/${encodeURIComponent(accountPath())}/feedback`

    try {
      const res = await $fetch<{
        reply?: string
        rulesUpdated?: boolean
        rulesCount?: number
        analysis?: Analysis
        error?: string
      }>(url, {
        method: 'POST',
        body: { folder: folder.value, uid, message: text }
      })

      feedbackMessages.value = [
        ...feedbackMessages.value,
        { role: 'assistant', content: res.reply || 'Klart.' }
      ]

      if (res.rulesUpdated) {
        feedbackRulesUpdated.value = true
      }

      if (res.analysis) {
        analyses.value = { ...analyses.value, [res.analysis.uid]: res.analysis }
      }

      if (res.error) {
        feedbackError.value = res.error
      }
    } catch (e: any) {
      feedbackError.value = describeApiError(e, url)
    } finally {
      feedbackSending.value = false
    }
  }

  function formatDate(dateStr: string): string {
    const date = new Date(dateStr)
    return date.toLocaleString('sv-SE', {
      month: 'short',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit'
    })
  }

  return {
    emails,
    loading,
    analyzing,
    analyzingNext,
    error,
    analyses,
    decisions,
    decidingUid,
    folder,
    reviewing,
    activeIndex,
    activeUid,
    activeAnalysis,
    activeDetail,
    activeEmail,
    activeBody,
    bodyLoading,
    bodyError,
    queue,
    lastDecision,
    pendingCount,
    decidedCount,
    feedbackOpen,
    feedbackUid,
    feedbackMessages,
    feedbackSending,
    feedbackError,
    feedbackRulesUpdated,
    fetchEmails,
    analyzeEmails,
    analyzeUid,
    decideEmail,
    analysisFor,
    formatDate,
    loadDetail,
    nextEmail,
    previousEmail,
    goTo,
    advance,
    resetReview,
    openFeedback,
    closeFeedback,
    sendFeedback
  }
}
