<script setup lang="ts">
import { computed, onMounted, onUnmounted, shallowRef, useTemplateRef } from 'vue'
import ManualSheet from './components/ManualSheet.vue'
import PhotoCompare from './components/PhotoCompare.vue'
import ReviewQueue from './components/ReviewQueue.vue'
import { loadReview, type Check, type Decision, type Review } from './engine'

const review = shallowRef<Review>()
const result = shallowRef<ReturnType<Review['evaluate']>>()
const loading = shallowRef(true)
const error = shallowRef('')
const photoError = shallowRef('')
const decisions = shallowRef<Decision[]>([])
const compare = useTemplateRef('compare')
const workspace = useTemplateRef<HTMLElement>('workspace')
const manifest = computed(() => result.value?.manifest)
const checks = computed(() => {
  const checksByID = new Map(manifest.value?.checks.map((check) => [check.id, check]))
  return review.value?.order.flatMap((id) => {
    const check = checksByID.get(id)
    return check ? [check] : []
  }) ?? []
})
const step = computed(() => checks.value.find((check) => check.id === 'step-04'))
const photo = computed(() => checks.value.find((check) => check.id === 'photo-04b'))
const change = computed(() => manifest.value?.changes[0])

async function load() {
  loading.value = true
  error.value = ''
  try {
    const candidate = await loadReview()
    try {
      result.value = candidate.evaluate([])
    } catch (error) {
      candidate.dispose()
      throw error
    }
    review.value = candidate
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
    return true
  } catch {
    error.value = 'Не удалось пересчитать проверку. Предыдущее решение сохранено.'
    return false
  }
}

function edit(check: Check, decision?: Decision) {
  const next = decisions.value.filter((previous) => previous.reference !== check.id)
  if (decision) next.push(decision)
  return apply(next)
}

function toggleStep(check: Check) {
  if (check.state === 'resolved') edit(check)
  else if (check.targetPart) edit(check, { reference: check.id, part: check.targetPart })
}

function openComparison() {
  photoError.value = ''
  compare.value?.open()
}

function confirmPhoto() {
  if (!photo.value?.targetPart || !review.value?.images.after) return
  const { after, sha256 } = review.value.photo
  const saved = edit(photo.value, { reference: photo.value.id, part: photo.value.targetPart, photo: after, sha256 })
  if (saved && photo.value.state === 'resolved') {
    compare.value?.close()
    return
  }
  photoError.value = photo.value.reason === 'photo_hash_mismatch'
    ? 'Контрольная сумма кадра не совпадает. Сверка осталась открытой.'
    : 'Не удалось подтвердить кадр. Сверка осталась открытой.'
}

function reset() {
  if (apply([])) workspace.value?.focus()
}

function download() {
  if (!result.value) return
  const blob = new Blob([result.value.json], { type: 'application/json' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = result.value.manifest.open ? 'revision-report.json' : 'release-manifest.json'
  link.click()
  // Keep the URL valid until the browser has started the download.
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

onMounted(load)
onUnmounted(() => review.value?.dispose())
</script>

<template>
  <a class="skip" href="#workspace">К рабочему листу</a>
  <header class="masthead">
    <div class="wrap header-inner">
      <div class="brand">
        <span class="brand-mark" aria-hidden="true"></span>
        <h1>Ревизия</h1>
      </div>
      <span class="header-note">Проверка инструкции</span>
      <span class="demo-label">Учебный пример</span>
    </div>
  </header>

  <main id="workspace" ref="workspace" class="wrap" tabindex="-1">
    <div class="intro">
      <div>
        <h2>Световой стол</h2>
        <p>Четыре стойки заменили. Сверьте шаг сборки и фотографию перед выпуском инструкции.</p>
      </div>
      <div v-if="manifest" class="intro-actions">
        <a class="review-jump" href="#release-review">К проверкам</a>
        <button v-if="decisions.length" class="quiet reset" type="button" @click="reset">Сбросить пример</button>
      </div>
    </div>

    <p v-if="loading" class="message" role="status">Открываем рабочий лист…</p>
    <div v-if="error" class="message failure" role="alert">
      <p>{{ error }}</p>
      <button v-if="!manifest && !loading" class="button" type="button" @click="load">Попробовать снова</button>
    </div>

    <div v-if="manifest && step && photo && review" class="workspace">
      <aside class="parts" aria-labelledby="parts-title">
        <h3 id="parts-title">Комплектация</h3>
        <p class="revision-pair mono">{{ manifest.before }} <span aria-hidden="true">→</span> {{ manifest.after }}</p>
        <dl class="part-list">
          <div v-if="change" class="changed-part">
            <dt>Стойки платы</dt>
            <dd class="part-numbers mono"><s>{{ change.from }}</s><span aria-hidden="true">→</span><strong>{{ change.to }}</strong></dd>
            <dd class="part-detail">{{ change.beforeQty }} шт. · 20 → 25 мм</dd>
          </div>
          <div v-else>
            <dt>Стойки платы</dt>
            <dd class="part-detail">Замена не задана</dd>
          </div>
          <div>
            <dt>Плата контроллера</dt>
            <dd class="mono">CTRL-01</dd>
            <dd class="part-detail">Без изменений</dd>
          </div>
        </dl>
      </aside>

      <ManualSheet :step="step" :photo="photo" :images="review.images" :before="manifest.before" :after="manifest.after" />

      <ReviewQueue
        :checks="checks"
        :remaining="manifest.open"
        @step="toggleStep"
        @photo="openComparison"
        @download="download"
      />
      <PhotoCompare
        ref="compare"
        :images="review.images"
        :error="photoError"
        :resolved="photo.state === 'resolved'"
        :before="manifest.before"
        :after="manifest.after"
        @confirm="confirmPhoto"
        @undo="edit(photo)"
      />
    </div>
  </main>

  <footer class="wrap footer">
    <p>Демонстрация на авторских данных. Содержание снимка сверяет редактор.</p>
    <p class="mono">Go / WASM · Vue</p>
  </footer>
</template>
