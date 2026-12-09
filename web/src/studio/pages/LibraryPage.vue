<script setup lang="ts">
import { defineAsyncComponent, shallowRef } from 'vue'
import { scenes, type SceneCard } from '../catalog'
import { href, projectPath } from '../routes'

defineProps<{ scene?: SceneCard; home?: boolean }>()
const StudioScene = defineAsyncComponent(() => import('../viewer/StudioScene.vue'))
const part = shallowRef('')
const revision = shallowRef<'before' | 'after'>('after')
</script>

<template>
  <section v-if="scene" class="studio-frame studio-page studio-object">
    <a class="studio-back" href="#/scenes">← Коллекция</a>
    <div class="studio-object-title">
      <div><p class="studio-kicker">{{ scene.type }}</p><h1>{{ scene.name }}</h1></div>
      <p>{{ scene.caption }}</p>
    </div>
    <StudioScene :scene="scene.id" :selected="part" :revision="revision"
                 @select="part = $event" @revision="revision = $event" />
    <div class="studio-object-bottom">
      <p>{{ scene.operation }}<span v-if="part"> · {{ part }}</span></p>
      <a class="studio-button solid" :href="href(projectPath(scene.id, 'reviews', { part }))">Проверить сборку <span aria-hidden="true">↗</span></a>
    </div>
  </section>
  <section v-else class="studio-frame studio-library" :class="{ 'studio-page': !home }">
    <header class="studio-section-title">
      <div>
        <p class="studio-kicker">Интерактивные примеры</p>
        <component :is="home ? 'h2' : 'h1'">Коллекция сборок</component>
      </div>
      <p>У каждого изделия своя задача. Выбери модель, взгляни внутрь и найди место, где нужно исправить инструкцию.</p>
    </header>
    <div class="studio-gallery">
      <a v-for="entry in scenes" :key="entry.id" :href="'#/scenes/' + entry.id"
         class="studio-art-card" :class="'art-' + entry.tone">
        <div class="studio-art-image"><img :src="entry.poster" alt="" loading="lazy" decoding="async"></div>
        <div class="studio-art-label">
          <div><p>{{ entry.type }}</p><h3>{{ entry.name }}</h3></div>
          <span aria-hidden="true">↗</span>
        </div>
        <p class="studio-art-task">{{ entry.question }}</p>
      </a>
    </div>
  </section>
</template>
