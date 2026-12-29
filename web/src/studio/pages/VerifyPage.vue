<script setup lang="ts">
import ArchiveIndex from '../ArchiveIndex.vue'
import type { BundleInspection } from '../gateway'
import { shallowRef, nextTick } from 'vue'
import { errorText, fileBase64 } from '../files'
import { save, verify, verifyBundle } from '../gateway'
import { open, projectPath } from '../routes'
import type { Pair, Project, Verification } from '../types'

const file = shallowRef<File>()
const text = shallowRef('')
const result = shallowRef<Verification>()
const portable = shallowRef<{ project: Project } & Pair>()
const problem = shallowRef('')
const busy = shallowRef(false)

const inspection = shallowRef<BundleInspection>()
const input = shallowRef<HTMLInputElement>()
const dragging = shallowRef(false)

function choose(item?: File) {
  if (busy.value) return
  file.value = item
  inspection.value = undefined
  result.value = undefined
  portable.value = undefined
  problem.value = ''
}

function reset() {
  choose()
  if (input.value) input.value.value = ''
  nextTick(() => input.value?.focus())
}
function drop(event: DragEvent) {
  dragging.value = false
  if (busy.value || !event.dataTransfer) return
  const files = event.dataTransfer.files
  if (files.length !== 1) {
    reset()
    problem.value = 'Перетащи один ZIP или JSON'
    return
  }
  if (input.value) input.value.files = files
  choose(files[0])
}

async function check() {
  if (busy.value) return
  inspection.value = undefined
  result.value = undefined
  portable.value = undefined
  problem.value = ''
  busy.value = true
  try {
    if (file.value && file.value.size > 32 * 1024 * 1024) throw new Error('Пакет должен быть не больше 32 МиБ')
    const header = file.value && new Uint8Array(await file.value.slice(0, 4).arrayBuffer())
    const zip = header && header[0] === 0x50 && header[1] === 0x4b
    if (zip && file.value) {
      const verified = await verifyBundle(await fileBase64(file.value))
      result.value = verified.validation
      portable.value = verified.snapshot
      if (verified.validation.valid && verified.files?.length) inspection.value = verified
    } else {
      const manifest = JSON.parse(file.value ? await file.value.text() : text.value)
      result.value = await verify(manifest)
      if (result.value.valid) portable.value = manifest.snapshot
    }
  } catch (cause) {
    problem.value = cause instanceof SyntaxError ? 'В файле нет корректного манифеста JSON' : errorText(cause)
  } finally { busy.value = false }
}
async function copyProject() {
  const snapshot = portable.value
  if (!snapshot) return
  busy.value = true
  problem.value = ''
  try {
    const project = await save({ ...snapshot.project, id: crypto.randomUUID(), version: 0, releases: [] })
    open(projectPath(project.id, 'reviews', { from: snapshot.from, to: snapshot.to }))
  } catch (cause) { problem.value = errorText(cause) }
  finally { busy.value = false }
}
</script>

<template>
  <section class="studio-frame studio-page">
    <header class="studio-section-title">
      <div><p class="studio-kicker">Проверка вне проекта</p><h1>Проверить выпуск</h1></div>
      <p>Загрузи ZIP или манифест JSON. Движок проверит содержимое и повторит расчёт по данным выпуска.</p>
    </header>
    <form class="studio-panel studio-form" @submit.prevent="check">
      <label class="drop" data-dropzone :data-hover="dragging" @dragover.prevent="dragging = true" @dragleave="dragging = false" @drop.prevent="drop">
        Пакет выпуска <span>Перетащи сюда ZIP или JSON до 32 МиБ</span>
        <input ref="input" type="file" :disabled="busy" accept=".zip,.json,application/zip,application/json" @change="choose(input?.files?.[0])"></label>
      <label v-if="!file">Или вставь манифест <textarea v-model="text" :disabled="busy" @input="result = undefined; portable = undefined; problem = ''" rows="8" spellcheck="false"></textarea></label>
      <div class="verify-tools"><button class="studio-button solid" :disabled="busy || (!file && !text.trim())">{{ busy ? 'Подожди…' : 'Проверить' }}</button>
        <button v-if="file" class="studio-button" type="button" :disabled="busy" @click="reset">Другой файл</button></div>
      <p v-if="problem" class="studio-error" role="alert">{{ problem }}</p>
      <div v-if="result" class="studio-result" :data-valid="result.valid" role="status">
        <strong>{{ result.valid ? 'Пакет прошёл проверку' : 'Найдены расхождения' }}</strong>
        <p v-if="result.from && result.to">{{ result.project }} · {{ result.from }} → {{ result.to }}</p>
        <ul v-if="result.errors.length"><li v-for="item in result.errors" :key="item">{{ item }}</li></ul>
        <button v-if="portable" class="studio-button" :disabled="busy" type="button" @click="copyProject">Открыть копию проекта</button>
      </div>
      <ArchiveIndex v-if="inspection" :data="inspection" />
    </form>
  </section>
</template>
<style scoped>
.drop { display: grid; gap: .55rem; padding: 1rem; border: 1px dashed var(--control-line); border-radius: var(--button-radius); cursor: pointer; }
.drop span { color: var(--muted); font-weight: 400; }
.drop[data-hover=true] { border-color: var(--green); background: var(--sage); }
.drop input, .studio-form > * { min-width: 0; overflow-wrap: anywhere; }
.studio-form { grid-template-columns: minmax(0,1fr); }
.verify-tools { display: flex; flex-wrap: wrap; gap: .6rem; }
</style>
