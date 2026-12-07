export type Decision = { reference: string; part: string; qty?: number; photo?: string; sha256?: string }

export type Check = {
  id: string
  page: number
  kind: 'step' | 'photo' | 'quantity'
  label: string
  previousPart: string
  currentPart: string
  targetPart?: string
  state: 'open' | 'resolved' | 'unchanged'
  reason?: string
  photo?: string
  previousQty?: number
  currentQty?: number
  targetQty?: number
}

export type BomRow = { part: string; beforeQty: number; afterQty: number; state: 'added' | 'removed' | 'quantity' | 'unchanged' }

export type Manifest = {
  project: string
  before: string
  after: string
  open: number
  changes: { from: string; to: string; beforeQty: number; afterQty: number }[]
  checks: Check[]
  bom: BomRow[]
}

type PhotoSet = { before: string; after: string; sha256: string }
export type PhotoSources = { before: string; after?: string }

type Project = {
  references: { id: string; kind: Check['kind']; photo?: PhotoSet }[]
}

export type Review = {
  photo: PhotoSet
  images: PhotoSources
  csv: { before: string; after: string }
  dispose(): void
  order: string[]
  evaluate(decisions: Decision[]): { manifest: Manifest; json: string }
}

type Runner = (
  files: Record<string, Uint8Array>, decisions: string,
) => { json?: string; error?: string }

declare global {
  interface Window {
    Go?: new () => {
      importObject: WebAssembly.Imports
      run(instance: WebAssembly.Instance): Promise<void>
    }
    revisionEvaluate?: Runner
  }
}

function publicAsset(path: string) {
  return new URL(import.meta.env.BASE_URL + path, document.baseURI).href
}

function demoAsset(path: string) {
  return publicAsset('demo/' + path)
}

async function fetchResource(url: string) {
  const response = await fetch(url)
  if (!response.ok) throw new Error(`HTTP ${response.status} for ${url}`)
  return response
}

async function bytes(url: string) {
  const response = await fetchResource(url)
  return new Uint8Array(await response.arrayBuffer())
}

function objectURL(data: Uint8Array, type: string) {
  return URL.createObjectURL(new Blob([data.slice().buffer], { type }))
}

async function imageSource(data: Uint8Array) {
  const src = objectURL(data, 'image/webp')
  try {
    const image = new Image()
    image.src = src
    await image.decode()
    return src
  } catch (error) {
    URL.revokeObjectURL(src)
    throw error
  }
}

async function startEngine() {
  if (window.revisionEvaluate) return window.revisionEvaluate
  if (!window.Go) {
    await new Promise<void>((resolve, reject) => {
      const script = document.createElement('script')
      script.src = publicAsset('engine/wasm_exec.js')
      script.onload = () => resolve()
      script.onerror = () => {
        script.remove()
        reject(new Error('Go runtime unavailable'))
      }
      document.head.append(script)
    })
  }
  if (!window.Go) throw new Error('Go runtime unavailable')
  const go = new window.Go()
  let binary = await (await fetchResource(publicAsset('engine/revision.wasm.gz'))).arrayBuffer()
  const header = new Uint8Array(binary)
  // Some static servers set Content-Encoding, so Fetch may have decoded the gzip already.
  if (header[0] === 0x1f && header[1] === 0x8b) {
    const stream = new Blob([binary]).stream().pipeThrough(new DecompressionStream('gzip'))
    binary = await new Response(stream).arrayBuffer()
  }
  const module = await WebAssembly.instantiate(binary, go.importObject)
  void go.run(module.instance).catch((error: unknown) => console.error('Go runtime:', error))
  if (!window.revisionEvaluate) throw new Error('Go reviewer failed to initialize')
  return window.revisionEvaluate
}

let engine: Promise<Runner> | undefined

function getEngine() {
  engine ??= startEngine().catch((error: unknown) => {
    engine = undefined
    throw error
  })
  return engine
}

export async function loadReview(): Promise<Review> {
  const metadata = await bytes(demoAsset('project.json'))
  const project = JSON.parse(new TextDecoder().decode(metadata)) as Project
  const photo = project.references.find((reference) => reference.kind === 'photo')?.photo
  if (!photo) throw new Error('The example is missing its photo mapping')
  const names = ['before.csv', 'after.csv', photo.before]
  const [files, nextPhoto, evaluate] = await Promise.all([
    Promise.all(names.map(async (name) => [name, await bytes(demoAsset(name))] as const)),
    bytes(demoAsset(photo.after)).catch(() => undefined),
    getEngine(),
  ])
  const bundle = Object.fromEntries([...files, ['project.json', metadata]])
  // Render the verified bytes themselves, even if the original URL later changes.
  const before = await imageSource(bundle[photo.before])
  const after = nextPhoto ? await imageSource(nextPhoto).catch(() => undefined) : undefined
  if (nextPhoto && after) bundle[photo.after] = nextPhoto
  const images = { before, after }
  const csv = {
    before: objectURL(bundle['before.csv'], 'text/csv'),
    after: objectURL(bundle['after.csv'], 'text/csv'),
  }
  function dispose() {
    URL.revokeObjectURL(before)
    if (after) URL.revokeObjectURL(after)
    URL.revokeObjectURL(csv.before)
    URL.revokeObjectURL(csv.after)
  }
  return {
    photo,
    images,
    csv,
    dispose,
    order: project.references.map((reference) => reference.id),
    evaluate(decisions) {
      const result = evaluate(bundle, JSON.stringify(decisions))
      if (result.json === undefined) throw new Error(result.error ?? 'Empty report')
      return { json: result.json, manifest: JSON.parse(result.json) as Manifest }
    },
  }
}
