export type SceneId = 'prosvet' | 'diafragma' | 'perelist' | 'skladen' | 'oranzhereya'
export type Revision = 'before' | 'after'
export type Triplet = readonly [number, number, number]

export interface CameraPose {
  azimuth: number
  elevation: number
  distance: number
  target: Triplet
}

interface Shot extends CameraPose {
  time: number
}

interface Occurrence {
  id: string
  label: string
}

interface SceneProfile {
  label: string
  duration: number
  background: string
  color: number
  poseLabel: string
  occurrences: Occurrence[]
  overview: CameraPose
  shots: Shot[]
}

function shot(time: number, azimuth: number, elevation: number, distance: number, target: Triplet = [0, 0, 0]): Shot {
  return { time, azimuth, elevation, distance, target }
}

function numberedOccurrences(prefix: string, label: string, count: number) {
  return Array.from({ length: count }, (_, index) => {
    const number = String(index + 1).padStart(2, '0')
    return { id: `${prefix}-${number}`, label: `${label} ${number}` }
  })
}

export const sceneProfiles: Record<SceneId, SceneProfile> = {
  prosvet: {
    label: 'Просвет', duration: 12, background: '#182421', color: 0xffc475, poseLabel: 'Разнести детали',
    occurrences: [{ id: 'stand', label: 'Стойки' }, { id: 'screws', label: 'Винты' }, { id: 'board', label: 'Плата' }],
    overview: shot(1, .61, .38, 1.77, [0, .01, 0]),
    shots: [
      shot(0, .81, .10, .57, [.21, -.05, .15]),
      shot(.30, .62, -.01, .62, [.21, -.06, .16]),
      shot(.63, .49, .15, .95, [.19, .08, .11]),
      shot(1, .61, .38, 1.77, [0, .01, 0]),
    ],
  },
  diafragma: {
    label: 'Диафрагма', duration: 13, background: '#19232b', color: 0x9fe0ff, poseLabel: 'Разнести линзы',
    occurrences: [
      { id: 'front-lens', label: 'Передняя линза' }, { id: 'lens-group', label: 'Группа линз' },
      { id: 'ring', label: 'Промежуточное кольцо' }, { id: 'housing', label: 'Корпус' },
      ...numberedOccurrences('blade', 'Лепесток', 8),
    ],
    overview: shot(1, .53, .28, 2.10),
    shots: [
      shot(0, -.13, .04, 1.18, [0, 0, .19]),
      shot(.23, .14, .09, 1.38, [0, 0, .25]),
      shot(.57, .97, .25, 2.65, [0, 0, .25]),
      shot(.72, 1.22, .30, 2.72, [0, .01, .23]),
      shot(1, .85, .27, 2.62, [0, 0, .22]),
    ],
  },
  perelist: {
    label: 'Перелист', duration: 12, background: '#272420', color: 0xffbd76, poseLabel: 'Снять рамку',
    occurrences: [
      ...numberedOccurrences('slot', 'Кассета', 12), ...numberedOccurrences('spare', 'Запасная кассета', 2),
      { id: 'front-frame', label: 'Передняя рамка' },
    ],
    overview: shot(1, .22, .17, 1.48, [0, -.04, 0]),
    shots: [
      shot(0, -.57, .17, .89, [-.28, .04, .15]),
      shot(.31, -.34, .15, 1.14, [-.16, .02, .09]),
      shot(.68, .01, .10, 1.47, [0, .01, 0]),
      shot(1, .21, .22, 1.52, [.02, -.02, 0]),
    ],
  },
  skladen: {
    label: 'Складень', duration: 15, background: '#262827', color: 0xffaf7d, poseLabel: 'Разложить раму',
    occurrences: [
      { id: 'hinge', label: 'Центральный шарнир' }, { id: 'front-frame', label: 'Передняя часть рамы' },
      { id: 'handlebar', label: 'Руль' }, { id: 'cargo-old', label: 'Городское крепление' },
      { id: 'cargo-new', label: 'Грузовое крепление' },
    ],
    overview: shot(1, .22, .24, 1.66),
    shots: [
      shot(0, -.46, .22, 1.39, [-.19, -.04, 0]),
      shot(.27, -.21, .20, 1.4, [-.13, -.03, 0]),
      shot(.69, .56, .34, 1.80, [-.04, .01, 0]),
      shot(1, .42, .26, 1.79, [.07, .01, 0]),
    ],
  },
  oranzhereya: {
    label: 'Оранжерея', duration: 16, background: '#222d26', color: 0xbff0a9, poseLabel: 'Скрыть кровлю',
    occurrences: [...numberedOccurrences('bay', 'Секция', 4), { id: 'end-panel', label: 'Торцевая деталь' }],
    overview: shot(1, .73, .41, 1.94, [0, -.02, 0]),
    shots: [
      shot(0, -.42, .09, .69, [0, -.25, .31]),
      shot(.31, .06, .13, 1.02, [0, -.10, .24]),
      shot(.66, .62, .31, 1.67, [0, -.02, .06]),
      shot(1, .84, .57, 1.98, [0, -.01, 0]),
    ],
  },
}

export function resolveScene(value: string): SceneId {
  return Object.hasOwn(sceneProfiles, value) ? value as SceneId : 'prosvet'
}

export function clampTime(value: number) {
  return Number.isFinite(value) ? Math.min(1, Math.max(0, value)) : 0
}

function lerp(from: number, to: number, progress: number) {
  return from + (to - from) * progress
}

export function phase(time: number, start: number, end: number) {
  const progress = clampTime((time - start) / (end - start))
  return progress * progress * (3 - 2 * progress)
}

export function cameraAt(profile: SceneProfile, time: number): CameraPose {
  const progress = clampTime(time)
  const index = profile.shots.findIndex((key) => key.time >= progress)
  const next = profile.shots[index]
  const prev = profile.shots[Math.max(0, index - 1)]
  if (next === prev) return next
  const mix = phase(progress, prev.time, next.time)
  return {
    azimuth: lerp(prev.azimuth, next.azimuth, mix),
    elevation: lerp(prev.elevation, next.elevation, mix),
    distance: lerp(prev.distance, next.distance, mix),
    target: [
      lerp(prev.target[0], next.target[0], mix),
      lerp(prev.target[1], next.target[1], mix),
      lerp(prev.target[2], next.target[2], mix),
    ],
  }
}

export interface ModelPose {
  revision: number
  spread: number
  partMotion: number
  section: number
  spares: number
}

export function modelAt(scene: SceneId, time: number): ModelPose {
  const base = { revision: 1, spread: 0, partMotion: 0, section: 0, spares: 0 }
  switch (scene) {
    case 'prosvet':
      return { ...base, revision: phase(time, .31, .63), spread: .37 * phase(time, .33, .50) * (1 - phase(time, .61, .86)) }
    case 'diafragma':
      return { ...base, revision: phase(time, .60, .74), spread: phase(time, .24, .69) * .9, partMotion: phase(time, .03, .31) }
    case 'perelist':
      return { ...base, partMotion: phase(time, .30, .72), spares: phase(time, .70, .92) }
    case 'skladen':
      return { ...base, revision: phase(time, .75, .89), partMotion: phase(time, .27, .73) }
    case 'oranzhereya':
      return { ...base, revision: phase(time, .69, .88), partMotion: phase(time, .03, .56) }
  }
}
