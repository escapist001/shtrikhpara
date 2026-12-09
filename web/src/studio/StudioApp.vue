<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, shallowRef, watch } from 'vue'
import { findScene, publicURL, scenes } from './catalog'
import { initialize, mode, workspace } from './gateway'
import { href, projectPath, useRoute } from './routes'
import { errorText } from './files'
import FilmPage from './pages/FilmPage.vue'
import LibraryPage from './pages/LibraryPage.vue'
import ProjectsPage from './pages/ProjectsPage.vue'
import ProjectPage from './pages/ProjectPage.vue'
import VerifyPage from './pages/VerifyPage.vue'

const Legacy = defineAsyncComponent(() => import('../App.vue'))
const route = useRoute()
const page = computed(() => route.value.segments[0] ?? '')
const projectId = computed(() => {
  try { return decodeURIComponent(route.value.segments[1] ?? '') } catch { return '' }
})
const project = computed(() => workspace.value.find(({ id }) => id === projectId.value))
const scene = computed(() => findScene(route.value.segments[1]))
const error = shallowRef('')
const target = shallowRef<HTMLElement>()
const navigation = [
  { path: '/scenes', name: 'Коллекция' },
  { path: '/projects', name: 'Проекты' },
  { path: '/inbox', name: 'Очередь' },
  { path: '/verify', name: 'Проверка пакета' },
]

watch(page, (value) => {
  if (value !== 'legacy') void initialize().catch((cause) => { error.value = errorText(cause) })
}, { immediate: true })

watch(() => route.value.path, async () => {
  await nextTick()
  if (page.value !== 'legacy') {
    window.scrollTo({ top: 0, behavior: 'instant' })
    target.value?.focus({ preventScroll: true })
  }
})
</script>

<template>
  <Legacy v-if="page === 'legacy'" />
  <div v-else class="studio-site">
    <header class="studio-header">
      <div class="studio-frame studio-nav">
        <a class="studio-brand" href="#/" aria-label="Штрихпара, главная">
          <img :src="publicURL('mark.svg')" width="34" height="34" alt="">
          <span>Штрихпара <small>2.0</small></span>
        </a>
        <nav aria-label="Разделы">
          <a v-for="item in navigation" :key="item.path" :href="href(item.path)"
             :aria-current="route.path.startsWith(item.path) ? 'page' : undefined">{{ item.name }}</a>
        </nav>
        <span class="studio-mode" v-if="mode !== 'loading'">
          <i></i>{{ mode === 'server' ? 'Go API' : 'Локальная студия' }}
        </span>
      </div>
    </header>

    <main ref="target" id="studio-main" tabindex="-1">
      <p v-if="error" class="studio-frame studio-error" role="alert">{{ error }}</p>

      <template v-if="!page">
        <section class="studio-hero">
          <picture class="studio-hero-art">
            <img :src="findScene('perelist')?.poster" alt="" fetchpriority="high">
          </picture>
          <div class="studio-frame studio-hero-body">
            <p class="studio-kicker"><span></span> Студия технических инструкций</p>
            <h1>Что изменилось<br>в сборке?</h1>
            <p>Сравни две ревизии в 3D, найди затронутые шаги и выпусти проверенную инструкцию.</p>
            <div class="studio-actions">
              <a class="studio-button light" href="#/showcase"><span aria-hidden="true">▷</span> Смотреть фильм</a>
              <a class="studio-button outline" :href="href(projectPath('perelist', 'reviews'))">Открыть сверку <span aria-hidden="true">↗</span></a>
            </div>
          </div>
          <div class="studio-frame studio-hero-foot">
            <span>Перелист <b>·</b> Перекидное табло</span><a href="#/scenes/perelist">Разобрать сборку ↗</a>
          </div>
        </section>
        <LibraryPage home />
        <section class="studio-frame studio-callout">
          <div><p class="studio-kicker">Своя сборка</p><h2>Проверь следующую редакцию</h2></div>
          <a class="studio-button solid" href="#/projects/new">Создать проект <span aria-hidden="true">↗</span></a>
        </section>
      </template>

      <FilmPage v-else-if="page === 'showcase'" />
      <LibraryPage v-else-if="page === 'scenes' && !route.segments[1]" />
      <LibraryPage v-else-if="page === 'scenes' && scene" :scene="scene" :key="scene.id" />
      <ProjectsPage v-else-if="page === 'projects' && (!projectId || projectId === 'new')"
                    :creating="projectId === 'new'" />
      <p v-else-if="page === 'projects' && mode === 'loading'" class="studio-frame studio-page" role="status">Открываем проект…</p>
      <ProjectPage v-else-if="page === 'projects' && project" :key="project.id"
                   :project="project" :page="route.segments[2] ?? ''"
                   :subpage="route.segments[3]" :params="route.params" />
      <ProjectsPage v-else-if="page === 'inbox'" inbox />
      <VerifyPage v-else-if="page === 'verify'" />
      <section v-else class="studio-frame studio-page">
        <h1>Страница не найдена</h1>
        <p>Открой <a href="#/projects">проекты</a> или выбери сборку из <a href="#/scenes">коллекции</a>.</p>
      </section>
    </main>

    <footer class="studio-footer">
      <div class="studio-frame">
        <span>Штрихпара · {{ scenes.length }} авторских сборок</span>
        <a href="#/legacy">Демо 1.0</a>
        <a href="https://github.com/escapist001/shtrikhpara" target="_blank" rel="noopener noreferrer">Исходный код ↗</a>
      </div>
    </footer>
  </div>
</template>
