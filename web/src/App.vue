<script setup lang="ts">
import { computed, nextTick, shallowRef, useTemplateRef, watch } from 'vue'
import BillOfMaterials from './components/BillOfMaterials.vue'
import GuidedTour, { type TourStep } from './components/GuidedTour.vue'
import InspectionSheet from './components/InspectionSheet.vue'
import PhotoCompare from './components/PhotoCompare.vue'
import ReleaseReport from './components/ReleaseReport.vue'
import ReviewQueue from './components/ReviewQueue.vue'
import ScenePanel from './components/ScenePanel.vue'
import type { Check } from './engine'
import { useReviewSession } from './useReviewSession'
import type { TablePart, TableView } from './viewer/tableModel'

type View = 'checks' | 'bom' | 'report'
type GuideStep = TourStep & { view: View }

const tabs: { id: View; label: string }[] = [
  { id: 'checks', label: 'Проверки' },
  { id: 'bom', label: 'Ведомость' },
  { id: 'report', label: 'Отчёт' },
]
const guide: GuideStep[] = [
  { view: 'checks', target: 'overview', title: 'Что проверяет «Штрихпара»', text: 'В новой версии комплекта поменялись стойки и крепёж. «Штрихпара» сравнивает ведомости и показывает места в инструкции, которые могли устареть.' },
  { view: 'checks', target: 'model', title: 'Сравните версии на модели', text: 'В R4 плата поднимается на 5 мм. На основании появляются два винта.' },
  { view: 'checks', target: 'checks', title: 'Откройте замечание', text: 'Выберите проверку, чтобы увидеть нужное исправление. Можно заменить артикул, сверить два фото или проверить количество крепежа. Счётчик меняется после каждого результата.' },
  { view: 'report', target: 'export', title: 'Заберите результат', text: 'Текущий отчёт хранит открытые замечания. После всех проверок та же кнопка скачает манифест выпуска с решениями и контрольными суммами.' },
]

const tourKey = 'revision:tour:v2'
const brandMark = `${import.meta.env.BASE_URL}mark.svg`
const { review, result, loading, error, decisions, manifest, checks, load, edit, reset, download } = useReviewSession()
const view = shallowRef<View>('checks')
const selected = shallowRef('step-04')
const part = shallowRef<TablePart>('stand')
const revision = shallowRef<TableView['revision']>('before')
const tourIndex = shallowRef<number>()
let tourReturn: { view: View; revision: TableView['revision'] } | undefined
const photoError = shallowRef('')
const compare = useTemplateRef('compare')
const help = useTemplateRef<HTMLButtonElement>('help')
const workbench = useTemplateRef<HTMLElement>('workbench')
const photo = computed(() => checks.value.find((check) => check.kind === 'photo'))
const active = computed(() => checks.value.find((check) => check.id === selected.value) ?? checks.value[0])
const total = computed(() => checks.value.filter((check) => check.state !== 'unchanged').length)
const tourStep = computed(() => tourIndex.value === undefined ? undefined : guide[tourIndex.value])

function showTour(index: number) {
  if (tourIndex.value === undefined) tourReturn = { view: view.value, revision: revision.value }
  view.value = guide[index].view
  tourIndex.value = index
}

function focusWorkbench() {
  void nextTick(() => {
    workbench.value?.focus({ preventScroll: true })
    workbench.value?.scrollIntoView({ block: 'start', behavior: 'instant' })
  })
}

function endTour(completed: boolean) {
  tourIndex.value = undefined
  view.value = completed ? 'checks' : tourReturn?.view ?? 'checks'
  if (!completed && tourReturn) revision.value = tourReturn.revision
  tourReturn = undefined
  try {
    localStorage.setItem(tourKey, 'seen')
  } catch {
    // The tour also works when storage is disabled.
  }
  if (completed) focusWorkbench()
  else help.value?.focus()
}

watch(loading, (busy) => {
  if (busy || !manifest.value) return
  try {
    if (localStorage.getItem(tourKey)) return
  } catch {
    // Show the guide once during this page visit.
  }
  showTour(0)
})

function partFor(code: string): TablePart {
  if (code === 'SCR-M3') return 'screws'
  if (code === 'CTRL-01') return 'board'
  return 'stand'
}

function selectCheck(id: string) {
  const match = checks.value.find((check) => check.id === id)
  if (!match) return
  selected.value = id
  part.value = partFor(match.previousPart)
  view.value = 'checks'
}

function selectPart(value: TablePart) {
  const match = checks.value.find((check) => partFor(check.previousPart) === value)
  if (match) selectCheck(match.id)
  else part.value = value
}

function inspectPart() {
  selectPart(part.value)
  focusWorkbench()
}

function highlightPart(code: string) {
  part.value = partFor(code)
  if (code === 'ST-20') revision.value = 'before'
  if (code === 'ST-25') revision.value = 'after'
  document.getElementById('model')?.scrollIntoView({
    block: 'nearest',
    behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth',
  })
}

function updateStep(check: Check) {
  if (check.state === 'resolved') edit(check.id)
  else if (check.targetPart && edit(check.id, { reference: check.id, part: check.targetPart })) revision.value = 'after'
}

function updateQuantity(check: Check, qty: number) {
  if (!check.targetPart) return
  if (edit(check.id, { reference: check.id, part: check.targetPart, qty }) && qty === check.targetQty) {
    revision.value = 'after'
  }
}

function openComparison() {
  photoError.value = ''
  compare.value?.open()
}

function confirmPhoto() {
  if (!photo.value?.targetPart || !review.value?.images.after) return
  const { after, sha256 } = review.value.photo
  const reference = photo.value.id
  const saved = edit(reference, { reference, part: photo.value.targetPart, photo: after, sha256 })
  if (saved && photo.value.state === 'resolved') {
    revision.value = 'after'
    compare.value?.close()
    return
  }
  photoError.value = photo.value.reason === 'photo_hash_mismatch'
    ? 'Контрольная сумма кадра не совпадает. Сверка осталась открытой.'
    : 'Не удалось подтвердить кадр. Сверка осталась открытой.'
}

function resetExample() {
  if (!reset()) return
  selectCheck('step-04')
  revision.value = 'before'
  focusWorkbench()
}
</script>

<template>
  <a class="skip" href="#inspection-workspace">К проверке инструкции</a>
  <header class="masthead">
    <div class="wrap header-inner">
      <div class="brand">
        <img class="brand-mark" :src="brandMark" width="34" height="32" alt="">
        <h1>Штрихпара</h1>
      </div>
      <span class="header-note">Сверка инструкции и комплекта</span>
      <button ref="help" class="button header-help" type="button" :disabled="!manifest" @click="showTour(0)">Как это работает</button>
    </div>
  </header>

  <main class="wrap">
    <section class="intro">
      <div class="intro-copy">
        <div class="intro-story" data-tour="overview">
          <h2><span class="intro-lead">Комплект изменился.</span> Что поправить в инструкции?</h2>
          <p>Сравните две версии комплекта и найдите, какие шаги, фотографии и количества нужно сверить перед выпуском.</p>
          <div v-if="manifest" class="intro-actions">
            <a class="button primary" href="#inspection-workspace" @click="view = 'checks'">
              Открыть проверку
              <svg class="button-icon" width="16" height="16" viewBox="0 0 16 16" fill="none" aria-hidden="true">
                <path d="M8 3v9m-4-4 4 4 4-4" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/>
              </svg>
            </a>
            <span class="release-tag mono">
              <span class="version-old">{{ manifest.before }}</span><span>→</span><span class="version-new">{{ manifest.after }}</span>
            </span>
          </div>
        </div>
        <p class="intro-context">В учебном примере у светового стола заменили четыре стойки и добавили два винта.</p>
      </div>
      <div v-if="review && manifest" id="model">
        <ScenePanel :part="part" :revision="revision" :before="manifest.before" :after="manifest.after" :images="review.images"
          @select="selectPart" @revision="revision = $event" @inspect="inspectPart" />
      </div>
      <p v-else-if="loading" class="load-line" role="status">Загружаем модель и ведомости…</p>
    </section>

    <div v-if="error" class="message failure" role="alert">
      <p>{{ error }}</p>
      <button v-if="!manifest && !loading" class="button" type="button" @click="load">Попробовать снова</button>
    </div>

    <section v-if="manifest && active && review && result" id="inspection-workspace" ref="workbench" class="workbench" tabindex="-1" aria-labelledby="workspace-title">
      <header class="workbench-header">
        <div>
          <p class="workbench-kit mono">Световой стол / {{ manifest.before }} → {{ manifest.after }}</p>
          <h2 id="workspace-title">Проверка выпуска</h2>
        </div>
        <div class="release-status" role="status" aria-atomic="true" :data-complete="manifest.open === 0">
          <strong data-testid="remaining" class="mono">{{ manifest.open }}</strong>
          <div>
            <span>{{ manifest.open ? 'Осталось проверить' : 'Проверки пройдены' }}</span>
            <progress :max="total || 1" :value="total - manifest.open" aria-label="Ход проверки"></progress>
          </div>
        </div>
        <button class="button export" :class="{ primary: !manifest.open }" data-tour="export" type="button" @click="download">
          {{ manifest.open ? 'Скачать текущий отчёт' : 'Скачать манифест' }}
        </button>
      </header>

      <div class="workbench-nav">
        <div class="workspace-tabs" data-tour="checks-fallback" role="group" aria-label="Раздел проверки">
          <button v-for="tab in tabs" :key="tab.id" type="button" :aria-pressed="view === tab.id" @click="view = tab.id">{{ tab.label }}</button>
        </div>
        <button v-if="decisions.length" class="text-action reset" type="button" @click="resetExample">Сбросить пример</button>
      </div>

      <div v-show="view === 'checks'" class="inspection-grid" id="release-review">
        <ReviewQueue :checks="checks" :selected="selected" @select="selectCheck" />
        <InspectionSheet :check="active" :images="review.images" :before="manifest.before" :after="manifest.after"
          @step="updateStep" @photo="openComparison" @quantity="updateQuantity" @undo="edit($event.id)" />
      </div>
      <BillOfMaterials v-show="view === 'bom'" :rows="manifest.bom" :before="manifest.before" :after="manifest.after"
        :csv="review.csv" @select="highlightPart" />
      <ReleaseReport v-show="view === 'report'" :report="manifest" :json="result.json" @select="selectCheck" />

      <PhotoCompare ref="compare" :images="review.images" :error="photoError" :resolved="photo?.state === 'resolved'"
        :before="manifest.before" :after="manifest.after" @confirm="confirmPhoto" @undo="photo && edit(photo.id)" />
    </section>

    <GuidedTour v-if="tourStep && tourIndex !== undefined" :step="tourStep" :index="tourIndex" :count="guide.length"
      :action="tourStep.target === 'model' && manifest ? 'Показать ' + (revision === 'before' ? manifest.after : manifest.before) : undefined"
      @action="revision = revision === 'before' ? 'after' : 'before'"
      @next="showTour(tourIndex + 1)" @back="showTour(tourIndex - 1)" @close="endTour" />
  </main>

  <footer class="wrap footer">
    <p>Учебные данные и исходная модель Blender. Фото сверяет редактор.</p>
    <p class="mono">Go / WASM · Vue · Three.js</p>
  </footer>
</template>
