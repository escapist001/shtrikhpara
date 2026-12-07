<script setup lang="ts">
import { computed } from 'vue'
import type { Check, PhotoSources } from '../engine'
import FixturePhoto from './FixturePhoto.vue'

const props = defineProps<{ step: Check; photo: Check; images: PhotoSources; before: string; after: string }>()
const photoResolved = computed(() => props.photo.state === 'resolved')
const photoRevision = computed(() => photoResolved.value ? props.after : props.before)
const height = computed(() => photoResolved.value ? 25 : 20)
</script>

<template>
  <article class="sheet" aria-labelledby="instruction-title">
    <div class="folio mono"><span>Инструкция по сборке</span><span>С. {{ String(step.page).padStart(2, '0') }}</span></div>
    <div class="sheet-body">
      <div class="step-title">
        <span class="step-number mono" aria-hidden="true">04</span>
        <h3 id="instruction-title">Установите четыре стойки</h3>
      </div>
      <p class="instruction">Закрепите плату на стойках <code :class="{ 'needs-review': step.state === 'open' }">{{ step.currentPart }}</code>.</p>
      <figure class="technical-photo">
        <FixturePhoto :src="photoResolved && images.after ? images.after : images.before" :height="height">
          <span class="photo-marker mono" :class="{ 'needs-review': !photoResolved }">{{ photoRevision }}</span>
        </FixturePhoto>
        <figcaption class="photo-caption"><span><span class="mono">04-Б</span> Крепление платы</span><span class="mono">{{ photoRevision }}</span></figcaption>
      </figure>
    </div>
  </article>
</template>
