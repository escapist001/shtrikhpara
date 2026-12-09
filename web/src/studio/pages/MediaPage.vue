<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { publicURL } from '../catalog'
import { errorText, fileBase64 } from '../files'
import type { Asset, Revision } from '../types'

const props = defineProps<{ before: Revision; revision: Revision; scene: string; locked: boolean; busy: boolean; assemblyLink: string; step?: string }>()
const emit = defineEmits<{ add: [asset: Asset] }>()
const key = shallowRef('')
const trouble = shallowRef('')
const position = shallowRef(50)
const compare = shallowRef(false)
const configuration = shallowRef('')
const all = computed(() => {
  const combined = [...(props.revision.assets ?? []), ...(props.before.assets ?? [])].filter(({ id }) => id !== 'assembly')
  return [...new Map(combined.map((asset) => [asset.id, asset])).values()]
})
const active = computed(() => key.value || props.revision.steps.find(({ id }) => id === props.step)?.asset || all.value[0]?.id)
const old = computed(() => {
  const previous = !key.value && props.before.steps.find(({ id }) => id === props.step)?.asset
  return props.before.assets?.find(({ id }) => id === (previous || active.value))
})
const fresh = computed(() => props.revision.assets?.find(({ id }) => id === active.value))
const canWipe = computed(() => Boolean(image(old.value, true) && image(fresh.value, false)
  && !(props.scene === 'prosvet' && props.revision.id === 'R5')))

function image(asset: Asset | undefined, previous: boolean) {
  if (!asset) return undefined
  if (props.scene === 'prosvet' && asset.id === 'seat' && !asset.name.match(/\.(webp|jpe?g|png)$/i)) {
    if ((previous ? props.before.id : props.revision.id) === 'R3') return publicURL('demo/media/r3.webp')
    return publicURL('demo/media/r4.webp')
  }
  if (asset.data?.startsWith('UklGR')) return 'data:image/webp;base64,' + asset.data
  if (asset.data?.startsWith('iVBOR')) return 'data:image/png;base64,' + asset.data
  if (asset.data?.startsWith('/9j/')) return 'data:image/jpeg;base64,' + asset.data
}

async function upload(event: Event) {
  trouble.value = ''
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  if (!file) return
  try {
    if (file.size > 2_000_000) throw new Error('Для одного снимка доступно до 2 МБ')
    if (!['image/png', 'image/jpeg', 'image/webp'].includes(file.type)) throw new Error('Поддерживаются PNG, JPEG и WebP')
    const decoded = await createImageBitmap(file)
    decoded.close()
    emit('add', { id: active.value && active.value !== '__new' ? active.value : crypto.randomUUID(), name: file.name, data: await fileBase64(file), configuration: configuration.value || undefined })
  } catch (cause) { trouble.value = errorText(cause) }
  finally { input.value = '' }
}
</script>

<template>
  <div class="studio-panel studio-form">
    <div class="studio-review-heading">
      <h2>Кадры инструкции</h2>
      <button v-if="canWipe" type="button" class="studio-button"
              :aria-pressed="compare" @click="compare = !compare">{{ compare ? 'Показать рядом' : 'Сравнить шторкой' }}</button>
    </div>
    <label v-if="all.length">Материал
      <select :value="active" @change="key = ($event.target as HTMLSelectElement).value">
        <option v-for="asset in all" :key="asset.id" :value="asset.id">{{ asset.name }}</option>
        <option value="__new">Новый материал</option>
      </select>
    </label>
    <div v-if="compare && canWipe" class="studio-photo-compare">
      <img :src="image(old, true)" :alt="'Кадр ' + before.id">
      <img :src="image(fresh, false)" :alt="'Кадр ' + revision.id" :style="{ clipPath: 'inset(0 0 0 ' + position + '%)' }">
      <input v-model.number="position" aria-label="Граница сравнения кадров" type="range" min="0" max="100">
    </div>
    <div v-else class="studio-columns">
      <figure v-for="column in [{ asset: old, previous: true, id: before.id }, { asset: fresh, previous: false, id: revision.id }]"
              :key="column.id" class="studio-media-item">
        <img v-if="image(column.asset, column.previous)" :src="image(column.asset, column.previous)" :alt="column.asset?.name">
        <a v-else-if="column.asset?.view" :href="assemblyLink + '&view=' + encodeURIComponent(column.asset.id) + '&viewRevision=' + encodeURIComponent(column.id)">Открыть ракурс «{{ column.asset.name }}» ↗</a>
        <div v-else class="studio-muted">{{ column.asset?.name || 'В этой версии снимок отсутствует' }}</div>
        <figcaption class="mono">{{ column.id }}<span v-if="column.asset?.configuration"> · {{ column.asset.configuration }}</span></figcaption>
      </figure>
    </div>
    <div v-if="!locked" class="studio-columns">
      <label>Комплектация кадра <input v-model="configuration" placeholder="Общая"></label>
      <label>{{ active && active !== '__new' ? 'Заменить кадр' : 'Добавить кадр' }} <input type="file" accept="image/png,image/jpeg,image/webp" :disabled="busy" @change="upload"></label>
    </div>
    <p v-if="trouble" class="studio-error" role="alert">{{ trouble }}</p>
  </div>
</template>
