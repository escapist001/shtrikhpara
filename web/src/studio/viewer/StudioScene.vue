<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, shallowRef, useTemplateRef, watch } from 'vue'
import { cameraAt, clampTime, modelAt, resolveScene, sceneProfiles, type CameraPose, type Revision } from './timeline'
import type { StudioFrame, StudioMeasure, StudioViewer } from './renderer'

const props = withDefaults(defineProps<{
  scene: string
  selected?: string
  compact?: boolean
  rehearsal?: boolean
  expanded?: boolean
  revision?: Revision
  missing?: string[]
  spares?: boolean
  play?: boolean
  time?: number
  modelUrl?: string
  posterUrl?: string
}>(), { play: undefined, spares: undefined })
const emit = defineEmits<{
  select: [id: string]
  ready: []
  progress: [time: number]
  complete: []
  pause: []
  requestPlay: []
  revision: [value: Revision]
}>()

const sceneId = computed(() => resolveScene(props.scene))
const profile = computed(() => sceneProfiles[sceneId.value])
const revision = shallowRef<Revision>(props.revision ?? 'after')
const selection = shallowRef(props.selected)
const activeRevision = computed(() => props.revision ?? revision.value)
const selected = computed(() => props.selected ?? selection.value)
const isCustom = computed(() => Boolean(props.modelUrl))
const isControlled = computed(() => props.time !== undefined)
const localTime = shallowRef(0)
const time = computed(() => clampTime(props.time ?? localTime.value))
const localPlay = shallowRef(false)
const reducedMotion = shallowRef(false)
let motionPreference: MediaQueryList | undefined
const playing = computed(() => isControlled.value ? !!props.play : localPlay.value)
const cinematic = shallowRef(props.time !== undefined)
const spread = shallowRef(0)
const showSpares = shallowRef(false)
const availableIds = shallowRef<string[]>([])
const measure = shallowRef<StudioMeasure>()
const partPose = shallowRef(sceneId.value === 'skladen' ? 1 : 0)
const hideSurface = shallowRef(false)
const cut = shallowRef(0)
const dragging = shallowRef(false)
const status = shallowRef<'poster' | 'loading' | 'live' | 'fallback'>('poster')
const canvasVersion = shallowRef(0)
const canUseTextureDetail = shallowRef(false)
const textureDetail = shallowRef<'standard' | 'high' | 'loading' | 'error'>('standard')
const viewport = useTemplateRef('viewport')
const canvas = useTemplateRef('canvas')
const assetRoot = import.meta.env.BASE_URL
const url = computed(() => props.modelUrl ?? (sceneId.value === 'prosvet'
  ? `${assetRoot}demo/media/table.glb`
  : `${assetRoot}studio/${sceneId.value}/assembly.glb`))
const poster = computed(() => props.posterUrl ?? (isCustom.value ? undefined : sceneId.value === 'prosvet'
  ? `${assetRoot}demo/media/${activeRevision.value === 'before' ? 'r3' : 'r4'}.webp`
  : `${assetRoot}studio/${sceneId.value}/still.webp`))
const cinemaMissing = new Set(['slot-12'])
const missingParts = computed(() => {
  if (props.missing) return new Set(props.missing)
  return sceneId.value === 'perelist' && activeRevision.value === 'after' ? cinemaMissing : new Set<string>()
})
const label = computed(() => isCustom.value ? 'Модель проекта' : profile.value.label)
const poseAction = computed(() => {
  if (sceneId.value === 'skladen') return partPose.value > .5 ? 'Сложить раму' : 'Разложить раму'
  if (sceneId.value === 'oranzhereya') return hideSurface.value ? 'Показать кровлю' : profile.value.poseLabel
  if (spread.value > .01) return sceneId.value === 'perelist' ? 'Вернуть рамку' : 'Собрать детали'
  return profile.value.poseLabel
})
const activePose = computed(() => sceneId.value === 'skladen' ? partPose.value < .5 : sceneId.value === 'oranzhereya' ? hideSurface.value : spread.value > .01)
const showInspector = computed(() => !isControlled.value && (!props.compact || props.revision !== undefined))
const canCompare = computed(() => !isCustom.value || props.revision !== undefined)
const canSave = computed(() => !isCustom.value && (sceneId.value === 'diafragma' || sceneId.value === 'skladen'))
interface SavedView {
  camera: CameraPose
  partPose: number
  spread: number
  hideSurface: boolean
}
const savedView = shallowRef<SavedView>()
const occurrences = computed(() => isCustom.value ? availableIds.value.map((id) => ({ id, label: id })) : profile.value.occurrences)
const live = computed(() => status.value === 'live')
const displayedRevision = computed(() => cinematic.value && !isCustom.value ? modelAt(sceneId.value, time.value).revision >= .5 ? 'after' : 'before' : activeRevision.value)

let renderer: StudioViewer | undefined
let lifetime: AbortController | undefined
let gesture: { id: number; x: number; y: number; distance: number } | undefined
let animation = 0
let frameTime = 0
let mounted = false
let savedCamera: CameraPose | undefined

function currentFrame(): StudioFrame {
  const scene = sceneId.value
  const film = cinematic.value && !isCustom.value
  const pose = film ? modelAt(scene, time.value) : {
    revision: activeRevision.value === 'after' ? 1 : 0,
    spread: props.rehearsal ? Number(Boolean(props.expanded)) : spread.value,
    partMotion: scene === 'oranzhereya' || scene === 'perelist' ? 1 : partPose.value,
    section: hideSurface.value ? 1 : 0,
    spares: (props.spares ?? showSpares.value) ? 1 : 0,
  }
  return {
    pose,
    selected: selected.value || (film && scene === 'prosvet' ? 'stand' : undefined),
    missing: film && scene === 'perelist' ? cinemaMissing : missingParts.value,
    cut: film ? 0 : cut.value,
    measure: scene === 'prosvet' && (film ? time.value > .25 : selected.value === 'stand'),
    tourTime: film ? time.value : undefined,
  }
}

function initialCamera() {
  if (savedCamera) return savedCamera
  if (isCustom.value) return { azimuth: .53, elevation: .24, distance: 2.45, target: [0, 0, 0] } as const
  if (props.rehearsal && sceneId.value === 'diafragma') return { ...cameraAt(profile.value, .65), distance: 2.22 }
  return cinematic.value ? cameraAt(profile.value, time.value) : profile.value.overview
}

function update(smooth = false, followCamera = false) {
  renderer?.update(currentFrame(), smooth)
  if (followCamera && cinematic.value) renderer?.setCamera(initialCamera())
}

async function activate() {
  if (!mounted || status.value === 'loading' || status.value === 'live') return
  const request = new AbortController()
  lifetime?.abort()
  lifetime = request
  if (status.value === 'fallback') canvasVersion.value += 1
  status.value = 'loading'
  canUseTextureDetail.value = false
  textureDetail.value = 'standard'
  try {
    await nextTick()
    const { createStudioViewer } = await import('./renderer')
    if (!canvas.value || !viewport.value || request.signal.aborted) return
    const candidate = await createStudioViewer({
      canvas: canvas.value, viewport: viewport.value, sceneId: sceneId.value, url: url.value, custom: isCustom.value,
      signal: request.signal, readFrame: () => ({ frame: currentFrame(), camera: initialCamera() }),
      onMeasure: (next) => { measure.value = next },
    })
    if (request.signal.aborted) {
      candidate.dispose()
      return
    }
    renderer = candidate
    availableIds.value = candidate.occurrenceIds
    canUseTextureDetail.value = candidate.hasTextureDetail
    status.value = 'live'
    emit('ready')
    if (localPlay.value && !isControlled.value) queueVideo()
  } catch (error) {
    if (request.signal.aborted) return
    if (import.meta.env.DEV) console.warn('Studio model could not start', error)
    status.value = 'fallback'
    pause()
  }
}

function cancelVideo() {
  cancelAnimationFrame(animation)
  animation = 0
  frameTime = 0
}

function pause() {
  if (playing.value) emit('pause')
  localPlay.value = false
  cancelVideo()
}

function queueVideo() {
  if (!animation && mounted) animation = requestAnimationFrame(advanceVideo)
}

function advanceVideo(now: number) {
  animation = 0
  if (!localPlay.value || !live.value || isControlled.value || isCustom.value) return
  const elapsed = frameTime ? Math.min((now - frameTime) / 1000, .13) : 0
  frameTime = now
  localTime.value = clampTime(localTime.value + elapsed / profile.value.duration)
  if (localTime.value === 1) {
    localPlay.value = false
    frameTime = 0
    emit('complete')
  } else {
    queueVideo()
  }
}

function beginVideo() {
  cinematic.value = true
  savedCamera = undefined
  if (reducedMotion.value && !isControlled.value) {
    const next = profile.value.shots.find((key) => key.time > localTime.value)
    localTime.value = live.value ? (next?.time ?? 0) : 0
    update(false, true)
    void activate()
    return
  }
  if (isControlled.value) {
    emit('requestPlay')
  } else {
    if (localTime.value >= 1) localTime.value = 0
    localPlay.value = true
    update(false, true)
    if (live.value) queueVideo()
  }
  void activate()
}

function toggleVideo() {
  if (playing.value) pause()
  else beginVideo()
}

function editManually() {
  pause()
  cinematic.value = false
  savedCamera = undefined
}

function seek(event: Event) {
  const input = event.target as HTMLInputElement
  pause()
  cinematic.value = true
  savedCamera = undefined
  localTime.value = Number(input.value) / 1000
  update(false, true)
  void activate()
}

function chooseRevision(value: Revision) {
  editManually()
  revision.value = value
  emit('revision', value)
  update(true)
}

function togglePose() {
  editManually()
  if (sceneId.value === 'skladen') partPose.value = partPose.value > .5 ? 0 : 1
  else if (sceneId.value === 'oranzhereya') hideSurface.value = !hideSurface.value
  else spread.value = spread.value > .01 ? 0 : 1
  update(true)
}

function adjustPose(event: Event) {
  editManually()
  partPose.value = Number((event.target as HTMLInputElement).value) / 100
  update(false)
}

function adjustSpread(event: Event) {
  editManually()
  spread.value = Number((event.target as HTMLInputElement).value) / 100
  update(false)
}

function toggleSpares() {
  editManually()
  showSpares.value = !showSpares.value
  update(true)
}

function adjustSection(event: Event) {
  editManually()
  cut.value = Number((event.target as HTMLInputElement).value) / 100
  update(false)
}

function toggleHousing() {
  editManually()
  hideSurface.value = !hideSurface.value
  update(true)
}

function reset() {
  editManually()
  renderer?.returnToCamera(initialCamera())
  update(true)
}

function choose(id: string) {
  if (!id) return
  pause()
  selection.value = id
  emit('select', id)
  update()
}

function startDrag(event: PointerEvent) {
  if (!live.value || !event.isPrimary || event.button !== 0 || gesture) return
  pause()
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
  renderer?.rotate(dx * .009, dy * .009)
}

function cancelDrag() {
  gesture = undefined
  dragging.value = false
}

function finishDrag(event: PointerEvent) {
  if (!gesture || gesture.id !== event.pointerId) return
  const still = gesture.distance < 5
  cancelDrag()
  if (still && event.type === 'pointerup') {
    const id = renderer?.pick(event.clientX, event.clientY)
    if (id) choose(id)
  }
}

function keyOrbit(event: KeyboardEvent) {
  if (!renderer) return
  switch (event.key) {
    case 'ArrowLeft': renderer.rotate(-.16, 0); break
    case 'ArrowRight': renderer.rotate(.16, 0); break
    case 'ArrowUp': renderer.rotate(0, .13); break
    case 'ArrowDown': renderer.rotate(0, -.13); break
    case '+': case '=': renderer.zoom(.88); break
    case '-': renderer.zoom(1.13); break
    case 'Home': reset(); break
    default: return
  }
  pause()
  event.preventDefault()
}

function getView() {
  return renderer?.getCamera() ?? initialCamera()
}

function setView(camera: CameraPose) {
  editManually()
  savedCamera = camera
  renderer?.setCamera(camera)
  update()
}

function captureView() {
  if (!renderer) return undefined
  const pose = renderer.getPose()
  let position = pose.spread
  if (sceneId.value === 'skladen' || sceneId.value === 'diafragma') position = pose.partMotion
  if (sceneId.value === 'oranzhereya') position = cut.value
  return { camera: renderer.getCamera(), pose: position }
}

function applyView(camera: CameraPose, pose: number) {
  const position = clampTime(pose)
  if (sceneId.value === 'skladen' || sceneId.value === 'diafragma') partPose.value = position
  else if (sceneId.value === 'oranzhereya') cut.value = position
  else spread.value = position
  setView(camera)
  void activate()
}

function savedViewKey() {
  return 'shtrikhpara:studio-view:' + sceneId.value
}

function loadSavedView() {
  savedView.value = undefined
  if (!canSave.value) return
  try {
    const saved = JSON.parse(localStorage.getItem(savedViewKey()) ?? 'null') as SavedView | null
    if (!saved || typeof saved.hideSurface !== 'boolean' || !Array.isArray(saved.camera?.target) || saved.camera.target.length !== 3) return
    const { camera, partPose, spread } = saved
    if ([camera.azimuth, camera.elevation, camera.distance, ...camera.target, partPose, spread].every(Number.isFinite)
      && camera.distance >= .35 && camera.distance <= 6) savedView.value = saved
  } catch {
    // The viewer still allows saving a view for the current session.
  }
}

function saveView() {
  pause()
  const frame = currentFrame()
  savedView.value = {
    camera: getView(),
    partPose: frame.pose.partMotion,
    spread: frame.pose.spread,
    hideSurface: frame.pose.section >= .5,
  }
  try {
    localStorage.setItem(savedViewKey(), JSON.stringify(savedView.value))
  } catch {
    // Storage can be disabled. The in-memory view is still available.
  }
}

function restoreView() {
  if (!savedView.value) return
  partPose.value = savedView.value.partPose
  spread.value = savedView.value.spread
  hideSurface.value = savedView.value.hideSurface
  setView(savedView.value.camera)
}

async function toggleTextureDetail() {
  if (!renderer || textureDetail.value === 'loading') return
  const active = renderer
  const enable = textureDetail.value !== 'high'
  textureDetail.value = 'loading'
  try {
    await active.setTextureDetail(enable)
    if (renderer === active) textureDetail.value = enable ? 'high' : 'standard'
  } catch {
    if (renderer === active) textureDetail.value = 'error'
  }
}

function dispose(releaseContext = false) {
  cancelVideo()
  cancelDrag()
  lifetime?.abort()
  renderer?.dispose(releaseContext)
  renderer = undefined
}

function loseContext(event: Event) {
  event.preventDefault()
  if (!mounted || status.value !== 'live') return
  pause()
  dispose()
  status.value = 'fallback'
}

watch(time, (value) => {
  if (isControlled.value) {
    cinematic.value = true
    savedCamera = undefined
    if (value > 0 && status.value === 'poster') void activate()
  }
  if (cinematic.value) update(false, true)
  if (!isControlled.value) emit('progress', value)
})
watch(() => props.play, (next, prev) => {
  if (next && !prev) beginVideoFromParent()
  if (!next && prev) {
    localPlay.value = false
    cancelVideo()
  }
})
watch([activeRevision, selected, missingParts, () => props.spares, () => props.expanded], () => update(!cinematic.value))
watch([sceneId, url], ([nextScene], [previousScene]) => {
  const reopen = status.value === 'live' || status.value === 'loading' || !!props.play
  const lastCamera = nextScene === previousScene ? renderer?.getCamera() : undefined
  dispose()
  localPlay.value = false
  localTime.value = 0
  revision.value = props.revision ?? 'after'
  selection.value = props.selected
  spread.value = 0
  showSpares.value = false
  availableIds.value = []
  measure.value = undefined
  partPose.value = sceneId.value === 'skladen' ? 1 : 0
  hideSurface.value = false
  cut.value = 0
  loadSavedView()
  savedCamera = lastCamera
  cinematic.value = isControlled.value
  status.value = 'poster'
  if (props.play) beginVideoFromParent()
  else if (reopen) void activate()
})

function beginVideoFromParent() {
  if (isCustom.value) {
    void activate()
    return
  }
  if (!isControlled.value) {
    beginVideo()
    return
  }
  cinematic.value = true
  savedCamera = undefined
  update(false, true)
  void activate()
}

function syncMotionPreference() {
  reducedMotion.value = motionPreference?.matches ?? false
  if (reducedMotion.value) pause()
}

onMounted(() => {
  mounted = true
  loadSavedView()
  motionPreference = window.matchMedia('(prefers-reduced-motion: reduce)')
  reducedMotion.value = motionPreference.matches
  motionPreference.addEventListener('change', syncMotionPreference)
  if (props.rehearsal) void activate()
  else if (props.play) beginVideoFromParent()
  else if (isControlled.value && time.value > 0) void activate()
})
onUnmounted(() => {
  mounted = false
  motionPreference?.removeEventListener('change', syncMotionPreference)
  dispose(true)
})

defineExpose({ activate, pause, reset, getView, setView, captureView, applyView })
</script>

<template>
  <section class="studio-viewer" :class="{ 'studio-viewer--compact': compact }" :aria-label="`3D · ${label}`">
    <div ref="viewport" class="studio-viewer__viewport" :data-viewer="status" :style="{ '--studio-model-backdrop': profile.background }">
      <img
        v-if="poster && !live"
        class="studio-viewer__poster"
        :src="poster"
        :alt="`Стоп-кадр · ${label}`"
        draggable="false"
      >
      <canvas
        :key="canvasVersion"
        ref="canvas"
        class="studio-viewer__canvas"
        :class="{ 'studio-viewer__canvas--dragging': dragging }"
        :tabindex="live ? 0 : -1"
        :aria-hidden="!live"
        aria-label="Интерактивная модель. Стрелки поворачивают камеру, плюс и минус приближают и отдаляют, Home сбрасывает ракурс."
        aria-keyshortcuts="ArrowUp ArrowDown ArrowLeft ArrowRight + - Home"
        @pointerdown="startDrag"
        @pointermove="drag"
        @pointerup="finishDrag"
        @pointercancel="cancelDrag"
        @lostpointercapture="cancelDrag"
        @keydown="keyOrbit"
        @webglcontextlost="loseContext"
      />
      <div v-if="!live" class="studio-viewer__center">
        <p v-if="status === 'loading'" class="studio-viewer__status" role="status">Загружаем 3D-модель…</p>
        <template v-else-if="status === 'fallback'">
          <p class="studio-viewer__status" role="status">{{ poster ? '3D недоступно · стоп-кадр' : 'Не удалось открыть 3D-модель' }}</p>
          <button type="button" class="studio-viewer__launch" @click="activate">Повторить загрузку</button>
        </template>
        <button v-else type="button" class="studio-viewer__launch" @click="activate">Открыть 3D</button>
      </div>
      <div
        v-if="live && measure"
        class="studio-viewer__measure"
        :style="{ left: measure.left + '%', top: measure.top + '%', height: measure.height + '%' }"
      ><span>{{ measure.label }}</span></div>
    </div>

    <div v-if="!isControlled && !isCustom && !rehearsal" class="studio-viewer__transport" aria-label="Воспроизведение сцены">
      <button type="button" class="studio-viewer__button studio-viewer__play" @click="toggleVideo">{{ playing ? 'Пауза' : reducedMotion ? 'Следующий кадр' : 'Показ' }}</button>
      <input class="studio-viewer__time" type="range" min="0" max="1000" :value="time * 1000" aria-label="Время сцены" :aria-valuetext="`${Math.round(time * profile.duration)} секунд из ${profile.duration}`" @input="seek">
      <span class="studio-viewer__clock" aria-hidden="true">{{ String(Math.round(time * profile.duration)).padStart(2, '0') }} / {{ profile.duration }} с</span>
    </div>

    <div v-if="showInspector" class="studio-viewer__inspector">
      <div class="studio-viewer__tools" aria-label="Управление моделью">
        <div v-if="canCompare" class="studio-viewer__versions" role="group" aria-label="Редакция сборки">
          <button type="button" class="studio-viewer__button" :aria-pressed="displayedRevision === 'before'" @click="chooseRevision('before')">До</button>
          <button type="button" class="studio-viewer__button" :aria-pressed="displayedRevision === 'after'" @click="chooseRevision('after')">После</button>
        </div>
        <button v-if="!isCustom && !compact" type="button" class="studio-viewer__button" :aria-pressed="activePose" :disabled="!live" @click="togglePose">{{ poseAction }}</button>
        <button v-if="!isCustom && !compact && sceneId === 'diafragma'" type="button" class="studio-viewer__button" :aria-pressed="hideSurface" :disabled="!live" @click="toggleHousing">{{ hideSurface ? 'Показать корпус' : 'Скрыть корпус' }}</button>
        <button v-if="!isCustom && !compact && sceneId === 'perelist' && spares === undefined" type="button" class="studio-viewer__button" :aria-pressed="showSpares" :disabled="!live" @click="toggleSpares">{{ showSpares ? 'Скрыть запас' : 'Показать запас' }}</button>
        <button type="button" class="studio-viewer__button" :disabled="!live" @click="reset">Исходный ракурс</button>
        <button v-if="canSave && !compact" type="button" class="studio-viewer__button" :disabled="!live" @click="saveView">Сохранить ракурс</button>
        <button v-if="canUseTextureDetail && !compact" type="button" class="studio-viewer__button" :aria-pressed="textureDetail === 'high'" :disabled="!live || textureDetail === 'loading'" @click="toggleTextureDetail">{{ textureDetail === 'loading' ? 'Загрузка 4K…' : 'Текстуры 4K' }}</button>
        <button v-if="savedView && !compact" type="button" class="studio-viewer__button" @click="restoreView">К сохранённому ракурсу</button>
      </div>
      <p v-if="textureDetail === 'error'" class="studio-viewer__status" role="status">Текстуру 4K загрузить не удалось.</p>
      <div v-if="occurrences.length && !compact" class="studio-viewer__fields">
        <label v-if="!isCustom && (sceneId === 'skladen' || sceneId === 'diafragma')" class="studio-viewer__field">
          {{ sceneId === 'skladen' ? 'Положение рамы' : 'Диафрагма' }}
          <input type="range" min="0" max="100" :value="partPose * 100" :disabled="!live" @input="adjustPose">
        </label>
        <label v-if="!isCustom && sceneId === 'diafragma'" class="studio-viewer__field">
          Разнесение
          <input type="range" min="0" max="100" :value="spread * 100" :disabled="!live" @input="adjustSpread">
        </label>
        <label v-if="!isCustom && sceneId === 'oranzhereya'" class="studio-viewer__field">
          Сечение
          <input type="range" min="0" max="100" :value="cut * 100" :disabled="!live" @input="adjustSection">
        </label>
        <label class="studio-viewer__field">
          Узел модели
          <select class="studio-viewer__select" :value="selected ?? ''" @change="choose(($event.target as HTMLSelectElement).value)">
            <option value="" disabled>Выбрать узел</option>
            <option v-for="item in occurrences" :key="item.id" :value="item.id">{{ item.label }}</option>
          </select>
        </label>
      </div>
    </div>
  </section>
</template>

<style scoped>
.studio-viewer {
  display: grid;
  min-width: 0;
  border: 1px solid var(--studio-viewer-border, #55584e);
  color: var(--studio-viewer-ink, #eee9dc);
  background: var(--studio-viewer-surface, #252820);
  border-radius: var(--studio-viewer-radius, 5px);
  overflow: hidden;
}
.studio-viewer__viewport {
  position: relative;
  min-width: 0;
  isolation: isolate;
  aspect-ratio: var(--studio-stage-aspect, 16 / 9);
  background: radial-gradient(ellipse at 42% 45%, #ffffff23, transparent 71%), var(--studio-model-backdrop);
}
.studio-viewer__poster,
.studio-viewer__canvas {
  position: absolute;
  display: block;
  inset: 0;
  width: 100%;
  height: 100%;
}
.studio-viewer__poster { object-fit: cover; color: transparent; }
.studio-viewer__canvas { visibility: hidden; touch-action: pan-y pinch-zoom; cursor: grab; }
[data-viewer='live'] .studio-viewer__canvas { visibility: visible; }
.studio-viewer__canvas--dragging { cursor: grabbing; touch-action: none; }
.studio-viewer__canvas:focus-visible { outline: 2px solid #ffc475; outline-offset: -4px; }
.studio-viewer__center {
  position: absolute;
  display: grid;
  place-items: center;
  align-content: end;
  gap: .55rem;
  inset: 0;
  padding: clamp(.8rem, 3vw, 2rem);
  pointer-events: none;
}
.studio-viewer__status,
.studio-viewer__measure span {
  margin: 0;
  padding: .35rem .65rem;
  color: #f1ebdc;
  background: #23261f;
  font: .75rem / 1.4 'IBM Plex Mono', monospace;
}
.studio-viewer__measure {
  position: absolute;
  width: 10px;
  border: solid #f6cc92;
  border-width: 1px 0 1px 1px;
  pointer-events: none;
}
.studio-viewer__measure span {
  position: absolute;
  top: 50%;
  left: 10px;
  transform: translateY(-50%);
  width: max-content;
  padding: .2rem .4rem;
  color: #ffdda9;
}
.studio-viewer__launch,
.studio-viewer__button {
  min-height: 2.35rem;
  padding: .4rem .72rem;
  border: 1px solid #ffffff3d;
  border-radius: 3px;
  color: inherit;
  background: transparent;
  font: inherit;
  cursor: pointer;
}
.studio-viewer__launch {
  min-height: 2.65rem;
  padding-inline: 1.15rem;
  pointer-events: auto;
  background: #f0dfbd;
  color: #26241f;
  border-color: #f0dfbd;
  font-size: .87rem;
}
.studio-viewer__launch:hover { background: #f8edda; }
.studio-viewer__button:hover:not(:disabled) { background: #ffffff19; }
.studio-viewer__button[aria-pressed='true'] { background: #f0dfbd; color: #26241f; }
.studio-viewer__button[aria-pressed='true']:hover:not(:disabled) { background: #f8edda; }
.studio-viewer__button:disabled { opacity: .53; cursor: default; }
.studio-viewer__transport,
.studio-viewer__tools,
.studio-viewer__fields { display: flex; align-items: center; gap: .5rem; }
.studio-viewer__transport,
.studio-viewer__inspector { padding: .65rem; border-top: 1px solid #ffffff33; }
.studio-viewer__tools,
.studio-viewer__fields { flex-wrap: wrap; }
.studio-viewer__fields { margin-top: .55rem; gap: .55rem 1rem; }
.studio-viewer__versions { display: flex; gap: 1px; }
.studio-viewer__time { flex: 1; min-width: 0; }
.studio-viewer input[type='range'] { accent-color: #e7c791; }
.studio-viewer__clock { min-width: 5.2em; font: .75rem / 1.4 'IBM Plex Mono', monospace; text-align: right; }
.studio-viewer__play { min-width: 4.7rem; }
.studio-viewer__field { display: flex; align-items: center; gap: .5rem; font-size: .8rem; }
.studio-viewer__select { min-width: 8rem; padding: .28rem; color: inherit; background: var(--studio-viewer-surface, #252820); border: 1px solid #ffffff60; font: inherit; }
.studio-viewer--compact { border-radius: 0; }
.studio-viewer--compact .studio-viewer__viewport { aspect-ratio: var(--studio-stage-aspect, 16 / 9); }
@media (max-width: 550px) {
  .studio-viewer__viewport { aspect-ratio: var(--studio-stage-aspect, 4 / 3); }
}
</style>
