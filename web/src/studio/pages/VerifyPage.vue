<script setup lang="ts">
import { shallowRef } from 'vue'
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

function choose(event: Event) {
  file.value = (event.target as HTMLInputElement).files?.[0]
  result.value = undefined
  portable.value = undefined
  problem.value = ''
}

async function check() {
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
      <label>Пакет выпуска <input type="file" accept=".zip,.json,application/zip,application/json" @change="choose"></label>
      <label v-if="!file">Или вставь манифест <textarea v-model="text" rows="8" spellcheck="false"></textarea></label>
      <div><button class="studio-button solid" :disabled="busy || (!file && !text.trim())">Проверить</button></div>
      <p v-if="problem" class="studio-error" role="alert">{{ problem }}</p>
      <div v-if="result" class="studio-result" :data-valid="result.valid" role="status">
        <strong>{{ result.valid ? 'Пакет прошёл проверку' : 'Найдены расхождения' }}</strong>
        <p v-if="result.from && result.to">{{ result.project }} · {{ result.from }} → {{ result.to }}</p>
        <ul v-if="result.errors.length"><li v-for="item in result.errors" :key="item">{{ item }}</li></ul>
        <button v-if="portable" class="studio-button" :disabled="busy" type="button" @click="copyProject">Открыть копию проекта</button>
      </div>
    </form>
  </section>
</template>
