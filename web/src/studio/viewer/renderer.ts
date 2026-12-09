import {
  ACESFilmicToneMapping, Box3, BufferGeometry, DirectionalLight, HemisphereLight, Line, LineDashedMaterial, MathUtils, Mesh, PCFShadowMap, PerspectiveCamera,
  Plane, PlaneGeometry, PMREMGenerator, Raycaster, Scene, ShadowMaterial, Spherical, Vector2, Vector3, WebGLRenderer,
} from 'three'
import { RoomEnvironment } from 'three/addons/environments/RoomEnvironment.js'
import { loadStudioModel } from './model'
import type { Object3D } from 'three'
import { phase, type CameraPose, type ModelPose, type SceneId } from './timeline'

export interface StudioFrame {
  pose: ModelPose
  selected?: string
  missing: ReadonlySet<string>
  cut: number
  measure: boolean
  tourTime?: number
}

export interface StudioMeasure {
  left: number
  top: number
  height: number
  label: string
}

export type StudioViewer = Awaited<ReturnType<typeof createStudioViewer>>

export async function createStudioViewer({ canvas, viewport, sceneId, url, custom, signal, readFrame, onMeasure }: {
  canvas: HTMLCanvasElement
  viewport: HTMLElement
  sceneId: SceneId
  url: string
  custom: boolean
  signal: AbortSignal
  readFrame: () => { frame: StudioFrame; camera: CameraPose }
  onMeasure: (measure: StudioMeasure | undefined) => void
}) {
  const context = canvas.getContext('webgl2', { alpha: true, antialias: true, powerPreference: 'high-performance' })
  if (!context) throw new Error('WebGL 2 unavailable')
  const model = await loadStudioModel(sceneId, url, custom, signal)
  if (signal.aborted) {
    model.dispose()
    throw signal.reason
  }
  let renderer: WebGLRenderer
  try {
    renderer = new WebGLRenderer({ canvas, context, alpha: true, antialias: true })
  } catch (error) {
    model.dispose()
    throw error
  }
  renderer.toneMapping = ACESFilmicToneMapping
  const exposure = sceneId === 'diafragma' && !custom ? 1.18 : 1.07
  renderer.toneMappingExposure = exposure
  renderer.shadowMap.enabled = true
  renderer.shadowMap.autoUpdate = false
  renderer.shadowMap.needsUpdate = true
  renderer.shadowMap.type = PCFShadowMap
  renderer.localClippingEnabled = true

  const gpuInfo = context.getExtension('WEBGL_debug_renderer_info')
  const gpuName = gpuInfo ? String(context.getParameter(gpuInfo.UNMASKED_RENDERER_WEBGL)) : ''
  const lowPower = (navigator.hardwareConcurrency || 8) <= 4 || /SwiftShader|llvmpipe/i.test(gpuName)
  let maxPixelRatio = lowPower ? 1 : 1.75
  const scene = new Scene()
  let environment: ReturnType<PMREMGenerator['fromScene']>
  const room = new RoomEnvironment()
  const pmrem = new PMREMGenerator(renderer)
  try {
    environment = pmrem.fromScene(room, .055)
  } catch (error) {
    model.dispose()
    renderer.dispose()
    throw error
  } finally {
    room.dispose()
    pmrem.dispose()
  }
  scene.environment = environment.texture
  scene.environmentIntensity = sceneId === 'diafragma' && !custom ? 1.16 : .96
  scene.environmentRotation.y = -.52

  const center = model.bounds.getCenter(new Vector3())
  const size = model.bounds.getSize(new Vector3())
  const dimension = Math.max(size.x, size.y, size.z)
  const key = new DirectionalLight(0xffe6c6, 2.45)
  key.position.set(-1.6, 2.6, 1.85).multiplyScalar(dimension).add(center)
  key.target.position.copy(center)
  key.castShadow = true
  key.shadow.mapSize.setScalar(lowPower ? 512 : 1536)
  key.shadow.normalBias = .0022 * dimension
  key.shadow.bias = -.00012
  key.shadow.radius = 4.2
  Object.assign(key.shadow.camera, {
    left: -1.05 * dimension, right: 1.05 * dimension,
    top: 1.05 * dimension, bottom: -1.05 * dimension,
    near: .10 * dimension, far: 7 * dimension,
  })
  key.shadow.camera.updateProjectionMatrix()
  const rim = new DirectionalLight(0xb9dbff, sceneId === 'diafragma' ? 3.5 : 2.04)
  rim.position.set(1.38, 1.36, -1.14).multiplyScalar(dimension).add(center)
  rim.target.position.copy(center)
  const fill = new HemisphereLight(0xdbeeff, 0x423221, .45)
  const shadow = new Mesh(new PlaneGeometry(dimension * 24, dimension * 24), new ShadowMaterial({ opacity: .19 }))
  shadow.rotation.x = -Math.PI / 2
  shadow.position.set(center.x, model.bounds.min.y - .012 * dimension, center.z)
  shadow.receiveShadow = true
  scene.add(key, key.target, rim, rim.target, fill, shadow, model.scene)

  const previousBay = sceneId === 'oranzhereya' && !custom ? model.scene.getObjectByName('bay-03') : undefined
  const extent = previousBay ? new Box3().setFromObject(previousBay) : undefined
  const oldFootprint = extent ? new Line(
    new BufferGeometry().setFromPoints([
      new Vector3(extent.min.x, .013 * dimension, extent.min.z),
      new Vector3(extent.max.x, .013 * dimension, extent.min.z),
      new Vector3(extent.max.x, extent.max.y, extent.min.z),
    ]),
    new LineDashedMaterial({ color: 0xffd69a, dashSize: .025 * dimension, gapSize: .013 * dimension, opacity: .8, transparent: true, depthTest: false }),
  ) : undefined
  if (oldFootprint) {
    oldFootprint.computeLineDistances()
    oldFootprint.renderOrder = 8
    scene.add(oldFootprint)
  }
  const camera = new PerspectiveCamera(35, 1, dimension * .008, dimension * 60)
  const initial = readFrame()
  const target = new Vector3()
  const spherical = new Spherical()
  const raycaster = new Raycaster()
  const pointer = new Vector2()
  const clipPlane = new Plane(new Vector3(1, 0, 0), 0)
  const stands: Object3D[] = []
  if (sceneId === 'prosvet' && !custom) model.scene.traverse((node) => {
    if (node.userData.mechanism === 'stand') stands.push(node)
  })
  const standBounds = new Box3()
  const standTop = new Vector3()
  const standBottom = new Vector3()
  const projectedCenter = new Vector3()
  const paintParams = Object.keys(initial.frame.pose) as (keyof ModelPose)[]
  const pose = { ...initial.frame.pose }
  const reduced = window.matchMedia('(prefers-reduced-motion: reduce)')
  let view = initial.frame
  let cameraPose = initial.camera
  let cameraTarget: CameraPose | undefined
  let width = 0
  let height = 0
  let pixelRatio = 0
  let raf = 0
  let previousFrame = 0
  let slowFrames = 0
  let clipping = false
  let disposed = false
  const resizeObserver = new ResizeObserver(invalidate)

  function measureStand() {
    let measurement: StudioMeasure | undefined
    let depth = Infinity
    if (!view.measure) {
      onMeasure(undefined)
      return
    }
    for (const stand of stands) {
      standBounds.setFromObject(stand)
      standBounds.getCenter(projectedCenter)
      const distance = projectedCenter.distanceToSquared(camera.position)
      if (distance > depth) continue
      standTop.set(standBounds.max.x, standBounds.max.y, standBounds.max.z).project(camera)
      standBottom.set(standBounds.max.x, standBounds.min.y, standBounds.max.z).project(camera)
      const top = 50 * (1 - standTop.y)
      const bottom = 50 * (1 - standBottom.y)
      const left = 50 * (1 + Math.max(standTop.x, standBottom.x)) + 1.8
      if (top < 5 || bottom > 95 || left > 85 || left < 6 || bottom - top < 2.5) continue
      const label = pose.revision < .02 ? '20 мм' : pose.revision > .98 ? '25 мм' : '20 → 25 мм'
      measurement = { left, top, height: bottom - top, label }
      depth = distance
    }
    onMeasure(measurement)
  }

  function draw(now: number) {
    raf = 0
    if (disposed || signal.aborted) return
    const nextWidth = viewport.clientWidth
    const nextHeight = viewport.clientHeight
    if (!nextWidth || !nextHeight) return
    const nextRatio = Math.min(window.devicePixelRatio || 1, maxPixelRatio, Math.sqrt(2_050_000 / (nextWidth * nextHeight)))
    if (nextWidth !== width || nextHeight !== height || nextRatio !== pixelRatio) {
      width = nextWidth
      height = nextHeight
      pixelRatio = nextRatio
      renderer.setPixelRatio(pixelRatio)
      renderer.setSize(width, height, false)
    }
    const elapsed = previousFrame ? (now - previousFrame) / 1000 : 1 / 60
    previousFrame = now
    let moving = false
    for (const name of paintParams) {
      const next = view.pose[name]
      const previous = pose[name]
      if (reduced.matches || Math.abs(next - previous) < .001) {
        pose[name] = next
      } else {
        pose[name] = MathUtils.damp(previous, next, 10.5, Math.min(.13, elapsed))
        moving = true
      }
      if (pose[name] !== previous) renderer.shadowMap.needsUpdate = true
    }
    model.pose(pose, view.missing)
    model.focus(view.selected)
    if (oldFootprint) oldFootprint.visible = view.tourTime !== undefined && view.tourTime > .83
    if (view.tourTime !== undefined) {
      const reveal = phase(view.tourTime, 0, .35)
      renderer.toneMappingExposure = exposure * (.57 + .43 * reveal)
      if (sceneId === 'oranzhereya') {
        key.color.setRGB(1, .77 + .17 * reveal, .56 + .34 * reveal)
        rim.intensity = 1.1 + 1.6 * reveal
      }
    } else {
      renderer.toneMappingExposure = exposure
      if (sceneId === 'oranzhereya') {
        key.color.setHex(0xffe6c6)
        rim.intensity = 2.04
      }
    }
    const shouldClip = view.cut > .002
    if (shouldClip !== clipping) {
      clipping = shouldClip
      model.clip(clipping ? clipPlane : undefined)
    }
    clipPlane.constant = -(model.bounds.min.x + size.x * view.cut)

    if (cameraTarget) {
      const destination = cameraTarget
      const mix = reduced.matches ? 1 : 1 - Math.exp(-12 * Math.min(.13, elapsed))
      const azimuth = MathUtils.lerp(cameraPose.azimuth, destination.azimuth, mix)
      const elevation = MathUtils.lerp(cameraPose.elevation, destination.elevation, mix)
      const distance = MathUtils.lerp(cameraPose.distance, destination.distance, mix)
      const target = [
        MathUtils.lerp(cameraPose.target[0], destination.target[0], mix),
        MathUtils.lerp(cameraPose.target[1], destination.target[1], mix),
        MathUtils.lerp(cameraPose.target[2], destination.target[2], mix),
      ] as const
      const orbitDelta = Math.abs(azimuth - destination.azimuth) + Math.abs(elevation - destination.elevation)
      const targetDelta = target.reduce((sum, value, index) => sum + Math.abs(value - destination.target[index]), 0)
      if (mix === 1 || orbitDelta + Math.abs(distance - destination.distance) + targetDelta < .001) {
        cameraPose = destination
        cameraTarget = undefined
      } else {
        cameraPose = { azimuth, elevation, distance, target }
        moving = true
      }
    }

    const aspect = width / height
    const narrow = Math.max(1, .95 / aspect)
    const distance = cameraPose.distance * narrow * dimension
    target.set(...cameraPose.target).multiplyScalar(dimension).add(center)
    spherical.set(distance, Math.PI / 2 - cameraPose.elevation, cameraPose.azimuth)
    camera.position.setFromSpherical(spherical).add(target)
    camera.aspect = aspect
    camera.lookAt(target)
    camera.updateProjectionMatrix()
    renderer.render(scene, camera)
    if (stands.length) measureStand()

    // Lower the sampling rate only after sustained expensive frames, including a long scrub or tour.
    if (elapsed > .040 && elapsed < .15) slowFrames += 1
    else slowFrames = Math.max(0, slowFrames - 1)
    if (slowFrames >= 10 && maxPixelRatio > 1) {
      maxPixelRatio = Math.max(1, maxPixelRatio - .25)
      slowFrames = 0
      invalidate()
    }
    if (moving) invalidate()
  }

  function invalidate() {
    if (!raf && !disposed && !signal.aborted) raf = requestAnimationFrame(draw)
  }

  function update(next: StudioFrame, smooth: boolean) {
    if (next.cut !== view.cut || next.missing !== view.missing) renderer.shadowMap.needsUpdate = true
    view = next
    if (!smooth && paintParams.some((name) => pose[name] !== view.pose[name])) {
      Object.assign(pose, view.pose)
      renderer.shadowMap.needsUpdate = true
    }
    invalidate()
  }

  function setCamera(next: CameraPose) {
    cameraTarget = undefined
    cameraPose = next
    invalidate()
  }

  function returnToCamera(next: CameraPose) {
    if (reduced.matches) {
      setCamera(next)
      return
    }
    const turn = 2 * Math.PI
    const azimuth = next.azimuth + turn * Math.round((cameraPose.azimuth - next.azimuth) / turn)
    cameraTarget = { ...next, azimuth }
    invalidate()
  }

  function getCamera() {
    return cameraPose
  }

  function rotate(x: number, y: number) {
    setCamera({
      ...cameraPose,
      azimuth: cameraPose.azimuth - x,
      elevation: MathUtils.clamp(cameraPose.elevation + y, -.21, 1.35),
    })
  }

  function zoom(factor: number) {
    setCamera({ ...cameraPose, distance: MathUtils.clamp(cameraPose.distance * factor, .35, 6) })
  }

  function pick(clientX: number, clientY: number) {
    const rect = canvas.getBoundingClientRect()
    if (!rect.width || !rect.height) return
    pointer.set((clientX - rect.left) / rect.width * 2 - 1, -(clientY - rect.top) / rect.height * 2 + 1)
    raycaster.setFromCamera(pointer, camera)
    const hit = raycaster.intersectObjects(model.pickables, false).find(({ object, point }) => {
      let node: typeof object | null = object
      while (node) {
        if (!node.visible) return false
        node = node.parent
      }
      return !clipping || clipPlane.distanceToPoint(point) >= 0
    })
    if (hit) return model.occurrences.get(hit.object)
  }

  const hasTextureDetail = Boolean(model.textureDetail) && renderer.capabilities.maxTextureSize >= 4096
    && typeof createImageBitmap === 'function'

  async function setTextureDetail(enabled: boolean) {
    if (!hasTextureDetail || !model.textureDetail || disposed) return
    if (enabled) await model.textureDetail.enable()
    else model.textureDetail.disable()
    invalidate()
  }

  function dispose(releaseContext = false) {
    if (disposed) return
    disposed = true
    cancelAnimationFrame(raf)
    resizeObserver.disconnect()
    key.shadow.dispose()
    shadow.geometry.dispose()
    shadow.material.dispose()
    model.dispose()
    environment.dispose()
    oldFootprint?.geometry.dispose()
    oldFootprint?.material.dispose()
    renderer.dispose()
    if (releaseContext) renderer.forceContextLoss()
  }

  try {
    resizeObserver.observe(viewport)
    draw(performance.now())
    if (context.isContextLost()) throw new Error('The WebGL context became unavailable')
  } catch (error) {
    dispose()
    throw error
  }
  return { update, setCamera, returnToCamera, getCamera, getPose: () => ({ ...pose }), rotate, zoom, pick, dispose, hasTextureDetail, setTextureDetail, occurrenceIds: [...new Set(model.occurrences.values())] }
}
