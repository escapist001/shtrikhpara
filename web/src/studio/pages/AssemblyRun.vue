<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, shallowRef, useTemplateRef, watch } from 'vue'
import type { Revision, Step } from '../types'
import './assembly-run.css'

const StudioScene = defineAsyncComponent(() => import('../viewer/StudioScene.vue'))
const props = defineProps<{
  steps: Step[]; revision: Revision; initial: string; title: string
  scene?: string; modelUrl?: string; changed: boolean; locked: boolean
}>()
const emit = defineEmits<{ close: [id: string] }>()
const checked = defineModel<string[]>('checked', { required: true })
const dialog = useTemplateRef('dialog')
const index = shallowRef(Math.max(0, props.steps.findIndex((s) => s.id === props.initial)))
const expanded = shallowRef(props.scene === 'diafragma' || props.scene === 'prosvet')
const part = shallowRef('')
const live = shallowRef(false)
const num = (i: number) => String(i + 1).padStart(2, '0')
const edition = computed(() => props.changed ? 'Несохранённые правки' : props.locked ? 'Зафиксировано' : 'Черновик')
const canExpand = computed(() => !props.modelUrl && ['diafragma', 'prosvet', 'perelist'].includes(props.scene || ''))
const missing = computed(() => {
  if (props.scene !== 'perelist') return []
  const bound = new Set(props.steps.flatMap((s) => s.occurrences))
  return props.revision.occurrences.filter((o) => o.id.startsWith('slot-') && !bound.has(o.id)).map((o) => o.id)
})

// В прогоне видны и несохранённые изменения. Подсказки не заменяют
// сверку двух ведомостей и никогда не закрывают замечания к выпуску.
const rows = computed(() => {
  const positions = new Map(props.steps.map((s, i) => [s.id, i]))
  const items = new Map(props.revision.occurrences.map((o) => [o.id, o]))
  const parts = new Map(props.revision.bom.map((p) => [p.sku, p]))
  const assets = new Map(props.revision.assets?.map((a) => [a.id, a]))
  return props.steps.map((step, i) => {
    const places = step.occurrences.map((id) => items.get(id) || { id, label: id, sku: '' })
    const part = parts.get(step.sku)
    const image = step.asset ? assets.get(step.asset) : undefined
    const warnings: string[] = []
    const after = (step.after || []).map((id) => {
      const n = positions.get(id)
      if (n === undefined) { warnings.push('Нет шага «' + id + '».'); return id }
      if (n >= i) warnings.push('Сначала выполни шаг ' + num(n) + ' «' + props.steps[n].title + '».')
      return num(n)
    })
    if (!part) warnings.push('В ведомости нет артикула ' + step.sku + '.')
    else if (step.quantity > (part.install ?? part.quantity)) warnings.push('По ведомости для установки есть ' + (part.install ?? part.quantity) + ' шт.')
    if (places.some((o) => !o.sku)) warnings.push('Проверь привязки. На схеме нет части экземпляров.')
    const other = [...new Set(places.filter((o) => o.sku && o.sku !== step.sku).map((o) => o.sku))]
    if (other.length) warnings.push('На схеме указан другой артикул — ' + other.join(', ') + '.')
    if (step.asset && !image) warnings.push('В материалах нет иллюстрации для этого шага.')
    if (image?.configuration && step.configuration && image.configuration !== step.configuration) warnings.push('Иллюстрация от другой комплектации — ' + image.configuration + '.')
    const src = image?.data && /\.(webp|jpe?g|png)$/i.test(image.name) ? 'data:image/' + (image.name.split('.').pop() || '').toLowerCase().replace(/^jpg$/, 'jpeg') + ';base64,' + image.data : undefined
    return { step, places, part, after, warnings, image, src }
  })
})
const current = computed(() => rows.value[index.value] || rows.value[0])
const focused = computed(() => current.value.places.find((o) => o.id === part.value) || current.value.places[0])
const done = computed(() => checked.value.includes(current.value.step.id))
watch(index, () => { part.value = '' }, { flush: 'sync' })
watch(index, () => {
  const nav = dialog.value?.querySelector('.run-track')
  const target = nav?.querySelector<HTMLElement>('[aria-current]')
  if (!nav || !target) return
  const visible = nav.getBoundingClientRect()
  const next = target.getBoundingClientRect()
  if (next.right > visible.right) nav.scrollLeft += next.right - visible.right + 4
  if (next.left < visible.left) nav.scrollLeft += next.left - visible.left - 4
}, { flush: 'post' })
watch(() => props.revision, () => dialog.value?.close())
function toggle() {
  const id = current.value.step.id
  checked.value = done.value ? checked.value.filter((key) => key !== id) : [...checked.value, id]
}
function selectPart(id: string) {
  const i = current.value.places.some((p) => p.id === id) ? index.value : props.steps.findIndex((s) => s.occurrences.includes(id))
  if (i < 0) return
  index.value = i
  part.value = id
}
function printSheet() { window.print() }
onMounted(() => dialog.value?.showModal())
</script>

<template>
  <dialog ref="dialog" class="run" aria-labelledby="run-title" @close="emit('close', current.step.id)">
    <header class="run-head">
      <div>
        <p class="studio-kicker">Пробная сборка · {{ revision.id }}</p>
        <h2 id="run-title">{{ title }}</h2>
      </div>
      <button class="studio-button" @click="printSheet">
        <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true">
          <path d="M6 9V3h12v6M6 17H2V9h20v8h-4M6 14h12v7H6zM17 11.5h2"/>
        </svg> Печать
      </button>
      <button class="studio-button run-close" aria-label="Закрыть" @click="dialog?.close()">×</button>
    </header>
    <div class="run-grid">
      <div v-if="scene || modelUrl" class="run-stage">
        <StudioScene :scene="scene || 'custom'" :model-url="modelUrl" compact rehearsal :expanded="expanded"
                     :selected="focused?.id || ''" :missing="missing" @ready="live = true" @select="selectPart"/>
        <div class="run-legend">
          <span>{{ focused?.label || 'Общий вид' }}</span>
          <button v-if="canExpand && live" type="button" class="studio-button outline" :aria-pressed="expanded"
                  @click="expanded = !expanded">{{ expanded ? 'Собрать детали' : 'Разнести детали' }}</button>
        </div>
      </div>
      <div v-else class="run-plain">
        <img v-if="current.src" :src="current.src" :alt="current.image?.name">
        <template v-else><span class="mono">{{ current.step.sku }}</span><strong>{{ current.part?.name || current.step.title }}</strong></template>
      </div>
      <section class="run-step" aria-live="polite">
        <p class="studio-kicker">Шаг {{ num(index) }} / {{ num(steps.length - 1) }}</p>
        <h3>{{ current.step.title || 'Без названия' }}</h3>
        <p class="run-copy">{{ current.step.text || 'Для этого шага пока нет инструкции.' }}</p>
        <div class="run-part">
          <code>{{ current.step.sku }}</code> <span>{{ current.part?.name || 'Нет в ведомости' }}</span> <b>{{ current.step.quantity }} шт.</b>
        </div>
        <label v-if="current.places.length > 1" class="run-select">На схеме
          <select :value="focused?.id" @change="part = ($event.target as HTMLSelectElement).value">
            <option v-for="o in current.places" :key="o.id" :value="o.id">{{ o.label }}</option>
          </select>
        </label>
        <p v-if="current.step.configuration">Комплектация · {{ current.step.configuration }}</p>
        <details v-if="current.image && (scene || modelUrl)">
          <summary>{{ current.image.name }}</summary>
          <img v-if="current.src" :src="current.src" :alt="current.image.name">
        </details>
        <div v-if="current.warnings.length" class="run-issue">
          <strong>Проверь перед сборкой</strong>
          <p v-for="message in current.warnings" :key="message">{{ message }}</p>
        </div>
        <p v-else-if="current.after.length">После шага {{ current.after.join(', ') }}</p>
        <div class="run-actions">
          <button class="studio-button" :class="{ solid: !done }" :aria-pressed="done" @click="toggle">
            {{ done ? '✓ Просмотрено' : 'Шаг просмотрен' }}
          </button>
          <button class="run-edit" @click="dialog?.close()">{{ locked ? 'Открыть шаг' : 'Править шаг' }} ↗</button>
        </div>
      </section>
    </div>
    <nav class="run-nav" aria-label="Шаги пробной сборки">
      <button class="studio-button" :disabled="!index" aria-label="Предыдущий шаг" @click="index--">←</button>
      <div class="run-track">
        <button v-for="(row, i) in rows" :key="row.step.id" :aria-current="i === index ? 'step' : undefined"
                :aria-label="'Шаг ' + (i + 1) + '. ' + row.step.title" @click="index = i">
          <span :class="{ seen: checked.includes(row.step.id) }">{{ checked.includes(row.step.id) ? '✓' : num(i) }}</span>
          <strong>{{ row.step.title || 'Без названия' }}</strong>
        </button>
      </div>
      <button class="studio-button" aria-label="Следующий шаг" :disabled="index === steps.length - 1" @click="index++">→</button>
    </nav>
    <p class="run-foot" role="status">{{ edition }} · Просмотрено {{ checked.length }} из {{ steps.length }}. Отметки действуют до правки или выхода из инструкции.</p>
  </dialog>
  <Teleport to="body">
    <article class="run-sheet">
      <header>
        <p>Штрихпара · Лист сборки · {{ revision.id }} · {{ edition }}</p>
        <h1>{{ title }}</h1>
        <p>Просмотрено {{ checked.length }} из {{ steps.length }} · Для проверки инструкции</p>
      </header>
      <section v-for="(row, i) in rows" :key="row.step.id">
        <h2>{{ checked.includes(row.step.id) ? '☑' : '☐' }} {{ num(i) }}. {{ row.step.title || 'Без названия' }}</h2>
        <p><b>{{ row.step.sku }} · {{ row.part?.name || 'Нет в ведомости' }} · {{ row.step.quantity }} шт.</b>
          <span v-if="row.step.configuration"> · {{ row.step.configuration }}</span>
          <span v-if="row.after.length"> · После шага {{ row.after.join(', ') }}</span>
        </p>
        <p class="run-copy">{{ row.step.text || 'Для этого шага пока нет инструкции.' }}</p>
        <p v-if="row.places.length">На схеме · {{ row.places.map((o) => o.label).join(', ') }}</p>
        <p v-if="row.image">Иллюстрация · {{ row.image.name }}</p>
        <img v-if="row.src" :src="row.src" :alt="row.image?.name">
        <p v-for="message in row.warnings" :key="message"><b>Проверить · </b>{{ message }}</p>
        <p class="run-line">Заметки</p>
      </section>
    </article>
  </Teleport>
</template>
