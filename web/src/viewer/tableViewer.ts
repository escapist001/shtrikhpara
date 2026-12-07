import {
  ACESFilmicToneMapping,
  DirectionalLight,
  MathUtils,
  Mesh,
  OrthographicCamera,
  PCFShadowMap,
  PlaneGeometry,
  PMREMGenerator,
  Raycaster,
  Scene,
  ShadowMaterial,
  Spherical,
  Vector2,
  Vector3,
  WebGLRenderer,
} from 'three'
import { RoomEnvironment } from 'three/addons/environments/RoomEnvironment.js'
import { loadTableModel, type TableView } from './tableModel'

export type TableViewerControl = Awaited<ReturnType<typeof createTableViewer>>

export async function createTableViewer(
  canvas: HTMLCanvasElement,
  viewport: HTMLElement,
  url: string,
  readView: () => TableView,
  signal: AbortSignal,
) {
  const context = canvas.getContext('webgl2', { alpha: true, antialias: true })
  if (!context) throw new Error('WebGL 2 is unavailable')
  const renderer = new WebGLRenderer({ canvas, context, alpha: true, antialias: true })
  const scene = new Scene()
  renderer.setClearColor(0x000000, 0)
  renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 1.75))
  renderer.toneMapping = ACESFilmicToneMapping
  renderer.toneMappingExposure = 1.14
  renderer.shadowMap.enabled = true
  renderer.shadowMap.type = PCFShadowMap

  const model = await loadTableModel(url, signal).catch((error: unknown) => {
    renderer.dispose()
    throw error
  })
  if (signal.aborted) {
    model.dispose()
    renderer.dispose()
    throw signal.reason
  }
  const environment = new RoomEnvironment()
  const pmrem = new PMREMGenerator(renderer)
  const room = pmrem.fromScene(environment, .05)
  environment.dispose()
  pmrem.dispose()
  scene.environment = room.texture
  scene.environmentIntensity = .9

  const key = new DirectionalLight(0xffefd7, 2.45)
  key.position.set(-.16, .27, .16)
  key.castShadow = true
  key.shadow.mapSize.set(1024, 1024)
  key.shadow.radius = 3.5
  key.shadow.normalBias = .00018
  key.shadow.bias = -.00012
  Object.assign(key.shadow.camera, { left: -.13, right: .13, top: .13, bottom: -.13, near: .1, far: .6 })
  key.shadow.camera.updateProjectionMatrix()
  const rim = new DirectionalLight(0xdce9ff, .75)
  rim.position.set(.18, .2, -.08)
  const shadow = new Mesh(new PlaneGeometry(.8, .8), new ShadowMaterial({ opacity: .20 }))
  shadow.rotation.x = -Math.PI / 2
  shadow.position.y = -.0032
  shadow.receiveShadow = true
  scene.add(key, rim, shadow, model.scene)

  const camera = new OrthographicCamera(-1, 1, 1, -1, .01, 1.6)
  const startOrbit = new Spherical().setFromVector3(model.cameraPosition.clone().sub(model.center))
  const orbit = startOrbit.clone()
  const target = new Vector3()
  const motionPreference = window.matchMedia('(prefers-reduced-motion: reduce)')
  const raycaster = new Raycaster()
  const pointer = new Vector2()
  const heightFloor = model.frameWidth * .66
  const resizeObserver = new ResizeObserver(requestDraw)
  let frame = 0
  let width = 0
  let height = 0
  let revision = 0
  let explosion = 0
  let movement: { fromRevision: number; toRevision: number; fromExplosion: number; toExplosion: number; start: number } | undefined

  function draw(now: number) {
    frame = 0
    if (signal.aborted) return
    const nextWidth = viewport.clientWidth
    const nextHeight = viewport.clientHeight
    if (!nextWidth || !nextHeight) return
    if (width !== nextWidth || height !== nextHeight) {
      width = nextWidth
      height = nextHeight
      renderer.setSize(width, height, false)
    }
    if (movement) {
      const duration = movement.toExplosion !== movement.fromExplosion ? 420 : 290
      const progress = motionPreference.matches ? 1 : MathUtils.clamp((now - movement.start) / duration, 0, 1)
      const eased = 1 - (1 - progress) ** 3
      revision = MathUtils.lerp(movement.fromRevision, movement.toRevision, eased)
      explosion = MathUtils.lerp(movement.fromExplosion, movement.toExplosion, eased)
      if (progress === 1) movement = undefined
    }
    model.pose(revision, explosion)

    target.copy(model.center)
    target.y += .017 * explosion
    camera.position.setFromSpherical(orbit).add(target)
    camera.lookAt(target)
    const aspect = width / height
    const halfHeight = Math.max(heightFloor, model.frameWidth / aspect) * (.5 + .055 * explosion)
    camera.top = halfHeight
    camera.bottom = -halfHeight
    camera.left = -halfHeight * aspect
    camera.right = halfHeight * aspect
    camera.updateProjectionMatrix()
    renderer.render(scene, camera)
    if (movement) requestDraw()
  }

  function requestDraw() {
    if (!frame) frame = requestAnimationFrame(draw)
  }

  function update(view: TableView, immediate = false) {
    model.focus(view.part)
    const toRevision = view.revision === 'after' ? 1 : 0
    const toExplosion = view.exploded ? 1 : 0
    if (immediate || motionPreference.matches) {
      movement = undefined
      revision = toRevision
      explosion = toExplosion
    } else if (movement?.toRevision !== toRevision || movement?.toExplosion !== toExplosion) {
      movement = revision === toRevision && explosion === toExplosion ? undefined : {
        fromRevision: revision, toRevision, fromExplosion: explosion, toExplosion, start: performance.now(),
      }
    }
    requestDraw()
  }

  function rotate(x: number, y: number) {
    orbit.theta -= x
    orbit.phi = MathUtils.clamp(orbit.phi - y, .21, 1.43)
    requestDraw()
  }

  function reset() {
    orbit.copy(startOrbit)
    requestDraw()
  }

  function pick(clientX: number, clientY: number) {
    const rect = canvas.getBoundingClientRect()
    if (!rect.width || !rect.height) return
    pointer.set((clientX - rect.left) / rect.width * 2 - 1, 1 - (clientY - rect.top) / rect.height * 2)
    raycaster.setFromCamera(pointer, camera)
    const hit = raycaster.intersectObjects(model.pickables, false).find(({ object }) => {
      return object.visible && (object.parent?.visible ?? true)
    })
    if (hit) return model.partsByMesh.get(hit.object)
  }

  function dispose() {
    cancelAnimationFrame(frame)
    resizeObserver.disconnect()
    model.dispose()
    key.shadow.dispose()
    shadow.geometry.dispose()
    shadow.material.dispose()
    room.dispose()
    renderer.dispose()
  }

  resizeObserver.observe(viewport)
  update(readView(), true)
  cancelAnimationFrame(frame)
  draw(performance.now())
  return { update, rotate, reset, pick, dispose }
}
