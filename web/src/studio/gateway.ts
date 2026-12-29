import { shallowRef } from 'vue'
import { publicURL } from './catalog'
import { examples, examplesWithEvidence } from './examples'
import type { Comparison, Manifest, Pair, Part, Project, Release, Verification } from './types'

const endpoint = (suffix: string) => '/api/studio' + suffix
const databaseName = 'shtrikhpara-studio'
type LocalRelease = { projectId: string; key: string; release: Release }

const pending = new Map<number, { resolve: (value: unknown) => void; reject: (reason: Error) => void }>()
let worker: Worker | undefined
let messageId = 0

function studioWorker() {
  if (worker) return worker
  worker = new Worker(publicURL('studio/engine-worker.js'))
  worker.onmessage = ({ data }) => {
    const job = pending.get(data.id)
    if (!job) return
    pending.delete(data.id)
    if (data.error) job.reject(new Error(data.error))
    else job.resolve(data.value)
  }
  worker.onerror = () => {
    for (const job of pending.values()) job.reject(new Error('Окно сверки не смогло запустить движок'))
    pending.clear()
    worker?.terminate()
    worker = undefined
  }
  return worker
}

function local<T>(operation: string, input: unknown, raw = false): Promise<T> {
  const running = studioWorker()
  const id = ++messageId
  return new Promise<T>((resolve, reject) => {
    pending.set(id, { resolve: (value) => resolve(value as T), reject })
    running.postMessage({ id, operation, input, raw })
  })
}

async function request<T>(path: string, method = 'GET', body?: unknown): Promise<T> {
  const response = await fetch(endpoint(path), {
    method,
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  const value = await response.json().catch(() => undefined)
  if (response.status === 409) throw new Error('Черновик сохранили в другой вкладке. Обнови страницу, чтобы открыть свежую версию.')
  if (!response.ok) throw new Error(value?.error || 'Сервер вернул ошибку ' + response.status)
  return value as T
}

let connection: Promise<IDBDatabase> | undefined
function database() {
  connection ??= new Promise((resolve, reject) => {
    const open = indexedDB.open(databaseName, 1)
    open.onupgradeneeded = () => {
      open.result.createObjectStore('projects', { keyPath: 'id' })
      open.result.createObjectStore('releases', { keyPath: 'release.id' })
    }
    open.onsuccess = () => resolve(open.result)
    open.onerror = () => reject(new Error('Локальное хранилище недоступно'))
  }).catch((cause) => {
    connection = undefined
    throw cause
  }) as Promise<IDBDatabase>
  return connection
}

async function readAll<T>(store: string): Promise<T[]> {
  const db = await database()
  return new Promise((resolve, reject) => {
    const req = db.transaction(store).objectStore(store).getAll()
    req.onsuccess = () => resolve(req.result)
    req.onerror = () => reject(req.error)
  })
}

async function saveLocal(project: Project, release?: LocalRelease) {
  const db = await database()
  return new Promise<void>((resolve, reject) => {
    const tx = db.transaction(release ? ['projects', 'releases'] : ['projects'], 'readwrite')
    const projects = tx.objectStore('projects')
    const read = projects.get(project.id)
    read.onsuccess = () => {
      if ((read.result?.version ?? 0) + 1 !== project.version) {
        tx.abort()
        reject(new Error('Черновик сохранили в другой вкладке. Обнови страницу, чтобы открыть свежую версию.'))
        return
      }
      const current: Project | undefined = read.result
      const sealed = new Set(current?.releases?.flatMap(({ revision, previous }) => [revision, previous]))
      const changed = current?.revisions.some((row) => sealed.has(row.id)
        && JSON.stringify(row) !== JSON.stringify(project.revisions.find(({ id }) => id === row.id)))
      if (changed) {
        tx.abort()
        reject(new Error('Ревизия входит в выпуск. Создай новый черновик, чтобы изменить её.'))
        return
      }
      projects.put(project)
      if (release) tx.objectStore('releases').put(release)
    }
    tx.oncomplete = () => resolve()
    tx.onabort = tx.onerror = () => reject(tx.error ?? new Error('Не удалось сохранить черновик'))
  })
}

export const mode = shallowRef<'loading' | 'server' | 'local'>('loading')
export const workspace = shallowRef<Project[]>(examples)
let initialization: Promise<void> | undefined

export function initialize() {
  initialization ??= (async () => {
    const seeds = examplesWithEvidence()
    let remote = false
    try {
      const probe = await fetch(endpoint('/health'), { signal: AbortSignal.timeout(1500) })
      remote = probe.ok && probe.headers.get('Content-Type')?.includes('application/json') === true
    } catch { /* Публичная сборка работает с Go WASM и IndexedDB. */ }
    if (remote) {
      const rows = await request<Project[]>('/projects')
      workspace.value = [...(rows ?? []), ...(await seeds).filter(({ id }) => !rows?.some((row) => row.id === id))]
      mode.value = 'server'
      return
    }
    const rows = await readAll<Project>('projects')
    workspace.value = [...rows, ...(await seeds).filter(({ id }) => !rows.some((row) => row.id === id))]
    mode.value = 'local'
  })().catch((cause) => {
    initialization = undefined
    mode.value = 'local'
    throw cause
  })
  return initialization
}

function updateList(value: Project) {
  workspace.value = [value, ...workspace.value.filter((row) => row.id !== value.id)]
}

export async function save(project: Project) {
  await initialize()
  const value = mode.value === 'server'
    ? await request<Project>('/projects/' + encodeURIComponent(project.id), 'PUT', project)
    : { ...project, version: project.version + 1 }
  if (mode.value === 'local') await saveLocal(value)
  updateList(value)
  return value
}

function execute<T>(operation: string, input: unknown): Promise<T> {
  return mode.value === 'server' ? request<T>('/' + operation, 'POST', input) : local<T>(operation, input)
}

export async function compare(project: Project, pair: Pair) {
  await initialize()
  return execute<Comparison>('compare', { project: workspace.value.find(({ id }) => id === project.id) ?? project, ...pair })
}
export function parseCSV(text: string, columns?: { sku: string; name: string; quantity: string }, delimiter?: string) {
  return execute<Part[]>('csv', { text, columns, delimiter })
}
export function verify(manifest: unknown) { return execute<Verification>('verify', manifest) }
export function makeManifest(project: Project, pair: Pair) { return local<Manifest>('release', { project, ...pair }) }

export async function publish(project: Project, pair: Pair) {
  await initialize()
  if (mode.value === 'server') {
    const saved = project.version ? project : await save(project)
    const endpoint = '/projects/' + encodeURIComponent(saved.id)
    const release = await request<Release>(endpoint + '/releases', 'POST', {
      ...pair, version: saved.version, idempotencyKey: saved.id + ':' + pair.from + ':' + pair.to,
    })
    updateList(await request<Project>(endpoint))
    return release
  }
  const key = project.id + ':' + pair.from + ':' + pair.to
  const prior = (await readAll<LocalRelease>('releases')).find((row) => row.key === key)
  if (prior) return prior.release
  const manifest = await makeManifest(project, pair)
  const release: Release = { id: crypto.randomUUID(), revision: pair.to, previous: pair.from, manifest }
  const updated = { ...project, releases: [...(project.releases ?? []), releaseSummary(release)], version: project.version + 1 }
  await saveLocal(updated, { projectId: project.id, key, release })
  updateList(updated)
  return release
}

function releaseSummary({ id, revision, previous }: Release) { return { id, revision, previous } }

export async function getRelease(projectId: string, id: string) {
  await initialize()
  if (mode.value === 'server') return request<Release>('/projects/' + encodeURIComponent(projectId) + '/releases/' + encodeURIComponent(id))
  const found = (await readAll<LocalRelease>('releases')).find((row) => row.projectId === projectId && row.release.id === id)
  if (!found) throw new Error('Этот выпуск не найден')
  return found.release
}

export async function canonicalManifest(projectId: string, release: Release) {
  if (mode.value === 'server') {
    const url = '/projects/' + encodeURIComponent(projectId) + '/releases/' + encodeURIComponent(release.id) + '/manifest'
    const response = await fetch(endpoint(url))
    if (!response.ok) throw new Error('Манифест выпуска недоступен')
    return response.text()
  }
  return local<string>('release', release.manifest.snapshot, true)
}

export async function restore(project: Project, release: Release, revision: string) {
  if (mode.value === 'server') {
    const url = '/projects/' + encodeURIComponent(project.id) + '/releases/' + encodeURIComponent(release.id) + '/restore'
    const updated = await request<Project>(url, 'POST', { version: project.version, revision })
    updateList(updated)
    return updated
  }
  const source = project.revisions.find(({ id }) => id === release.revision)
  if (!source) throw new Error('В выпуске нет исходной ревизии')
  return save({ ...project, revisions: [...project.revisions, { ...structuredClone(source), id: revision }] })
}

export function bundle(manifest: Manifest) { return local<{ data: string }>('bundle', manifest) }
export interface BundleInspection {
  validation: Verification
  snapshot?: { project: Project } & Pair
  files: { path: string; bytes: number; compressedBytes: number }[]
  totalBytes: number
  compressedBytes: number
}
export function verifyBundle(data: string) {
  return execute<BundleInspection>('verify-bundle', { data })
}
