<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { findScene } from '../catalog'
import { errorText } from '../files'
import { compare, mode, parseCSV, save, workspace } from '../gateway'
import { href, open, projectPath, relativePair } from '../routes'
import type { Issue, Part, Project } from '../types'

const props = defineProps<{ creating?: boolean; inbox?: boolean }>()
const title = shallowRef('')
const before = shallowRef('R1')
const after = shallowRef('R2')
const input = shallowRef<{ file: string; parts: Part[]; text: string }[]>([])
const textBefore = shallowRef('')
const textAfter = shallowRef('')
const mappedSKU = shallowRef('')
const mappedName = shallowRef('')
const mappedQuantity = shallowRef('')
const delimiter = shallowRef('')
const problem = shallowRef('')
const busy = shallowRef(false)
const queue = shallowRef<{ project: Project; item: Issue }[]>([])
const ready = shallowRef(false)

const custom = computed(() => workspace.value.filter((row) => row.version > 0 || !findScene(row.id)))
const demo = computed(() => workspace.value.filter((row) => row.version === 0 && findScene(row.id)))

watch(() => [props.inbox, workspace.value], async (_, __, onCleanup) => {
  if (!props.inbox) return
  let current = true
  onCleanup(() => { current = false })
  ready.value = false
  try {
    const groups = await Promise.all(workspace.value.map(async (project) => {
      const pair = relativePair(project, new URLSearchParams())
      if (!pair.from) return []
      const result = await compare(project, pair)
      return result.issues.filter(({ resolved }) => !resolved).map((item) => ({ project, item }))
    }))
    if (current) queue.value = groups.flat()
  } catch (cause) {
    if (current) problem.value = errorText(cause)
  } finally {
    if (current) ready.value = true
  }
}, { immediate: true })

async function readFile(event: Event, side: 'before' | 'after') {
  problem.value = ''
  const file = (event.target as HTMLInputElement).files?.[0]
  if (!file) return
  try {
    if (file.size > 1_000_000) throw new Error('Ведомость должна быть меньше 1 МБ')
    const text = await file.text()
    if (side === 'before') textBefore.value = text
    else textAfter.value = text
    input.value = []
  } catch (cause) { problem.value = errorText(cause) }
}

async function preview() {
  problem.value = ''
  busy.value = true
  input.value = []
  try {
    if (!textBefore.value.trim() || !textAfter.value.trim()) throw new Error('Добавь обе ведомости')
    const entries = [{ file: before.value, text: textBefore.value }, { file: after.value, text: textAfter.value }]
    const columns = { sku: mappedSKU.value.trim(), name: mappedName.value.trim(), quantity: mappedQuantity.value.trim() }
    const parts = await Promise.all(entries.map(async ({ file, text }) => {
      try { return { file, text, parts: await parseCSV(text, columns, delimiter.value || undefined) } }
      catch (cause) { throw new Error(file + ' · ' + errorText(cause)) }
    }))
    input.value = parts
  } catch (cause) { problem.value = errorText(cause) }
  finally { busy.value = false }
}

async function create() {
  if (input.value.length !== 2) { await preview(); return }
  problem.value = ''
  busy.value = true
  try {
    if (!title.value.trim()) throw new Error('Введи название проекта')
    const names = [before.value.trim(), after.value.trim()]
    if (new Set(names).size !== 2 || names.some((name) => !name)) throw new Error('Укажи разные названия ревизий')
    const created = await save({
      id: crypto.randomUUID(), title: title.value.trim(), scene: '', version: 0, decisions: {},
      revisions: input.value.map(({ parts, text }, index) => ({ id: names[index], bom: parts, steps: [], occurrences: [], sourceCsv: text })),
    })
    open(projectPath(created.id, 'reviews'))
  } catch (cause) { problem.value = errorText(cause) }
  finally { busy.value = false }
}
</script>

<template>
  <section class="studio-frame studio-page">
    <template v-if="creating">
      <a class="studio-back" href="#/projects">← Проекты</a>
      <header class="studio-section-title">
        <div><p class="studio-kicker">Импорт ведомостей</p><h1>Новый проект</h1></div>
        <p>Загрузи две ревизии в CSV или вставь их содержимое. После предпросмотра сможешь добавить модель и шаги инструкции.</p>
      </header>
      <form class="studio-form studio-panel" @submit.prevent="create">
        <label>Название изделия <input v-model="title" maxlength="80" placeholder="Например, корпус контроллера" required></label>
        <div class="studio-columns">
          <div class="studio-form">
            <label>Старая ревизия <input v-model="before" maxlength="24" required @input="input = []"></label>
            <label>Ведомость до <input type="file" accept=".csv,text/csv,text/plain" @change="readFile($event, 'before')"></label>
            <label>Содержимое CSV до <textarea v-model="textBefore" rows="6" placeholder="sku,name,quantity" @input="input = []"></textarea></label>
          </div>
          <div class="studio-form">
            <label>Новая ревизия <input v-model="after" maxlength="24" required @input="input = []"></label>
            <label>Ведомость после <input type="file" accept=".csv,text/csv,text/plain" @change="readFile($event, 'after')"></label>
            <label>Содержимое CSV после <textarea v-model="textAfter" rows="6" placeholder="sku,name,quantity" @input="input = []"></textarea></label>
          </div>
        </div>
        <details><summary>Сопоставить столбцы</summary>
          <div class="studio-columns">
            <label>Заголовок артикула <input v-model="mappedSKU" placeholder="sku" @input="input = []"></label>
            <label>Заголовок названия <input v-model="mappedName" placeholder="name" @input="input = []"></label>
            <label>Заголовок количества <input v-model="mappedQuantity" placeholder="quantity" @input="input = []"></label>
            <label>Разделитель <select v-model="delimiter" @change="input = []">
              <option value="">Определить автоматически</option><option value=",">Запятая</option>
              <option value=";">Точка с запятой</option><option :value="'\t'">Табуляция</option>
            </select></label>
          </div>
        </details>
        <p v-if="problem" class="studio-error" role="alert">{{ problem }}</p>
        <div v-if="input.length" class="studio-columns">
          <div v-for="group in input" :key="group.file">
            <h2>{{ group.file }} · {{ group.parts.length }}</h2>
            <table class="studio-table">
              <thead><tr><th>Артикул</th><th>Деталь</th><th>Кол.</th></tr></thead>
              <tbody><tr v-for="part in group.parts.slice(0, 5)" :key="part.sku"><td>{{ part.sku }}</td><td>{{ part.name }}</td><td>{{ part.quantity }}</td></tr></tbody>
            </table>
          </div>
        </div>
        <div class="studio-actions">
          <button v-if="!input.length" class="studio-button solid" :disabled="busy" type="button" @click="preview">Проверить CSV</button>
          <button v-else class="studio-button solid" :disabled="busy" type="submit">Создать проект</button>
        </div>
      </form>
    </template>

    <template v-else-if="inbox">
      <header class="studio-section-title"><div><p class="studio-kicker">Все проекты</p><h1>Очередь сверки</h1></div>
        <p>Открой замечание, чтобы перейти к связанной детали или шагу инструкции.</p>
      </header>
      <p v-if="problem" class="studio-error" role="alert">{{ problem }}</p>
      <p v-else-if="!ready" role="status">Пересчитываем проверки…</p>
      <p v-else-if="!queue.length">Открытых проверок нет.</p>
      <div v-else class="studio-list">
        <a v-for="{ project, item } in queue" :key="project.id + item.id"
           :href="href(projectPath(project.id, 'reviews', { issue: item.id }))">
          <span><small>{{ project.title }} · {{ item.sku || 'Инструкция' }}</small><strong>{{ item.title }}</strong></span><span aria-hidden="true">↗</span>
        </a>
      </div>
    </template>

    <template v-else>
      <header class="studio-section-title">
        <div><p class="studio-kicker">{{ mode === 'server' ? 'Серверное рабочее пространство' : 'Рабочее пространство браузера' }}</p><h1>Проекты</h1></div>
        <a class="studio-button solid" href="#/projects/new">Создать проект <span aria-hidden="true">＋</span></a>
      </header>
      <div v-if="custom.length" class="studio-list">
        <a v-for="project in custom" :key="project.id" :href="href(projectPath(project.id))">
          <span><small>{{ project.revisions.map(({ id }) => id).join(' → ') }}</small><strong>{{ project.title }}</strong></span>
          <span>{{ project.releases?.length ? 'Есть выпуск' : 'Черновик' }} ↗</span>
        </a>
      </div>
      <p v-else class="studio-panel studio-muted">Добавь свою ведомость или попробуй один из готовых проектов.</p>
      <h2 v-if="demo.length" class="studio-list-title">Готовые примеры</h2>
      <div class="studio-list">
        <a v-for="project in demo" :key="project.id" :href="href(projectPath(project.id))">
          <span><small>{{ findScene(project.scene)?.type }}</small><strong>{{ project.title }}</strong></span><span aria-hidden="true">↗</span>
        </a>
      </div>
    </template>
  </section>
</template>
