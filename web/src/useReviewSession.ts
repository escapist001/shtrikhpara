import { computed, onMounted, onUnmounted, shallowRef } from 'vue'
import { loadReview, type Decision, type Review } from './engine'

const storageKey = 'revision:decisions:v2'

function storedDecisions(): Decision[] {
  try {
    const saved: unknown = JSON.parse(sessionStorage.getItem(storageKey) ?? '[]')
    return Array.isArray(saved) ? saved : []
  } catch {
    return []
  }
}

function saveDecisions(decisions: Decision[]) {
  try {
    sessionStorage.setItem(storageKey, JSON.stringify(decisions))
  } catch {
    // The current session also works when storage is unavailable.
  }
}

function restore(review: Review, saved: Decision[]) {
  try {
    return { decisions: saved, result: review.evaluate(saved) }
  } catch {
    const accepted: Decision[] = []
    for (const decision of saved) {
      try {
        review.evaluate([...accepted, decision])
        accepted.push(decision)
      } catch {
        // A decision for an old fixture must not discard the rest of the session.
      }
    }
    return { decisions: accepted, result: review.evaluate(accepted) }
  }
}

export function useReviewSession() {
  const review = shallowRef<Review>()
  const result = shallowRef<ReturnType<Review['evaluate']>>()
  const loading = shallowRef(true)
  const error = shallowRef('')
  const decisions = shallowRef<Decision[]>([])
  const manifest = computed(() => result.value?.manifest)
  const checks = computed(() => {
    const byID = new Map(manifest.value?.checks.map((check) => [check.id, check]))
    return review.value?.order.flatMap((id) => {
      const check = byID.get(id)
      return check ? [check] : []
    }) ?? []
  })

  async function load() {
    loading.value = true
    error.value = ''
    try {
      const candidate = await loadReview()
      try {
        const saved = storedDecisions()
        const restored = restore(candidate, saved)
        result.value = restored.result
        decisions.value = restored.decisions
        review.value = candidate
        if (restored.decisions.length !== saved.length) {
          saveDecisions(restored.decisions)
          error.value = 'Часть сохранённых решений устарела. Остальные восстановлены.'
        }
      } catch (issue) {
        candidate.dispose()
        throw issue
      }
    } catch {
      error.value = 'Не удалось открыть пример. Проверьте соединение и попробуйте снова.'
    } finally {
      loading.value = false
    }
  }

  function apply(next: Decision[]) {
    if (!review.value) return false
    try {
      result.value = review.value.evaluate(next)
      decisions.value = next
      error.value = ''
    } catch {
      error.value = 'Не удалось пересчитать проверку. Предыдущее решение сохранено.'
      return false
    }
    saveDecisions(next)
    return true
  }

  function edit(reference: string, decision?: Decision) {
    const next = decisions.value.filter((previous) => previous.reference !== reference)
    if (decision) next.push(decision)
    return apply(next)
  }

  function download() {
    if (!result.value) return
    const url = URL.createObjectURL(new Blob([result.value.json], { type: 'application/json' }))
    const link = document.createElement('a')
    link.href = url
    link.download = result.value.manifest.open ? 'revision-report.json' : 'release-manifest.json'
    link.click()
    // The browser needs the URL until the download starts.
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }

  onMounted(load)
  onUnmounted(() => review.value?.dispose())

  return { review, result, loading, error, decisions, manifest, checks, load, edit, reset: () => apply([]), download }
}
