<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, onUnmounted, shallowRef, useTemplateRef, watch } from 'vue'
import { findScene } from '../catalog'
import { decodeBytes, download, errorText, fileBase64 } from '../files'
import { bundle, canonicalManifest, compare, getRelease, mode, parseCSV, publish, restore, save } from '../gateway'
import { href, open, projectPath, relativePair } from '../routes'
import type { Asset, CameraView, Comparison, Issue, Release, Revision } from '../types'
import type { CameraPose } from '../viewer/timeline'
import ManualPage from './ManualPage.vue'
import MediaPage from './MediaPage.vue'
import ReviewPage from './ReviewPage.vue'

const props = defineProps<{
  project: import('../types').Project
  page: string
  subpage?: string
  params: URLSearchParams
}>()
const StudioScene = defineAsyncComponent(() => import('../viewer/StudioScene.vue'))
const pages = [
  { page: '', label: 'Паспорт' },
  { page: 'assembly', label: 'Сборка' },
  { page: 'bom', label: 'Ведомость' },
  { page: 'manual', label: 'Инструкция' },
  { page: 'revisions', label: 'Ревизии' },
  { page: 'compare', label: 'Сравнение' },
  { page: 'reviews', label: 'Сверка' },
  { page: 'media', label: 'Материалы' },
  { page: 'releases', label: 'Выпуск' },
]
const result = shallowRef<Comparison>()
const loading = shallowRef(false)
const busy = shallowRef(false)
const status = shallowRef('')
const problem = shallowRef('')
const initialPair = relativePair(props.project, props.params)
const pair = computed(() => props.params.has('from') || props.params.has('to')
  ? relativePair(props.project, props.params) : initialPair)
const before = computed(() => props.project.revisions.find(({ id }) => id === pair.value.from))
const revision = computed(() => props.project.revisions.find(({ id }) => id === pair.value.to))
const scene = computed(() => findScene(props.project.scene))
const selected = shallowRef('')
const phase = shallowRef<'before' | 'after'>('after')
const viewName = shallowRef('')
const assemblyViewer = useTemplateRef<{
  activate: () => void
  captureView: () => { camera: CameraPose; pose: number } | undefined
  applyView: (camera: CameraPose, pose: number) => void
}>('assemblyViewer')
const pendingView = shallowRef<CameraView>()
const filtered = shallowRef('')
const published = computed(() => props.project.releases?.some(({ revision }) => revision === pair.value.to) ?? false)
const locked = computed(() => props.project.releases?.some(({ revision, previous }) => revision === pair.value.to || previous === pair.value.to) ?? false)
const openCount = computed(() => result.value?.issues.filter(({ resolved }) => !resolved).length)
const model = computed(() => (phase.value === 'before' && props.page !== 'manual' ? before.value : revision.value)?.assets?.find(({ id }) => id === 'assembly')?.data)
const modelURL = shallowRef<string>()
const release = shallowRef<Release>()
const newRevision = shallowRef('')
const csv = shallowRef<File>()
const bindSKU = shallowRef('')
const bindId = shallowRef('')
const bindLabel = shallowRef('')
const bindConfiguration = shallowRef('')
const allocationSKU = shallowRef('')
const allocated = shallowRef(0)
const reserve = shallowRef(0)
const guide = shallowRef(-1)
const steps = [
  { title: 'Выбери замечание', text: 'Справа видно основание проверки. Выбор строки связан с экземпляром в модели.', page: 'reviews' },
  { title: 'Сверь инструкцию', text: 'Артикул, количество, кадр и порядок правятся в отдельных шагах.', page: 'manual' },
  { title: 'Забери выпуск', text: 'Скачай пакет и проверь его в другом окне или через Go CLI.', page: 'releases' },
]
const part = computed(() => revision.value?.occurrences.find(({ id }) => id === selected.value))
const sceneRevision = computed(() => phase.value === 'before' ? before.value : revision.value)
const sceneMissing = computed(() => props.project.scene === 'perelist'
  ? sceneRevision.value?.occurrences.filter(({ id }) => id.startsWith('slot-') && !sceneRevision.value?.steps.some(({ occurrences }) => occurrences.includes(id))).map(({ id }) => id)
  : undefined)
const sceneSpares = computed(() => sceneRevision.value?.bom.some(({ spare }) => (spare ?? 0) > 0))
const inspected = computed(() => revision.value?.occurrences.filter(({ label, id, sku }) =>
  (label + ' ' + id + ' ' + sku).toLowerCase().includes(filtered.value.toLowerCase())) ?? [])

function link(page = '', extra?: { part?: string; step?: string; issue?: string }) {
  return href(projectPath(props.project.id, page, { ...pair.value, ...extra }))
}
function go(page: string) { open(projectPath(props.project.id, page, pair.value)) }

watch(() => [props.project, pair.value.from, pair.value.to] as const, async ([project, from, to], _, onCleanup) => {
  if (!from || !to) return
  let active = true
  loading.value = true
  onCleanup(() => { active = false })
  try {
    const report = await compare(project, { from, to })
    if (active) result.value = report
  } catch (cause) {
    if (active) { problem.value = errorText(cause); result.value = undefined }
  } finally { if (active) loading.value = false }
}, { immediate: true })

watch(() => props.params.get('part'), (id) => { if (id) selected.value = id }, { immediate: true })
watch(() => [props.params.get('view'), props.params.get('viewRevision'), before.value, revision.value] as const, async ([id, side, old, updated]) => {
  const source = side && side === old?.id ? old : updated
  const found = source?.assets?.find((asset) => asset.id === id)?.view
  if (!found) return
  await nextTick()
  await openView(found)
}, { immediate: true })
watch(assemblyViewer, (viewer) => { if (viewer && pendingView.value) viewer.activate() })
watch(model, (data) => {
  if (modelURL.value) URL.revokeObjectURL(modelURL.value)
  modelURL.value = data ? URL.createObjectURL(new Blob([decodeBytes(data)], { type: 'model/gltf-binary' })) : undefined
}, { immediate: true })
onUnmounted(() => { if (modelURL.value) URL.revokeObjectURL(modelURL.value) })

watch(() => props.page === 'releases' ? props.subpage : undefined, async (id, _, onCleanup) => {
  release.value = undefined
  if (!id) return
  let valid = true
  onCleanup(() => { valid = false })
  try {
    const entry = await getRelease(props.project.id, id)
    if (valid) release.value = entry
  } catch (cause) { if (valid) problem.value = errorText(cause) }
}, { immediate: true })

async function action(work: () => Promise<void>, message?: string) {
  problem.value = ''
  status.value = ''
  busy.value = true
  try { await work(); if (message) status.value = message }
  catch (cause) { problem.value = errorText(cause) }
  finally { busy.value = false }
}
async function patch(change: (draft: Revision) => void, message = 'Черновик сохранён') {
  if (locked.value) return
  await action(async () => {
    if (!revision.value) throw new Error('Выбери новую ревизию')
    const target = structuredClone(revision.value)
    change(target)
    await save({ ...props.project, revisions: props.project.revisions.map((row) => row.id === target.id ? target : row) })
  }, message)
}
function decide(issue: Issue, note: string) {
  if (locked.value) return
  void action(async () => {
    await save({ ...props.project, decisions: { ...props.project.decisions, [issue.id]: { fingerprint: issue.fingerprint, note } } })
  }, 'Решение сохранено')
}
function addAsset(asset: Asset) {
  void patch((draft) => { draft.assets = [...(draft.assets ?? []).filter(({ id }) => id !== asset.id), asset] })
}
function capture() {
  const view = assemblyViewer.value?.captureView()
  if (!view || phase.value !== 'after') { problem.value = 'Открой 3D новой ревизии и выбери ракурс'; return }
  const name = viewName.value.trim()
  if (!name) { problem.value = 'Назови ракурс'; return }
  const { azimuth, elevation, distance, target } = view.camera
  const radius = Math.cos(elevation) * distance
  const position: CameraView['position'] = [
    target[0] + Math.sin(azimuth) * radius, target[1] + Math.sin(elevation) * distance,
    target[2] + Math.cos(azimuth) * radius,
  ]
  addAsset({ id: crypto.randomUUID(), name, view: { position, target: [...target], revision: pair.value.to, pose: view.pose } })
  viewName.value = ''
}
function applyView() {
  const view = pendingView.value
  if (!view || !assemblyViewer.value?.captureView()) return
  const [x, y, z] = view.position.map((value, index) => value - view.target[index])
  const distance = Math.hypot(x, y, z)
  pendingView.value = undefined
  if (distance > 0) assemblyViewer.value.applyView({
    azimuth: Math.atan2(x, z), elevation: Math.asin(y / distance), distance, target: view.target,
  }, view.pose)
}
async function openView(view: CameraView) {
  pendingView.value = view
  phase.value = view.revision === pair.value.from ? 'before' : 'after'
  await nextTick()
  if (assemblyViewer.value?.captureView()) applyView()
  else assemblyViewer.value?.activate()
}
function addOccurrence() {
  const sku = bindSKU.value
  const label = bindLabel.value.trim()
  const id = (bindId.value || selected.value).trim()
  if (!id || !sku || !label) { problem.value = 'Укажи ID, артикул и название экземпляра'; return }
  if (revision.value?.occurrences.some((row) => row.id === id)) { problem.value = 'Этот экземпляр уже связан'; return }
  const configuration = bindConfiguration.value.trim() || undefined
  void patch((draft) => { draft.occurrences.push({ id, sku, label, configuration }) })
}
function selectAllocation(sku: string) {
  const row = revision.value?.bom.find((part) => part.sku === sku)
  allocationSKU.value = sku
  allocated.value = row?.install ?? row?.quantity ?? 0
  reserve.value = row?.spare ?? 0
}
function saveAllocation() {
  const row = revision.value?.bom.find(({ sku }) => sku === allocationSKU.value)
  if (!row || allocated.value + reserve.value !== row.quantity) {
    problem.value = 'Количество на монтаж и в запас должно совпадать с комплектом'
    return
  }
  void patch((draft) => {
    const item = draft.bom.find(({ sku }) => sku === row.sku)
    if (item) { item.install = allocated.value; item.spare = reserve.value }
  })
}
function uploadModel(event: Event) {
  const file = (event.target as HTMLInputElement).files?.[0]
  if (!file) return
  void action(async () => {
    if (!file.name.toLowerCase().endsWith('.glb') || file.size > 9_000_000) throw new Error('Выбери GLB размером до 9 МБ')
    const header = new DataView(await file.slice(0, 12).arrayBuffer())
    if (header.byteLength < 12 || header.getUint32(0, true) !== 0x46546c67 || header.getUint32(4, true) !== 2 || header.getUint32(8, true) !== file.size) {
      throw new Error('Файл должен быть целым GLB версии 2')
    }
    const asset = { id: 'assembly', name: file.name, data: await fileBase64(file) }
    const target = pair.value.to
    const next = structuredClone(props.project)
    const draft = next.revisions.find(({ id }) => id === target)
    if (!draft || locked.value) throw new Error('Сначала создай черновик ревизии')
    draft.assets = [...(draft.assets ?? []).filter(({ id }) => id !== asset.id), asset]
    await save(next)
  }, 'Модель добавлена')
}
function addRevision() {
  void action(async () => {
    const id = newRevision.value.trim()
    if (!/^[\w.-]{1,24}$/.test(id) || props.project.revisions.some((row) => row.id === id)) {
      throw new Error('Укажи уникальное имя ревизии из букв латиницы, цифр, точки или дефиса')
    }
    const last = revision.value
    if (!last) throw new Error('Выбери ревизию, которую нужно продолжить')
    const sourceCsv = csv.value ? await csv.value.text() : undefined
    const bom = sourceCsv === undefined ? last.bom : await parseCSV(sourceCsv)
    await save({ ...props.project, revisions: [...props.project.revisions, { ...last, id, bom, sourceCsv }] })
    newRevision.value = ''
    csv.value = undefined
    open(projectPath(props.project.id, 'reviews', { from: last.id, to: id }))
  }, 'Новая ревизия добавлена')
}
function finalize() {
  void action(async () => {
    const output = await publish(props.project, pair.value)
    open(projectPath(props.project.id, 'releases/' + output.id, pair.value))
  }, 'Выпуск зафиксирован')
}
function saveArchive() {
  const entry = release.value
  if (!entry) return
  void action(async () => {
    if (mode.value === 'server') {
      const url = '/api/studio/projects/' + encodeURIComponent(props.project.id) + '/releases/' + encodeURIComponent(entry.id) + '/bundle'
      const response = await fetch(url)
      if (!response.ok) throw new Error('Архив выпуска недоступен')
      download(await response.blob(), props.project.id + '-' + entry.revision + '.zip', 'application/zip')
      return
    }
    const { data } = await bundle(entry.manifest)
    download(decodeBytes(data), props.project.id + '-' + entry.revision + '.zip', 'application/zip')
  })
}
function saveManifest() {
  const entry = release.value
  if (entry) void action(async () => {
    download(await canonicalManifest(props.project.id, entry), 'manifest-' + entry.revision + '.json')
  })
}
function restoreDraft() {
  const entry = release.value
  const id = newRevision.value.trim()
  if (!entry || !/^[A-Za-z0-9][\w.-]{0,23}$/.test(id) || props.project.revisions.some((row) => row.id === id)) {
    problem.value = 'Укажи уникальное имя новой ревизии'
    return
  }
  void action(async () => {
    await restore(props.project, entry, id)
    open(projectPath(props.project.id, 'reviews', { from: entry.revision, to: id }))
    newRevision.value = ''
  }, 'Из выпуска создан черновик')
}
function nextGuide() {
  if (guide.value >= steps.length - 1) { guide.value = -1; return }
  guide.value++
  go(steps[guide.value].page)
}
</script>

<template>
  <section class="studio-workspace">
    <div class="studio-frame studio-project-header">
      <a class="studio-back" href="#/projects">← Проекты</a>
      <div class="studio-section-title">
        <div><p class="studio-kicker">{{ scene?.type || 'Собственный проект' }}</p><h1>{{ project.title }}</h1></div>
        <div class="studio-actions">
          <span class="studio-pill">{{ pair.from }} → {{ pair.to }}</span>
          <span class="studio-pill" v-if="locked">{{ published ? 'Ревизия выпущена' : 'Ревизия входит в выпуск' }}</span>
          <button v-if="guide < 0" class="studio-button" @click="nextGuide">Как сверять</button>
        </div>
      </div>
      <nav class="studio-work-nav" aria-label="Страницы проекта">
        <a v-for="tab in pages" :key="tab.page" :href="link(tab.page)" :aria-current="page === tab.page ? 'page' : undefined">
          {{ tab.label }} <span v-if="tab.page === 'reviews' && openCount">{{ openCount }}</span>
        </a>
      </nav>
    </div>

    <div v-if="revision && before" class="studio-frame studio-work-body">
      <p v-if="problem" class="studio-error" role="alert">{{ problem }}</p>
      <p v-if="status" class="studio-success" role="status">{{ status }}</p>

      <aside v-if="guide >= 0" class="studio-panel studio-guide" aria-label="Тур по сверке">
        <div><p class="studio-kicker">Шаг {{ guide + 1 }} из {{ steps.length }}</p><h2>{{ steps[guide].title }}</h2><p>{{ steps[guide].text }}</p></div>
        <div class="studio-actions">
          <button class="studio-button" @click="guide = -1">Пропустить</button>
          <button class="studio-button solid" @click="nextGuide">{{ guide === steps.length - 1 ? 'Готово' : 'Дальше' }}</button>
        </div>
      </aside>

      <section v-if="!page" class="studio-project-overview">
        <img v-if="scene" :src="scene.poster" :alt="scene.type">
        <div class="studio-panel">
          <p class="studio-kicker">Рабочая пара {{ pair.from }} → {{ pair.to }}</p>
          <h2>{{ scene?.question || 'Проверь изменения в комплекте' }}</h2>
          <p>{{ scene?.caption || 'Открой очередь, чтобы связать изменения ведомости с шагами инструкции.' }}</p>
          <div class="studio-actions"><a class="studio-button solid" :href="link('reviews')">Открыть сверку ↗</a><a class="studio-button" :href="link('assembly')">Посмотреть сборку</a></div>
        </div>
      </section>

      <template v-else-if="page === 'assembly'">
        <div class="studio-work-grid">
          <aside class="studio-panel studio-form">
            <h2>Экземпляры</h2>
            <label>Найти деталь <input v-model="filtered" placeholder="Артикул или название"></label>
            <p v-if="!inspected.length" class="studio-muted">Список пуст. Выбери узел на модели и задай артикул.</p>
            <button v-for="row in inspected" :key="row.id" type="button" class="studio-issue"
                    :aria-pressed="selected === row.id" @click="selected = row.id">
              <span>{{ row.sku }}</span><strong>{{ row.label }}</strong>
            </button>
          </aside>
          <div>
            <StudioScene v-if="scene || modelURL" ref="assemblyViewer" :scene="project.scene || 'custom'" :model-url="modelURL"
                         :selected="selected" :revision="phase" :missing="sceneMissing" :spares="sceneSpares"
                         @ready="applyView" @select="selected = $event" @revision="phase = $event" />
            <p v-else class="studio-panel studio-muted">Добавь свою модель GLB. Имена узлов станут заголовками экземпляров.</p>
            <div v-if="part" class="studio-inline-list">
              <b>{{ part.label }} · {{ part.sku }}</b>
              <a :href="link('reviews', { part: part.id })">Связанные замечания ↗</a>
            </div>
            <div v-if="scene || modelURL" class="studio-panel studio-form">
              <h3>Ракурсы сборки</h3>
              <div v-for="asset in revision.assets?.filter(({ view }) => view)" :key="asset.id">
                <button class="studio-text" @click="asset.view && openView(asset.view)">{{ asset.name }}</button>
              </div>
              <form v-if="!locked" class="studio-form" @submit.prevent="capture">
                <label>Название ракурса <input v-model="viewName" required maxlength="100" placeholder="Например, крепление под платой"></label>
                <div><button class="studio-button" :disabled="busy || phase === 'before'">Сохранить ракурс</button></div>
              </form>
            </div>
            <div v-if="!locked" class="studio-panel studio-form">
              <label>Модель новой ревизии <input type="file" accept=".glb,model/gltf-binary" :disabled="busy" @change="uploadModel"></label>
              <form class="studio-form" @submit.prevent="addOccurrence">
                <h3>Привязать экземпляр</h3>
                <div class="studio-columns">
                  <label>ID узла <input v-model="bindId" :placeholder="selected || 'Например, slot-12'"></label>
                  <label>Название <input v-model="bindLabel" placeholder="Например, правая кассета"></label>
                </div>
                <label>Артикул <select v-model="bindSKU" required><option value="" disabled>Выбери артикул</option>
                  <option v-for="row in revision.bom" :key="row.sku" :value="row.sku">{{ row.sku }} · {{ row.name }}</option>
                </select></label>
                <label>Комплектация <input v-model="bindConfiguration" placeholder="Общая"></label>
                <div><button class="studio-button solid" :disabled="busy">Сохранить привязку</button></div>
              </form>
            </div>
          </div>
        </div>
      </template>

      <section v-else-if="page === 'bom'" class="studio-panel">
        <div class="studio-review-heading"><h2>Ведомость {{ revision.id }}</h2><a :href="link('compare')">Сравнить версии ↗</a></div>
        <div class="studio-scroll">
          <table class="studio-table"><thead><tr><th>Артикул</th><th>Деталь</th><th>Комплект</th><th>Монтаж</th><th>Запас</th></tr></thead>
          <tbody><tr v-for="row in revision.bom" :key="row.sku">
            <td><a :href="link('assembly', { part: revision.occurrences.find(({ sku }) => sku === row.sku)?.id })">{{ row.sku }}</a></td>
            <td>{{ row.name }}</td><td>{{ row.quantity }}</td><td>{{ row.install ?? '—' }}</td><td>{{ row.spare ?? '—' }}</td>
          </tr></tbody></table>
        </div>
        <form v-if="!locked && revision.bom.length" class="studio-form studio-allocation" @submit.prevent="saveAllocation">
          <h3>Распределить комплект</h3>
          <label>Артикул
            <select :value="allocationSKU" required @change="selectAllocation(($event.target as HTMLSelectElement).value)">
              <option value="" disabled>Выбери позицию</option>
              <option v-for="row in revision.bom" :key="row.sku" :value="row.sku">{{ row.sku }} · {{ row.name }}</option>
            </select>
          </label>
          <div class="studio-columns">
            <label>На монтаж <input v-model.number="allocated" required type="number" min="0"></label>
            <label>В запас <input v-model.number="reserve" required type="number" min="0"></label>
          </div>
          <div><button class="studio-button solid" :disabled="busy || !allocationSKU">Сохранить распределение</button></div>
        </form>
      </section>

      <ManualPage v-else-if="page === 'manual'" :revision="revision" :step="params.get('step') || undefined" :locked="locked" :busy="busy"
                  :project-title="project.title" :scene="scene?.id" :model-url="modelURL" :run="params.get('run') === '1'"
                  :assembly-link="link('assembly')"
                  @save="patch((draft) => { draft.steps = $event })" />
      <MediaPage v-else-if="page === 'media'" :revision="revision" :before="before" :scene="project.scene" :locked="locked" :busy="busy"
                 :assembly-link="link('assembly')" :step="params.get('step') || undefined" @add="addAsset" />

      <section v-else-if="page === 'revisions'" class="studio-work-grid">
        <div class="studio-panel studio-form">
          <h2>История ревизий</h2>
          <a v-for="(row, index) in project.revisions.slice(1)" :key="row.id" class="studio-issue" :href="href(projectPath(project.id, 'compare', { from: project.revisions[index].id, to: row.id }))">
            <span>Сопоставить</span><strong>{{ project.revisions[index].id }} → {{ row.id }}</strong>
          </a>
        </div>
        <form class="studio-panel studio-form" @submit.prevent="addRevision">
          <h2>Добавить ревизию</h2>
          <p>Шаги и связи {{ revision.id }} перейдут в новый черновик. Ведомость можно заменить CSV.</p>
          <label>Имя ревизии <input v-model="newRevision" required maxlength="24" placeholder="R6"></label>
          <label>Новая ведомость <input type="file" accept=".csv,text/csv" @change="csv = ($event.target as HTMLInputElement).files?.[0]"></label>
          <div><button class="studio-button solid" :disabled="busy">Сохранить ревизию</button></div>
        </form>
      </section>

      <section v-else-if="page === 'compare'" class="studio-panel studio-form">
        <div class="studio-review-heading"><h2>Различия ведомостей</h2><a :href="link('reviews')">К проверкам ↗</a></div>
        <div class="studio-columns">
          <label>С чем сравнить
            <select :value="pair.from" @change="open(projectPath(project.id, 'compare', { ...pair, from: ($event.target as HTMLSelectElement).value }))">
              <option v-for="row in project.revisions.slice(0, project.revisions.indexOf(revision))" :key="row.id" :value="row.id">{{ row.id }}</option>
            </select>
          </label>
          <label>Что проверяем
            <select :value="pair.to" @change="open(projectPath(project.id, 'compare', { to: ($event.target as HTMLSelectElement).value }))">
              <option v-for="row in project.revisions.slice(1)" :key="row.id" :value="row.id">{{ row.id }}</option>
            </select>
          </label>
        </div>
        <StudioScene v-if="scene || modelURL" :scene="project.scene || 'custom'" :model-url="modelURL"
                     :selected="selected" :revision="phase" compact @select="selected = $event" @revision="phase = $event" />
        <p v-if="!result?.changes.length">Ведомости совпадают по составу и количествам.</p>
        <div v-else class="studio-scroll">
          <table class="studio-table"><thead><tr><th>Артикул</th><th>Деталь</th><th>{{ pair.from }}</th><th>{{ pair.to }}</th></tr></thead>
          <tbody><tr v-for="row in result.changes" :key="row.sku" :class="{ 'studio-row-active': part?.sku === row.sku }">
            <td><button class="studio-text" @click="selected = revision.occurrences.find(({ sku }) => sku === row.sku)?.id || before.occurrences.find(({ sku }) => sku === row.sku)?.id || ''">{{ row.sku }}</button></td>
            <td>{{ row.name }}</td><td>{{ row.before }}</td><td>{{ row.after }}</td>
          </tr></tbody></table>
        </div>
      </section>

      <ReviewPage v-else-if="page === 'reviews'" :project="project" :revision="revision" :before="before" :pair="pair"
                  :result="result" :loading="loading" :locked="locked" :busy="busy" :model-url="modelURL"
                  :selected-part="selected" :selected-issue="params.get('issue') || undefined"
                  @patch="patch" @decide="decide" @part="selected = $event" />

      <section v-else-if="page === 'releases'" class="studio-work-grid">
        <div class="studio-panel studio-form">
          <h2>История выпусков</h2>
          <p v-if="!project.releases?.length" class="studio-muted">Выпусков пока нет.</p>
          <a v-for="row in project.releases" :key="row.id" class="studio-issue"
             :href="href(projectPath(project.id, 'releases/' + row.id, { from: row.previous, to: row.revision }))">
            <span>{{ row.previous }} → {{ row.revision }}</span><strong>Открыть выпуск {{ row.revision }}</strong>
          </a>
        </div>
        <div class="studio-panel studio-form">
          <template v-if="release">
            <h2>Выпуск {{ release.revision }}</h2>
            <p>Скачай инструкцию, манифест и входы. Пакет можно пересчитать на странице проверки.</p>
            <div class="studio-actions"><button class="studio-button solid" :disabled="busy" @click="saveArchive">Скачать ZIP</button><button class="studio-button" @click="saveManifest">Манифест JSON</button>
              <a class="studio-button" href="#/verify">Проверить пакет ↗</a></div>
            <details><summary>Создать черновик из выпуска</summary>
              <form class="studio-form" @submit.prevent="restoreDraft">
                <label>Имя новой ревизии <input v-model="newRevision" placeholder="R6" maxlength="24" required></label>
                <div><button class="studio-button" :disabled="busy">Открыть черновик</button></div>
              </form>
            </details>
          </template>
          <p v-else-if="subpage" role="status">Открываем выпуск…</p>
          <template v-else>
            <h2>Выпустить {{ revision.id }}</h2>
            <p v-if="openCount">Открытых проверок {{ openCount }}. <a :href="link('reviews')">Перейти к сверке.</a></p>
            <p v-else-if="loading">Пересчитываем готовность…</p>
            <p v-else-if="published">Эта ревизия уже зафиксирована. Открой её в истории выпусков.</p>
            <p v-else>В пакет войдут утверждённые шаги, ведомости, материалы и проверяемый манифест.</p>
            <div class="studio-actions">
              <button class="studio-button solid" :disabled="busy || loading || openCount !== 0 || published" @click="finalize">Зафиксировать выпуск</button>
              <button v-if="result" class="studio-button" @click="download(JSON.stringify(result, null, 2), 'review-' + revision.id + '.json')">Скачать текущий отчёт</button>
            </div>
          </template>
        </div>
      </section>

      <p v-else>Страница проекта не найдена. <a :href="link()">Открыть паспорт изделия</a></p>
    </div>
  </section>
</template>
