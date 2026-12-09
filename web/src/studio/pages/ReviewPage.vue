<script setup lang="ts">
import { computed, defineAsyncComponent, shallowRef, watch } from 'vue'
import { kindLabels, suggestion } from '../operations'
import { href, projectPath } from '../routes'
import type { Comparison, Issue, Pair, Project, Revision } from '../types'

const props = defineProps<{
  project: Project; revision: Revision; before: Revision; pair: Pair; result?: Comparison; loading: boolean
  selectedPart: string; selectedIssue?: string; locked: boolean; busy: boolean; modelUrl?: string
}>()
const emit = defineEmits<{
  patch: [change: (revision: Revision) => void]
  decide: [issue: Issue, note: string]
  part: [id: string]
}>()
const StudioScene = defineAsyncComponent(() => import('../viewer/StudioScene.vue'))
const current = shallowRef('')
let selectedByIssue: string | undefined
const note = shallowRef('')
const phase = shallowRef<'before' | 'after'>('after')
const showResolved = shallowRef(false)
const issues = computed(() => props.result?.issues ?? [])
const openIssues = computed(() => issues.value.filter(({ resolved }) => !resolved))
const shown = computed(() => showResolved.value ? issues.value : openIssues.value)
const focus = computed(() => shown.value.find(({ id }) => id === current.value) ?? shown.value[0])
const repair = computed(() => focus.value && suggestion(focus.value, props.revision))
const focusedOccurrence = computed(() => props.selectedPart || focus.value?.occurrence || props.revision.occurrences.find(({ sku }) => sku === focus.value?.sku)?.id || '')
const sceneRevision = computed(() => phase.value === 'before' ? props.before : props.revision)
const missing = computed(() => props.project.scene === 'perelist'
  ? sceneRevision.value.occurrences.filter(({ id }) => id.startsWith('slot-') && !sceneRevision.value.steps.some(({ occurrences }) => occurrences.includes(id))).map(({ id }) => id)
  : [])
const spares = computed(() => sceneRevision.value.bom.some(({ spare }) => (spare ?? 0) > 0))

watch(() => props.selectedIssue, (value) => { if (value) current.value = value }, { immediate: true })
watch(focus, () => { note.value = '' })
watch(() => [props.selectedPart, props.result] as const, ([id, report], previous) => {
  if (id === selectedByIssue) { selectedByIssue = undefined; return }
  if (!id || !report || props.selectedIssue && !previous?.[1]) return
  if (id === previous?.[0] && shown.value.some((issue) => issue.id === current.value)) return
  const instance = props.revision.occurrences.find((item) => item.id === id)
  const matching = openIssues.value.find((issue) => issue.occurrence === id)
    ?? openIssues.value.find((issue) => instance && issue.sku === instance.sku)
  if (matching) current.value = matching.id
}, { immediate: true })

function selectIssue(issue: Issue) {
  current.value = issue.id
  const instance = props.revision.occurrences.find(({ id }) => id === issue.occurrence)
    ?? props.revision.occurrences.find(({ sku }) => sku === issue.sku)
  const part = instance?.id || ''
  if (part !== props.selectedPart) selectedByIssue = part
  emit('part', part)
}
</script>

<template>
  <div class="studio-review">
    <aside class="studio-review-queue">
      <div class="studio-review-heading">
        <h2>Замечания</h2><span class="mono">{{ openIssues.length }}</span>
      </div>
      <p v-if="loading && !result" class="studio-muted" role="status">Движок сравнивает версии…</p>
      <p v-else-if="!shown.length" class="studio-muted">{{ issues.length ? 'Все замечания закрыты.' : 'Замечаний по этой паре нет.' }}</p>
      <button v-for="issue in shown" :key="issue.id" class="studio-issue"
              :aria-pressed="focus?.id === issue.id" @click="selectIssue(issue)">
        <span>{{ kindLabels[issue.kind] || 'Сверка' }}</span>
        <strong>{{ issue.title }}</strong>
        <small v-if="issue.resolved">✓ Сверено</small><small v-else-if="issue.reopened">Требует повторной сверки</small><small v-else-if="issue.sku">{{ issue.sku }}</small>
      </button>
      <label v-if="issues.some(({ resolved }) => resolved)" class="studio-checkbox"><input v-model="showResolved" type="checkbox"> Показать сверенные</label>
    </aside>
    <div class="studio-review-main">
      <StudioScene v-if="project.scene || modelUrl" :scene="project.scene || 'custom'" :model-url="modelUrl"
                   :selected="focusedOccurrence" :revision="phase" :missing="missing" :spares="spares" compact
                   @select="emit('part', $event)" @revision="phase = $event" />
      <div v-else class="studio-panel studio-muted">Добавь GLB на странице <a :href="href(projectPath(project.id, 'assembly', pair))">сборки</a>, чтобы выбирать детали на модели.</div>
      <div class="studio-inline-list">
        <a v-if="focusedOccurrence" :href="href(projectPath(project.id, 'assembly', { ...pair, part: focusedOccurrence }))">Экземпляр {{ focusedOccurrence }} ↗</a>
        <a :href="href(projectPath(project.id, 'compare', pair))">Показать изменения ↗</a>
      </div>
    </div>
    <section class="studio-review-detail studio-panel">
      <template v-if="focus">
        <p class="studio-kicker">{{ kindLabels[focus.kind] || 'Сверка' }}</p>
        <h2>{{ focus.title }}</h2>
        <p>{{ focus.detail }}</p>
        <div class="studio-inline-list">
          <a v-if="focus.asset" :href="href(projectPath(project.id, 'media', { ...pair, step: focus.step }))">Открыть материалы ↗</a>
          <a :href="href(projectPath(project.id, 'manual', { ...pair, step: focus.step }))">Открыть инструкцию ↗</a>
        </div>
        <template v-if="!focus.resolved && !locked">
          <button v-if="repair" class="studio-button solid" :disabled="busy" @click="emit('patch', repair.change)">{{ repair.label }}</button>
          <form v-if="focus.canDecide" class="studio-form" @submit.prevent="emit('decide', focus, note.trim())">
            <label>Что проверено <textarea v-model="note" rows="3" maxlength="400" required></textarea></label>
            <button class="studio-button" :disabled="busy || !note.trim()">Подтвердить сверку</button>
          </form>
        </template>
      </template>
      <template v-else>
        <p class="studio-kicker">Инструкция</p><h2>{{ result ? 'Можно проверить выпуск' : 'Сверка ревизий' }}</h2>
        <p>Посмотри, какие файлы войдут в архив, и скачай инструкцию со сверенными данными.</p>
        <a class="studio-button solid" :href="href(projectPath(project.id, 'releases', pair))">К выпуску ↗</a>
      </template>
    </section>
  </div>
</template>
