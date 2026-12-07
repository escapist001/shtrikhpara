<script setup lang="ts">
import { shallowRef, useTemplateRef } from 'vue'
import FixturePhoto from './FixturePhoto.vue'
import type { PhotoSources } from '../engine'

defineProps<{
  images: PhotoSources
  error: string
  before: string
  after: string
  resolved: boolean
}>()
const emit = defineEmits<{ confirm: []; undo: [] }>()
const sheet = useTemplateRef<HTMLDialogElement>('sheet')
const selected = shallowRef(false)

function open() {
  selected.value = false
  sheet.value?.showModal()
}
function close() {
  sheet.value?.close()
}
function confirm() {
  if (!selected.value) return
  emit('confirm')
}
function undo() {
  emit('undo')
  close()
}
defineExpose({ open, close })
</script>

<template>
  <dialog ref="sheet" class="photo-dialog" aria-labelledby="compare-title">
    <header class="compare-header">
      <div>
        <p class="mono">С. 06 / ФОТО 04-Б</p>
        <h2 id="compare-title">Сверьте высоту стоек</h2>
      </div>
      <button class="quiet dialog-close" autofocus type="button" @click="close">Закрыть</button>
    </header>
    <div class="comparison">
      <figure>
        <FixturePhoto :src="images.before" :height="20" />
        <figcaption>Прежний кадр <span class="mono">{{ before }}</span></figcaption>
      </figure>
      <figure :class="{ chosen: selected }">
        <FixturePhoto v-if="images.after" :src="images.after" :height="25" />
        <p v-else class="photo-unavailable" role="status">Новый кадр недоступен.</p>
        <figcaption>Новый кадр <span class="mono">{{ after }}</span></figcaption>
      </figure>
    </div>
    <p class="compare-note">Обе версии сняты в одном масштабе. Сверьте стойки с новой ведомостью и подтвердите кадр.</p>
    <p v-if="error" class="compare-error" role="alert">{{ error }}</p>
    <footer class="compare-actions">
      <button v-if="resolved" class="quiet" type="button" @click="undo">Отменить подтверждение</button>
      <button class="button" type="button" :aria-pressed="selected" :disabled="!images.after" @click="selected = !selected">
        {{ selected ? 'Кадр ' + after + ' выбран' : 'Выбрать кадр ' + after }}
      </button>
      <button class="button primary" :disabled="!selected" type="button" @click="confirm">Подтвердить сверку</button>
    </footer>
  </dialog>
</template>
