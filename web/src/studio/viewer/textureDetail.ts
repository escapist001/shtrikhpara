import { MeshStandardMaterial, TextureSource, type Material, type Texture } from 'three'
import type { SceneId } from './timeline'

const detailMaps: Partial<Record<SceneId, { material: string; path: string }>> = {
  perelist: { material: 'Paper and carbon-pigment print', path: 'studio/perelist/paper-4k.jpg' },
  oranzhereya: { material: 'Laminated larch board', path: 'studio/oranzhereya/larch-4k.jpg' },
}

export function createTextureDetail(scene: SceneId, materials: ReadonlySet<Material>, lifetime: AbortSignal) {
  const detail = detailMaps[scene]
  if (!detail) return
  const detailUrl = `${import.meta.env.BASE_URL}${detail.path}`
  const standard = new Map<MeshStandardMaterial, Texture>()
  for (const material of materials) {
    if (material instanceof MeshStandardMaterial && material.name === detail.material && material.map) {
      standard.set(material, material.map)
    }
  }
  const original = standard.values().next().value
  if (!original) return

  let high: Texture | undefined
  let bitmap: ImageBitmap | undefined

  function disable() {
    if (!high) return
    standard.forEach((map, material) => { material.map = map })
    high.dispose()
    bitmap?.close()
    high = undefined
    bitmap = undefined
  }

  async function enable() {
    if (high || !original) return
    const response = await fetch(detailUrl, { signal: lifetime })
    if (!response.ok) throw new Error('4K color map could not be loaded')
    const image = await createImageBitmap(await response.blob(), { colorSpaceConversion: 'none', premultiplyAlpha: 'none' })
    if (lifetime.aborted || image.width !== 4096 || image.height !== 4096) {
      image.close()
      throw new Error('4K color map is unavailable')
    }
    // Keep the glTF sampler, UV channel and transform. Give the 4K map its own image source.
    const map = original.clone()
    map.source = new TextureSource(image)
    map.flipY = false
    map.anisotropy = 8
    map.needsUpdate = true
    standard.forEach((_, material) => { material.map = map })
    high = map
    bitmap = image
  }

  return { enable, disable }
}
