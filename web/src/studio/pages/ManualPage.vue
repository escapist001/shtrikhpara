<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { createStep } from '../operations'
import type { Revision, Step } from '../types'
import AssemblyRun from './AssemblyRun.vue'

const props = defineProps<{ revision: Revision; step?: string; locked: boolean; busy: boolean; assemblyLink: string
  projectTitle: string; scene?: string; modelUrl?: string; run: boolean }>()
const emit = defineEmits<{ save: [steps: Step[]] }>()
const draft = shallowRef<Step[]>([])
const selected = shallowRef('')
const running = shallowRef(props.run)
const checked = shallowRef<string[]>([])
watch(draft, () => { checked.value = [] })
watch(() => props.run, (value) => { running.value = value })
const active = computed(() => draft.value.find(({ id }) => id === selected.value))
const view = computed(() => props.revision.assets?.find(({ id, view }) => view && id === active.value?.asset))
const available = computed(() => props.revision.occurrences.filter(({ sku }) => sku === active.value?.sku))
const changed = computed(() => JSON.stringify(draft.value) !== JSON.stringify(props.revision.steps))

watch(() => props.revision, (revision) => {
  draft.value = structuredClone(revision.steps)
  if (!draft.value.some(({ id }) => id === selected.value)) selected.value = props.step || draft.value[0]?.id || ''
}, { immediate: true })
watch(() => props.step, (step) => { if (step) selected.value = step })
function add() {
  const part = props.revision.bom[0]
  if (!part) return
  const created = createStep(part.sku, part.name)
  draft.value = [...draft.value, created]
  selected.value = created.id
}
function edit(patch: Partial<Step>) {
  draft.value = draft.value.map((row) => row.id === selected.value ? { ...row, ...patch } : row)
}
function shift(delta: number) {
  const from = draft.value.findIndex(({ id }) => id === selected.value)
  const to = from + delta
  if (from < 0 || !draft.value[to]) return
  const rows = [...draft.value]
  ;[rows[from], rows[to]] = [rows[to], rows[from]]
  draft.value = rows
}
function remove() {
  const removed = selected.value
  draft.value = draft.value.filter(({ id }) => id !== removed)
    .map((row) => ({ ...row, after: row.after?.filter((id) => id !== removed) }))
  selected.value = draft.value[0]?.id ?? ''
}
function bind(id: string, value: boolean) {
  if (!active.value) return
  const current = active.value.occurrences
  edit({ occurrences: value ? [...current, id] : current.filter((entry) => entry !== id) })
}
</script>

<template>
  <div class="studio-work-grid">
    <div class="studio-panel studio-manual-index">
      <div class="studio-review-heading"><h2>Шаги сборки</h2><button class="studio-button" :disabled="locked || !revision.bom.length" @click="add">＋ Шаг</button></div>
      <button v-if="draft.length" class="studio-button solid" style="width: 100%; margin-bottom: .85rem" @click="running = true">
        <span aria-hidden="true">▷</span> Пробная сборка
      </button>
      <p v-if="!draft.length" class="studio-muted">Добавь шаг и выбери артикул из ведомости.</p>
      <button v-for="(row, index) in draft" :key="row.id" type="button" class="studio-issue"
              :aria-pressed="selected === row.id" @click="selected = row.id">
        <span>{{ String(index + 1).padStart(2, '0') }} · {{ row.sku }}</span><strong>{{ row.title || 'Без названия' }}</strong>
      </button>
    </div>
    <form v-if="active" class="studio-panel studio-form" @submit.prevent="emit('save', draft)">
      <h2>{{ locked ? 'Шаг выпуска' : 'Редактор шага' }}</h2>
      <fieldset :disabled="locked || busy" class="studio-form studio-fieldset">
        <label>Название <input :value="active.title" required maxlength="160" @input="edit({ title: ($event.target as HTMLInputElement).value })"></label>
        <label>Текст инструкции <textarea :value="active.text" rows="5" maxlength="4000" @input="edit({ text: ($event.target as HTMLTextAreaElement).value })"></textarea></label>
        <div class="studio-columns">
          <label>Артикул
            <select :value="active.sku" @change="edit({ sku: ($event.target as HTMLSelectElement).value, occurrences: [] })">
              <option v-if="!revision.bom.some(({ sku }) => sku === active?.sku)" :value="active.sku">{{ active.sku }} · снят</option>
              <option v-for="row in revision.bom" :key="row.sku" :value="row.sku">{{ row.sku }} · {{ row.name }}</option>
            </select>
          </label>
          <label>Количество <input :value="active.quantity" type="number" min="0" max="1000000" required
                                    @input="edit({ quantity: Number(($event.target as HTMLInputElement).value) })"></label>
        </div>
        <label>Комплектация <input :value="active.configuration || ''" placeholder="Общая" @input="edit({ configuration: ($event.target as HTMLInputElement).value })"></label>
        <label>Иллюстрация
          <select :value="active.asset || ''" @change="edit({ asset: ($event.target as HTMLSelectElement).value })">
            <option value="">Без иллюстрации</option>
            <option v-for="asset in revision.assets?.filter(({ id }) => id !== 'assembly')" :key="asset.id" :value="asset.id">{{ asset.name }}</option>
          </select>
        </label>
        <a v-if="view" :href="assemblyLink + '&view=' + encodeURIComponent(view.id)">Открыть сохранённый ракурс ↗</a>
        <label>После операции
          <select :value="active.after?.[0] || ''" @change="edit({ after: [($event.target as HTMLSelectElement).value].filter(Boolean) })">
            <option value="">Без зависимости</option>
            <option v-for="row in draft.filter(({ id }) => id !== active?.id)" :key="row.id" :value="row.id">{{ row.title }}</option>
          </select>
        </label>
        <fieldset v-if="available.length" class="studio-fieldset studio-bindings">
          <legend>Экземпляры на модели</legend>
          <label v-for="item in available" :key="item.id" class="studio-checkbox">
            <input type="checkbox" :checked="active.occurrences.includes(item.id)"
                   @change="bind(item.id, ($event.target as HTMLInputElement).checked)">{{ item.label }}
          </label>
        </fieldset>
        <div class="studio-actions">
          <button type="button" class="studio-button" @click="shift(-1)">↑ Раньше</button>
          <button type="button" class="studio-button" @click="shift(1)">↓ Позже</button>
          <button type="button" class="studio-button" @click="remove">Убрать шаг</button>
        </div>
      </fieldset>
      <div v-if="!locked"><button class="studio-button solid" :disabled="busy || !changed">Сохранить инструкцию</button></div>
    </form>
  </div>
  <AssemblyRun v-if="running && draft.length" :steps="draft" :revision="revision" :initial="selected"
               :title="projectTitle" :scene="scene" :model-url="modelUrl" :changed="changed" :locked="locked"
               v-model:checked="checked" @close="selected = $event; running = false" />
</template>
