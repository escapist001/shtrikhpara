import { computed, onMounted, onUnmounted, shallowRef } from 'vue'
import type { Pair, Project } from './types'

export const href = (path: string) => '#' + path
export function open(path: string) { window.location.hash = path }

function currentPath() {
  const hash = window.location.hash.slice(1)
  return hash && !hash.startsWith('/') ? '/legacy' : hash || '/'
}

export function useRoute() {
  const location = shallowRef(currentPath())
  const sync = () => { location.value = currentPath() }
  onMounted(() => window.addEventListener('hashchange', sync))
  onUnmounted(() => window.removeEventListener('hashchange', sync))
  return computed(() => {
    const [path = '/', query = ''] = location.value.split('?')
    return { path, params: new URLSearchParams(query), segments: path.split('/').filter(Boolean) }
  })
}

export function relativePair(project: Project, params: URLSearchParams): Pair {
  const revisions = project.revisions
  const baseline = project.version === 0 && project.scene ? revisions[1] : revisions.at(-1)
  const to = revisions.find(({ id }) => id === params.get('to'))?.id ?? baseline?.id ?? ''
  const toIndex = revisions.findIndex(({ id }) => id === to)
  const from = revisions.slice(0, toIndex).find(({ id }) => id === params.get('from'))?.id ?? revisions[toIndex - 1]?.id ?? ''
  return { from, to }
}

export function projectPath(id: string, page = '', params?: Partial<Pair> & { part?: string; step?: string; issue?: string }) {
  const search = new URLSearchParams()
  for (const [key, value] of Object.entries(params ?? {})) {
    if (value) search.set(key, value)
  }
  return '/projects/' + encodeURIComponent(id) + (page ? '/' + page : '') + (search.size ? '?' + search : '')
}
