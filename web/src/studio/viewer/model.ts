import { Box3, Group, LoadingManager, Mesh, MeshStandardMaterial, Texture, Vector3 } from 'three'
import type { BufferGeometry, Material, Object3D, Plane } from 'three'
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js'
import { loadTableModel, type TablePart } from '../../viewer/tableModel'
import { createTextureDetail } from './textureDetail'
import { phase, sceneProfiles, type ModelPose, type SceneId } from './timeline'

export interface StudioModel {
  scene: Object3D
  bounds: Box3
  pickables: Object3D[]
  occurrences: Map<Object3D, string>
  pose: (pose: ModelPose, missing: ReadonlySet<string>) => void
  focus: (id: string | undefined) => void
  clip: (plane: Plane | undefined) => void
  textureDetail?: ReturnType<typeof createTextureDetail>
  dispose: () => void
}

const tableParts = new Set<TablePart>(['stand', 'screws', 'board'])

function authoredName(node: Object3D) {
  // GLTFLoader converts spaces in Blender node names to underscores.
  return node.name.replaceAll('_', ' ')
}

async function tableModel(url: string, signal: AbortSignal): Promise<StudioModel> {
  const model = await loadTableModel(url, signal)
  return {
    scene: model.scene,
    bounds: new Box3().setFromObject(model.scene),
    occurrences: model.partsByMesh,
    pickables: model.pickables,
    pose: (pose) => model.pose(pose.revision, pose.spread),
    focus: (id) => model.focus(id && tableParts.has(id as TablePart) ? id as TablePart : 'stand'),
    clip: () => {},
    dispose: model.dispose,
  }
}

export async function loadStudioModel(sceneId: SceneId, url: string, custom: boolean, signal: AbortSignal): Promise<StudioModel> {
  if (sceneId === 'prosvet' && !custom) return tableModel(url, signal)

  const response = await fetch(url, { signal })
  if (!response.ok) throw new Error('Model load failed')
  const manager = new LoadingManager()
  // Uploaded GLBs must be self-contained. Embedded images are converted to blob URLs by GLTFLoader.
  if (custom) manager.setURLModifier((uri) => {
    if (/^(?:blob|data):/i.test(uri)) return uri
    throw new Error('External resources are unavailable in imported GLB files')
  })
  const asset = await new GLTFLoader(manager).parseAsync(await response.arrayBuffer(), '')
  const bounds = new Box3().setFromObject(asset.scene)
  const dimension = bounds.getSize(new Vector3())
  const scale = Math.max(dimension.x, dimension.y, dimension.z)
  const names = new Set(sceneProfiles[sceneId].occurrences.map(({ id }) => id))
  const byName = new Map<string, Object3D>()
  const occurrences = new Map<Object3D, string>()
  const geometries = new Set<BufferGeometry>()
  const materials = new Set<Material>()
  const textures = new Set<Texture>()
  const highlights = new Map<string, Map<MeshStandardMaterial, MeshStandardMaterial>>()
  const pickables: Object3D[] = []

  let textureDetail: ReturnType<typeof createTextureDetail>

  function dispose() {
    textureDetail?.disable()
    geometries.forEach((geometry) => geometry.dispose())
    materials.forEach((material) => material.dispose())
    textures.forEach((texture) => {
      if (typeof ImageBitmap !== 'undefined' && texture.source.data instanceof ImageBitmap) texture.source.data.close()
      texture.dispose()
    })
  }

  function registerMaterial(material: Material) {
    if (materials.has(material)) return
    materials.add(material)
    Object.values(material).forEach((value: unknown) => {
      if (value instanceof Texture) textures.add(value)
    })
  }

  function cloneMaterial(source: Material, id: string) {
    if (!(source instanceof MeshStandardMaterial)) return source
    let clones = highlights.get(id)
    if (!clones) {
      clones = new Map()
      highlights.set(id, clones)
    }
    let clone = clones.get(source)
    if (!clone) {
      clone = source.clone()
      clones.set(source, clone)
      registerMaterial(clone)
    }
    return clone
  }

  function occurrenceAt(mesh: Mesh) {
    let node: Object3D | null = mesh
    let nearestName: string | undefined
    while (node && node !== asset.scene) {
      const occurrence: unknown = node.userData.occurrenceId
      if (typeof occurrence === 'string' && occurrence && (custom || names.has(occurrence))) return occurrence
      if (!custom && names.has(node.name)) return node.name
      if (custom && !nearestName && node.name) nearestName = node.name
      node = node.parent
    }
    return nearestName
  }

  const pavilionFrames = new Map<Object3D, Group>()
  const pavilionTag = !custom && sceneId === 'oranzhereya' ? asset.scene.getObjectByName('Exterior_identification_plate') : undefined
  if (!custom && sceneId === 'oranzhereya') {
    for (let index = 1; index <= 4; index += 1) {
      const bay = asset.scene.getObjectByName('bay-0' + index)
      if (!bay) continue
      if (index === 1 && pavilionTag) bay.attach(pavilionTag)
      const frame = new Group()
      const movingParts = bay.children.filter((node) => !/^(?:Concrete cast footing|Galvanized upright bracket|Walkway cast panel)/.test(authoredName(node)))
      bay.add(frame)
      frame.add(...movingParts)
      pavilionFrames.set(bay, frame)
    }
  }

  asset.scene.traverse((object) => {
    if (object.name) byName.set(authoredName(object), object)
    if (!(object instanceof Mesh)) return
    object.castShadow = true
    object.receiveShadow = true
    geometries.add(object.geometry)
    const source: Material | Material[] = object.material
    const original = Array.isArray(source) ? source : [source]
    original.forEach(registerMaterial)
    const occurrence = occurrenceAt(object)
    if (!occurrence) return
    occurrences.set(object, occurrence)
    pickables.push(object)
    const selected = original.map((material) => cloneMaterial(material, occurrence))
    object.material = Array.isArray(source) ? selected : selected[0]
  })

  if (!geometries.size || !Number.isFinite(scale) || scale < 1e-8 || signal.aborted) {
    dispose()
    throw new Error('Empty or invalid 3D assembly')
  }

  // Every transform is sampled relative to the authored asset pose. Scrubbing never accumulates transforms.
  const moving = custom ? [] : [...byName.entries()].filter(([name]) =>
    /^(?:slot-|flap-|spare-|blade-|bay-|roof-|front-frame$|front-lens$|lens-group$|ring$|housing$|handlebar$|cargo-|end-panel$|Front brake housing$|Rear brake housing$)/.test(name),
  ).map(([name, object]) => ({
    name, object, position: object.position.clone(), rotation: object.rotation.clone(), size: object.scale.clone(),
    visible: object.visible, number: Number(name.slice(-2)),
  }))
  let focused: string | undefined

  function changeHighlight(id: string | undefined, active: boolean) {
    if (!id) return
    highlights.get(id)?.forEach((clone, original) => {
      clone.emissive.copy(original.emissive)
      clone.emissiveIntensity = original.emissiveIntensity
      if (active) {
        clone.emissive.setHex(sceneProfiles[sceneId].color)
        clone.emissiveIntensity = .30
      }
    })
  }

  function focus(id: string | undefined) {
    if (id === focused) return
    changeHighlight(focused, false)
    changeHighlight(id, true)
    focused = id
  }

  function pose(pose: ModelPose, missing: ReadonlySet<string>) {
    for (const { name, object, position, rotation, size, visible, number } of moving) {
      object.position.copy(position)
      object.rotation.copy(rotation)
      object.scale.copy(size)
      object.visible = visible
      if (sceneId === 'perelist') {
        if (name.startsWith('flap-')) {
          const slot = `slot-${name.slice(-2)}`
          object.visible = visible && !missing.has(slot)
          const start = (number - 1) * .052
          const flip = phase(pose.partMotion, start, start + .39)
          object.rotation.x += Math.sin(flip * Math.PI) * 1.65
        } else if (name.startsWith('spare-')) {
          object.visible = visible && pose.spares > .02
          object.position.z -= (1 - pose.spares) * scale * .11
          object.position.y -= (1 - pose.spares) * scale * .04
        } else if (name === 'front-frame') {
          object.position.z += scale * .18 * pose.spread
          object.position.y += scale * .19 * pose.spread
        }
      } else if (sceneId === 'diafragma') {
        if (name.startsWith('blade-')) {
          object.rotation.z += .62 * pose.partMotion
          object.position.z += scale * .12 * pose.spread
        } else if (name === 'front-lens') {
          object.position.z += scale * .58 * pose.spread
        } else if (name === 'lens-group') {
          object.position.z += scale * .37 * pose.spread
        } else if (name === 'ring') {
          object.position.z += scale * (.24 * pose.spread + .04 * (1 - pose.revision))
          object.scale.z *= (2 + pose.revision) / 3
        } else if (name === 'housing') {
          object.visible = visible && pose.section < .5
        }
      } else if (sceneId === 'skladen') {
        if (name === 'front-frame') object.rotation.y += 2.45 * (1 - phase(pose.partMotion, 0, .86))
        if (name === 'handlebar') object.rotation.z += 1.27 * (1 - phase(pose.partMotion, .31, 1))
        if (name === 'cargo-old') object.visible = visible && pose.revision < .5
        if (name === 'cargo-new') object.visible = visible && pose.revision >= .5
        if (name === 'Front brake housing' || name === 'Rear brake housing') object.visible = visible && pose.partMotion >= .995
      } else if (sceneId === 'oranzhereya') {
        if (name.startsWith('bay-')) {
          const start = (number - 1) * .17
          const rise = phase(pose.partMotion, start, start + .48) * (number === 4 ? pose.revision : 1)
          const frame = pavilionFrames.get(object)
          if (frame) {
            frame.visible = number === 1 || rise > .01
            frame.rotation.x = 1.37 * (1 - rise)
          }
          object.visible = visible && (number < 4 || pose.revision > .04)
          if (number === 1 && pavilionTag) pavilionTag.visible = rise > .95
        } else if (name.startsWith('roof-')) {
          object.visible = visible && pose.partMotion > .73 && pose.section < .5 && (number < 4 || pose.revision > .96)
        } else if (name === 'end-panel') {
          const rise = phase(pose.revision, .45, 1)
          object.visible = visible && rise > .02 && pose.partMotion > .70
          object.position.y *= rise
          object.scale.y *= rise
        }
      }
    }
  }

  function clip(plane: Plane | undefined) {
    const clippingPlanes = plane ? [plane] : null
    materials.forEach((material) => {
      material.clippingPlanes = clippingPlanes
      material.clipShadows = true
      material.needsUpdate = true
    })
  }

  if (!custom) textureDetail = createTextureDetail(sceneId, materials, signal)
  return { scene: asset.scene, bounds, pickables, occurrences, pose, focus, clip, textureDetail, dispose }
}
