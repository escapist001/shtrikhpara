<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, shallowRef, useTemplateRef, watch } from 'vue'

export type TourStep = { target: string; title: string; text: string }

const props = defineProps<{ step: TourStep; index: number; count: number; action?: string }>()
const emit = defineEmits<{ next: []; back: []; action: []; close: [completed: boolean] }>()
const layer = useTemplateRef<HTMLDialogElement>('layer')
const card = useTemplateRef<HTMLElement>('card')
const title = useTemplateRef<HTMLElement>('title')
const spot = shallowRef({ top: '0px', left: '0px', width: '0px', height: '0px' })

function locate() {
  const { target: key } = props.step
  const target = document.querySelector<HTMLElement>(`[data-tour="${key}"]`)
    ?? document.querySelector<HTMLElement>(`[data-tour="${key}-fallback"]`)
  if (!target || !card.value) return
  const gap = 7
  const available = card.value.getBoundingClientRect().top - 10
  let rect = target.getBoundingClientRect()
  if (rect.top < 18 || rect.bottom > available) {
    window.scrollBy({ top: rect.top - Math.max(12, Math.min(86, (available - rect.height) / 2)), behavior: 'instant' })
    rect = target.getBoundingClientRect()
  }
  const left = Math.max(4, rect.left - gap)
  const top = Math.max(4, rect.top - gap)
  spot.value = {
    top: top + 'px',
    left: left + 'px',
    width: Math.max(0, Math.min(window.innerWidth - 4, rect.right + gap) - left) + 'px',
    height: Math.max(0, Math.min(available, rect.bottom + gap) - top) + 'px',
  }
}

async function showStep() {
  await nextTick()
  if (!layer.value) return
  if (!layer.value.open) layer.value.showModal()
  locate()
  title.value?.focus({ preventScroll: true })
}

function finish(completed: boolean) {
  layer.value?.close()
  emit('close', completed)
}

onMounted(() => {
  void showStep()
  window.addEventListener('resize', locate)
})
onBeforeUnmount(() => window.removeEventListener('resize', locate))
watch(() => props.index, showStep)
</script>

<template>
  <Teleport to="body">
    <dialog ref="layer" class="guide" aria-labelledby="guide-title" aria-describedby="guide-description" @cancel.prevent="finish(false)">
      <div :key="index" class="guide-spot" :style="spot" aria-hidden="true"></div>
      <section ref="card" class="guide-card">
        <div class="guide-top">
          <p class="guide-progress">Шаг {{ index + 1 }} из {{ count }}</p>
          <div class="guide-bars" aria-hidden="true">
            <span v-for="stepNumber in count" :key="stepNumber" :data-shown="stepNumber <= index + 1"></span>
          </div>
        </div>
        <h2 id="guide-title" ref="title" tabindex="-1">{{ step.title }}</h2>
        <p id="guide-description">{{ step.text }}</p>
        <button v-if="action" class="button guide-demo" type="button" @click="emit('action')">{{ action }}</button>
        <div class="guide-actions">
          <button class="quiet" type="button" @click="finish(false)">Пропустить</button>
          <div class="guide-navigation">
            <button v-if="index" class="button" type="button" @click="emit('back')">Назад</button>
            <button v-if="index + 1 < count" class="button primary" type="button" @click="emit('next')">Дальше</button>
            <button v-else class="button primary" type="button" @click="finish(true)">Начать проверку</button>
          </div>
        </div>
      </section>
    </dialog>
  </Teleport>
</template>
