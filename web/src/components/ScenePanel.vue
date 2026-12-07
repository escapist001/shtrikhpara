<script setup lang="ts">
import { computed, shallowRef, useTemplateRef } from 'vue'
import TableViewer from './TableViewer.vue'
import type { PhotoSources } from '../engine'
import type { TablePart, TableView } from '../viewer/tableModel'

const props = defineProps<{ part: TablePart; revision: TableView['revision']; before: string; after: string; images: PhotoSources }>()
const emit = defineEmits<{ select: [part: TablePart]; revision: [value: TableView['revision']]; inspect: [] }>()
const exploded = shallowRef(false)
const viewer = useTemplateRef('viewer')
const delta = computed(() => {
  if (props.part === 'stand') return { before: 20, after: 25, unit: 'мм' }
  if (props.part === 'screws') return { before: 4, after: 6, unit: 'шт.' }
})

const parts: { id: TablePart; label: string }[] = [
  { id: 'stand', label: 'Стойки' },
  { id: 'screws', label: 'Крепёж' },
  { id: 'board', label: 'Плата' },
]
</script>

<template>
  <section class="scene-panel" aria-label="Интерактивная модель комплекта">
    <div data-tour="model">
      <div class="scene-tools">
        <div class="segmented" :data-revision="revision" role="group" aria-label="Версия модели">
          <button type="button" :aria-pressed="revision === 'before'" @click="emit('revision', 'before')">До <span class="mono">{{ before }}</span></button>
          <button type="button" :aria-pressed="revision === 'after'" @click="emit('revision', 'after')">После <span class="mono">{{ after }}</span></button>
        </div>
        <div class="scene-actions">
          <button type="button" :aria-pressed="exploded" :disabled="viewer?.state !== 'live'" class="scene-tool" @click="exploded = !exploded">{{ exploded ? 'Собрать' : 'Разнести детали' }}</button>
          <button type="button" :disabled="viewer?.state !== 'live'" class="scene-tool" @click="viewer?.reset()">Исходный ракурс</button>
        </div>
      </div>
      <div class="scene-stage">
        <TableViewer
          ref="viewer"
          :revision="revision"
          :part="part"
          :exploded="exploded"
          :still="revision === 'after' ? (images.after ?? images.before) : images.before"
          @select="emit('select', $event)"
        />
        <p v-if="delta" class="scene-delta mono">
          <span class="version-old">{{ delta.before }}</span><span> → </span>
          <span class="version-new">{{ delta.after }}</span><span>{{ delta.unit }}</span>
        </p>
        <span class="scene-id">Световой стол</span>
      </div>
    </div>
    <div class="scene-bottom">
      <div class="scene-parts" role="group" aria-label="Деталь модели">
        <button
          v-for="item in parts"
          :key="item.id"
          type="button"
          :aria-pressed="part === item.id"
          @click="emit('select', item.id)"
        >{{ item.label }}</button>
      </div>
      <p class="scene-caption" aria-live="polite">
        {{ part === 'stand'
          ? (revision === 'before' ? 'Стойки ST-20 · 20 мм' : 'Стойки ST-25 · 25 мм')
          : part === 'screws'
            ? (revision === 'before' ? 'Крепёж SCR-M3 · 4 шт.' : 'Крепёж SCR-M3 · 6 шт.')
            : 'Плата CTRL-01 · без изменений' }}
      </p>
      <button type="button" class="text-action" @click="emit('inspect')">К проверке детали</button>
    </div>
  </section>
</template>
