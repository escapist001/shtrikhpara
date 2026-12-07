import {
  BufferGeometry,
  Material,
  Mesh,
  MeshStandardMaterial,
  OrthographicCamera,
  Vector3,
  type Object3D,
} from 'three'
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js'

export type TablePart = 'stand' | 'screws' | 'board'
export type TableRevision = 'before' | 'after'

export interface TableView {
  revision: TableRevision
  part: TablePart
  exploded: boolean
}

const motion = {
  base: { part: undefined, lift: 0 },
  stand: { part: 'stand', lift: .009 },
  board: { part: 'board', lift: .030 },
  screws: { part: 'screws', lift: .048 },
  baseScrews: { part: 'screws', lift: .013 },
} as const

type Mechanism = keyof typeof motion

function isMechanism(value: unknown): value is Mechanism {
  return typeof value === 'string' && Object.hasOwn(motion, value)
}

const highlight = {
  stand: { color: 0xe9a64a, intensity: .25 },
  screws: { color: 0xffc279, intensity: .24 },
  board: { color: 0x539871, intensity: .18 },
} as const

export async function loadTableModel(url: string, signal: AbortSignal) {
  const response = await fetch(url, { signal })
  if (!response.ok) throw new Error('The table geometry could not be loaded')
  const asset = await new GLTFLoader().parseAsync(await response.arrayBuffer(), '')
  const geometry = new Set<BufferGeometry>()
  const materials = new Set<Material>()
  const highlights = new Map<TablePart, Map<MeshStandardMaterial, MeshStandardMaterial>>()
  const partsByMesh = new Map<Object3D, TablePart>()
  const pieces: { object: Object3D; mechanism: Mechanism; y: number; scale: number }[] = []

  function materialForPart(material: Material, part: TablePart) {
    if (!(material instanceof MeshStandardMaterial)) return material
    let clones = highlights.get(part)
    if (!clones) {
      clones = new Map()
      highlights.set(part, clones)
    }
    const existing = clones.get(material)
    if (existing) return existing
    const clone = material.clone()
    materials.add(clone)
    clones.set(material, clone)
    return clone
  }

  asset.scene.traverse((object) => {
    const mechanism: unknown = object.userData.mechanism
    if (!isMechanism(mechanism)) return
    const { part } = motion[mechanism]
    pieces.push({ object, mechanism, y: object.position.y, scale: object.scale.y })
    object.traverse((node) => {
      if (!(node instanceof Mesh)) return
      node.castShadow = true
      node.receiveShadow = true
      geometry.add(node.geometry)
      const source: Material | Material[] = node.material
      const original = Array.isArray(source) ? source : [source]
      original.forEach((material) => materials.add(material))
      if (!part) return
      partsByMesh.set(node, part)
      const selected = original.map((material) => materialForPart(material, part))
      node.material = Array.isArray(source) ? selected : selected[0]
    })
  })

  function dispose() {
    geometry.forEach((item) => item.dispose())
    materials.forEach((item) => item.dispose())
  }

  const camera = asset.cameras[0]
  const targetHeight: unknown = camera?.userData.targetHeight
  const frameWidth: unknown = camera?.userData.frameWidth
  if (!(camera instanceof OrthographicCamera) || typeof targetHeight !== 'number' || typeof frameWidth !== 'number' || !pieces.length) {
    dispose()
    throw new Error('The table geometry is missing its authored camera or assembly')
  }
  const center = new Vector3(0, targetHeight, 0)
  const cameraPosition = camera.getWorldPosition(new Vector3())
  const pickables = [...partsByMesh.keys()]

  function focus(part: TablePart) {
    highlights.forEach((clones, group) => {
      clones.forEach((clone, original) => {
        clone.emissive.copy(original.emissive)
        clone.emissiveIntensity = original.emissiveIntensity
        if (group === part) {
          clone.emissive.setHex(highlight[group].color)
          clone.emissiveIntensity = highlight[group].intensity
        }
      })
    })
  }

  function pose(revision: number, exploded: number) {
    // The exported model is R3. A stand grows from its foot while the PCB and
    // everything fastened to it rise by the same five millimetres.
    const addedHeight = .005 * revision
    for (const { object, mechanism, y, scale } of pieces) {
      let rise = 0
      if (mechanism === 'stand') {
        object.scale.y = scale * (1 + addedHeight / .020)
        rise = addedHeight / 2
      } else if (mechanism === 'board' || mechanism === 'screws') {
        rise = addedHeight
      } else if (mechanism === 'baseScrews') {
        object.visible = revision > .01
        rise = -.005 * (1 - revision)
      }
      object.position.y = y + rise + motion[mechanism].lift * exploded
    }
  }

  return { scene: asset.scene, center, cameraPosition, frameWidth, pickables, partsByMesh, focus, pose, dispose }
}
