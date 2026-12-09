<script setup lang="ts">
import { computed, defineAsyncComponent, onUnmounted, shallowRef, watch } from 'vue'
import { publicURL, scenes } from '../catalog'
import { href, projectPath } from '../routes'

const StudioScene = defineAsyncComponent(() => import('../viewer/StudioScene.vue'))
const starts = scenes.map((_, index) => scenes.slice(0, index).reduce((total, scene) => total + scene.seconds, 0))
const running = shallowRef(false)
const elapsed = shallowRef(0)
const part = shallowRef('')
const readyChapter = shallowRef('')
const duration = 40
const active = computed(() => starts.reduce((index, start, next) => start <= elapsed.value ? next : index, 0))
const scene = computed(() => scenes[active.value])
const time = computed(() => Math.min(1, (elapsed.value - starts[active.value]) / scene.value.seconds))
const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches
let frame = 0
let last = 0
let waiting = 0
let preload: HTMLLinkElement | undefined

watch(active, () => { waiting = 0; part.value = '' })
watch(readyChapter, () => {
  preload?.remove()
  const next = scenes[active.value + 1]
  if (!next) return
  preload = document.createElement('link')
  preload.rel = 'prefetch'
  preload.href = publicURL('studio/' + next.id + '/assembly.glb')
  document.head.append(preload)
})

function pause() {
  running.value = false
  cancelAnimationFrame(frame)
  last = 0
  waiting = 0
}

function tick(timestamp: number) {
  if (last && !document.hidden) {
    const delta = Math.min(.09, (timestamp - last) / 1000)
    if (readyChapter.value === scene.value.id || waiting > 2.5) {
      elapsed.value = Math.min(duration, elapsed.value + delta)
    } else waiting += delta
  }
  last = timestamp
  if (elapsed.value >= duration) pause()
  else if (running.value) frame = requestAnimationFrame(tick)
}

function start() {
  if (running.value) { pause(); return }
  if (elapsed.value >= duration) jump(0)
  if (reduce) { jump(starts[(active.value + 1) % scenes.length]); return }
  running.value = true
  frame = requestAnimationFrame(tick)
}

function jump(value: number) {
  part.value = ''
  waiting = 0
  elapsed.value = value
}

function select(value: string) {
  pause()
  part.value = value
}

onUnmounted(() => { pause(); preload?.remove() })
</script>

<template>
  <section class="studio-film-page">
    <div class="studio-frame studio-page">
      <a class="studio-back" href="#/scenes">← Коллекция</a>
      <header class="studio-section-title">
        <div><p class="studio-kicker">Интерактивный фильм · 0:40</p><h1>Один выпуск</h1></div>
        <p>Останови кадр, выбери деталь и открой задачу, которую показала сцена.</p>
      </header>
      <StudioScene :scene="scene.id" :selected="part" :play="running" :time="time" compact
                   @ready="readyChapter = scene.id" @pause="pause" @select="select" @request-play="start" />
      <div class="studio-transport">
        <button class="studio-button light" @click="start">{{ running ? 'Пауза' : reduce ? 'Следующий кадр' : elapsed ? 'Продолжить' : 'Начать фильм' }}</button>
        <input aria-label="Время фильма" type="range" min="0" :max="duration" step="0.05" :value="elapsed"
               @input="jump(Number(($event.target as HTMLInputElement).value))">
        <span class="mono">{{ Math.floor(elapsed) }} / {{ duration }} с</span>
        <a class="studio-button outline" :href="href(projectPath(scene.id, 'reviews', { part }))">Открыть «{{ scene.name }}» ↗</a>
      </div>
      <nav class="studio-chapters" aria-label="Главы фильма">
        <button v-for="(chapter, index) in scenes" :key="chapter.id" :aria-pressed="active === index"
                @click="jump(starts[index])">{{ chapter.name }}</button>
      </nav>
    </div>
  </section>
</template>
