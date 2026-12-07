<script setup lang="ts">
import { onMounted, onUnmounted, shallowRef, useTemplateRef, watch } from 'vue'
import type { TablePart, TableView } from '../viewer/tableModel'
import type { TableViewerControl } from '../viewer/tableViewer'

const props = defineProps<TableView & { still?: string }>()
const emit = defineEmits<{ select: [part: TablePart] }>()
const viewport = useTemplateRef('viewport')
const canvas = useTemplateRef('canvas')
const state = shallowRef<'loading' | 'live' | 'still'>('loading')
const dragging = shallowRef(false)
const lifetime = new AbortController()
let viewer: TableViewerControl | undefined
let gesture: { id: number; x: number; y: number; distance: number } | undefined

async function load() {
  if (!canvas.value || !viewport.value) return
  const element = canvas.value
  const frame = viewport.value
  try {
    const { createTableViewer } = await import('../viewer/tableViewer')
    if (lifetime.signal.aborted) return
    const url = `${import.meta.env.BASE_URL}demo/media/table.glb`
    const candidate = await createTableViewer(element, frame, url, () => props, lifetime.signal)
    if (lifetime.signal.aborted) candidate.dispose()
    else {
      viewer = candidate
      state.value = 'live'
    }
  } catch {
    if (!lifetime.signal.aborted) state.value = 'still'
  }
}

function showStill() {
  lifetime.abort()
  viewer?.dispose()
  viewer = undefined
  state.value = 'still'
}

function reset() {
  viewer?.reset()
}

function startDrag(event: PointerEvent) {
  if (!viewer || gesture || event.button !== 0 || !event.isPrimary) return
  viewer.holdOrbit()
  gesture = { id: event.pointerId, x: event.clientX, y: event.clientY, distance: 0 }
  canvas.value?.setPointerCapture(event.pointerId)
}

function drag(event: PointerEvent) {
  if (!gesture || gesture.id !== event.pointerId) return
  const dx = event.clientX - gesture.x
  const dy = event.clientY - gesture.y
  gesture.x = event.clientX
  gesture.y = event.clientY
  gesture.distance += Math.hypot(dx, dy)
  if (gesture.distance < 5) return
  dragging.value = true
  viewer?.rotate(dx * .010, dy * .009)
}

function endDrag(event: PointerEvent) {
  if (!gesture || gesture.id !== event.pointerId) return
  const moved = gesture.distance >= 5
  cancelDrag()
  if (!moved && event.type === 'pointerup') {
    const part = viewer?.pick(event.clientX, event.clientY)
    if (part) emit('select', part)
  }
}

function cancelDrag() {
  gesture = undefined
  dragging.value = false
}

function orbitFromKeyboard(event: KeyboardEvent) {
  if (!viewer) return
  switch (event.key) {
    case 'ArrowLeft': viewer.rotate(-.16, 0); break
    case 'ArrowRight': viewer.rotate(.16, 0); break
    case 'ArrowUp': viewer.rotate(0, .13); break
    case 'ArrowDown': viewer.rotate(0, -.13); break
    case 'Home': reset(); break
    default: return
  }
  event.preventDefault()
}

watch(() => [props.revision, props.exploded, props.part], () => viewer?.update(props))
onMounted(load)
onUnmounted(() => {
  lifetime.abort()
  viewer?.dispose()
})

defineExpose({ reset, state })
</script>

<template>
  <div ref="viewport" class="table-viewer" :data-viewer="state">
    <img
      v-if="state !== 'live' && still"
      class="table-viewer__still"
      :src="still"
      width="1280"
      height="840"
      :alt="revision === 'before' ? 'Плата на стойках 20 мм. Ревизия R3' : 'Плата на стойках 25 мм. Ревизия R4'"
    >
    <canvas
      v-show="state !== 'still'"
      ref="canvas"
      class="table-viewer__canvas"
      :class="{ 'table-viewer__canvas--dragging': dragging }"
      :tabindex="state === 'live' ? 0 : -1"
      :aria-hidden="state !== 'live'"
      role="group"
      aria-label="3D-модель светового стола. Стрелки поворачивают модель, Home возвращает исходный ракурс."
      aria-keyshortcuts="ArrowUp ArrowDown ArrowLeft ArrowRight Home"
      @pointerdown="startDrag"
      @pointermove="drag"
      @pointerup="endDrag"
      @pointercancel="endDrag"
      @lostpointercapture="cancelDrag"
      @keydown="orbitFromKeyboard"
      @webglcontextlost="showStill"
    />
    <span v-if="state === 'still'" class="table-viewer__status" role="status">
      {{ still ? '3D недоступно · фотография' : 'Кадр этой версии недоступен' }}
    </span>
  </div>
</template>

<style scoped>
.table-viewer {
  position: relative;
  isolation: isolate;
  width: 100%;
  height: 100%;
  aspect-ratio: var(--viewer-aspect, 1280 / 840);
}

.table-viewer__still,
.table-viewer__canvas {
  position: absolute;
  inset: 0;
  display: block;
  width: 100%;
  height: 100%;
}

.table-viewer__still {
  object-fit: cover;
}

.table-viewer__canvas {
  visibility: hidden;
  cursor: grab;
  touch-action: pan-y pinch-zoom;
}

[data-viewer='live'] .table-viewer__canvas {
  visibility: visible;
}

.table-viewer__canvas--dragging {
  cursor: grabbing;
}

.table-viewer__canvas:focus-visible {
  outline: 2px solid var(--focus);
  outline-offset: -4px;
  box-shadow: inset 0 0 0 2px var(--paper);
}

.table-viewer__status {
  position: absolute;
  inset: auto auto .6rem .6rem;
  padding: .2rem .4rem;
  background: var(--paper);
  color: var(--ink);
  font-size: .73rem;
  pointer-events: none;
}
</style>
