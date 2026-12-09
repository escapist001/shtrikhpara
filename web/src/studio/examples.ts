import type { Asset, Occurrence, Part, Project, Revision, Step } from './types'
import { fileBase64 } from './files'
import { publicURL } from './catalog'

const item = (sku: string, name: string, quantity = 1, allocation?: [number, number]): Part => ({
  sku, name, quantity, ...(allocation && { install: allocation[0], spare: allocation[1] }),
})
const place = (id: string, sku: string, label: string, configuration?: string): Occurrence => ({ id, sku, label, configuration })
const step = (id: string, title: string, text: string, sku: string, quantity: number, occurrences: string[], options?: Partial<Step>): Step =>
  ({ id, title, text, sku, quantity, occurrences, ...options })
const revision = (id: string, bom: Part[], steps: Step[], occurrences: Occurrence[], assets?: Asset[]): Revision =>
  ({ id, bom, steps, occurrences, assets })
const project = (id: string, title: string, ...revisions: Revision[]): Project =>
  ({ id, title, scene: id, revisions: revisions.map((value) => structuredClone(value)), version: 0, decisions: {}, releases: [] })

const perelistSlots = Array.from({ length: 12 }, (_, index) =>
  place('slot-' + String(index + 1).padStart(2, '0'), 'K-12', 'Кассета ' + (index + 1)))
const perelistList = perelistSlots.map(({ id }) => id)
const perelistFrame = place('front-frame', 'TF-01', 'Лицевая рамка')
const perelistStep = step('cassettes', 'Установить кассеты', 'Вставь кассеты в рамку по рядам. Выровняй оси по направляющим.', 'K-12', 12, perelistList)
const frameStep = step('frame', 'Закрепить рамку', 'Защёлкни рамку в четырёх углах.', 'TF-01', 1, [perelistFrame.id])
const perelist = project('perelist', 'Перелист',
  revision('R1', [item('K-12', 'Кассета', 12, [12, 0]), item('TF-01', 'Рамка')], [perelistStep, frameStep], [...perelistSlots, perelistFrame]),
  revision('R2', [item('K-12', 'Кассета', 14, [14, 0]), item('TF-01', 'Рамка')],
    [{ ...perelistStep, quantity: 14, occurrences: perelistList.slice(0, -1) }, frameStep], [...perelistSlots, perelistFrame]),
)

const support20 = place('stand', 'ST-20', 'Латунная стойка 20 мм')
const support25 = place('stand', 'ST-25', 'Латунная стойка 25 мм')
const screws = place('screws', 'SCR-M3', 'Винты основания')
const board = place('board', 'CTRL-01', 'Контроллер')
const install = step('support', 'Установить плату на стойки', 'Проверь просвет между платой и основанием.', 'ST-20', 1, ['stand'])
const fasten = step('fasteners', 'Закрепить опоры', 'Равномерно затяни винты на опорах.', 'SCR-M3', 4, ['screws'])
const tablePhoto = (name: string): Asset[] => [{ id: 'seat', name }]
const mount = step('board', 'Проверить место крепления', 'Сравни рабочий ракурс с обновлённым кадром и проверь прилегание платы.', 'CTRL-01', 1, ['board'], { asset: 'seat' })
const prosvet = project('prosvet', 'Просвет',
  revision('R3', [item('ST-20', 'Стойка 20 мм'), item('SCR-M3', 'Винт М3', 4), item('CTRL-01', 'Контроллер')],
    [install, fasten, mount], [support20, screws, board], tablePhoto('Крепление R3.webp')),
  revision('R4', [item('ST-25', 'Стойка 25 мм'), item('SCR-M3', 'Винт М3', 6), item('CTRL-01', 'Контроллер')],
    [install, fasten, mount], [support25, screws, board], tablePhoto('Крепление R4.webp')),
  revision('R5', [item('ST-25', 'Стойка 25 мм'), item('SCR-M3', 'Винт М3', 6), item('CTRL-01', 'Контроллер')],
    [{ ...install, sku: 'ST-25' }, { ...fasten, quantity: 6 }, mount], [support25, screws, board], tablePhoto('Крепление R5.webp')),
)

const ringA = place('ring', 'OPT-04', 'Промежуточное кольцо 4 мм')
const ringB = place('ring', 'OPT-06', 'Промежуточное кольцо 6 мм')
const housing = place('housing', 'HK-02', 'Оправа')
const ringStep = step('insert-ring', 'Установить кольцо', 'Положи кольцо на опорную полку перед задней линзой.', ringA.sku, 1, [ringA.id])
const closeLens = step('close', 'Закрыть оправу', 'Совмести метки на корпусе и поверни оправу до упора.', housing.sku, 1, [housing.id], { after: [ringStep.id] })
const diafragma = project('diafragma', 'Диафрагма',
  revision('R1', [item(ringA.sku, ringA.label), item(housing.sku, housing.label)], [ringStep, closeLens], [ringA, housing]),
  revision('R2', [item(ringB.sku, ringB.label), item(housing.sku, housing.label)], [closeLens, ringStep], [ringB, housing]),
)

const bicycleHinge = place('hinge', 'HG-480', 'Шарнир рамы')
const rackA = place('cargo-old', 'RC-01', 'Городская площадка', 'city')
const rackB = place('cargo-new', 'RC-02', 'Грузовая площадка', 'cargo')
const rackStep = step('rack', 'Установить переднюю площадку', 'Совмести отверстия площадки и кронштейна. Затяни крепёж попарно.', rackA.sku, 1, [rackA.id], { asset: 'rack-city', configuration: 'city' })
const hingeStep = step('lock-hinge', 'Зафиксировать шарнир', 'Разложи раму и опусти рычаг фиксатора.', bicycleHinge.sku, 1, [bicycleHinge.id])
const bicycleAssets: Asset[] = [
  { id: 'rack-city', name: 'Городская площадка.webp', configuration: 'city' },
  { id: 'rack-cargo', name: 'Грузовая площадка.webp', configuration: 'cargo' },
]
const skladen = project('skladen', 'Складень',
  revision('R1', [item(bicycleHinge.sku, bicycleHinge.label), item(rackA.sku, rackA.label)], [hingeStep, rackStep], [bicycleHinge, rackA], bicycleAssets),
  revision('R2', [item(bicycleHinge.sku, bicycleHinge.label), item(rackB.sku, rackB.label)],
    [hingeStep, { ...rackStep, sku: rackB.sku, occurrences: [rackB.id], configuration: 'cargo' }], [bicycleHinge, rackB], bicycleAssets),
)

const bays = Array.from({ length: 4 }, (_, index) => place('bay-0' + (index + 1), 'BY-04', 'Пролёт ' + (index + 1)))
const endPanel = place('end-panel', 'ST-11', 'Торцевая панель')
const bayStep = step('bay-assembly', 'Собрать пролёты', 'Собери рёбра в секции и закрепи их на общей направляющей.', 'BY-04', 3, bays.slice(0, 3).map(({ id }) => id))
const oranzhereya = project('oranzhereya', 'Оранжерея',
  revision('R1', [item('BY-04', 'Пролёт', 3, [3, 0])], [bayStep], bays.slice(0, 3)),
  revision('R2', [item('BY-04', 'Пролёт', 4, [4, 0]), item(endPanel.sku, endPanel.label)], [bayStep], [...bays, endPanel]),
)

export const examples = [prosvet, diafragma, perelist, skladen, oranzhereya]

export async function examplesWithEvidence() {
  const entries = structuredClone(examples)
  const loaded = new Map<string, Promise<string | undefined>>()
  function bytes(path: string) {
    let task = loaded.get(path)
    if (!task) {
      task = fetch(publicURL(path), { signal: AbortSignal.timeout(6000) })
        .then(async (response) => response.ok && response.headers.get('Content-Type')?.startsWith('image/')
          ? await fileBase64(await response.blob()) : undefined)
        .catch(() => undefined)
      loaded.set(path, task)
    }
    return task
  }
  await Promise.all(entries.flatMap((project) => project.revisions.flatMap((revision) => (revision.assets ?? []).map(async (asset) => {
    const path = project.scene === 'skladen' ? 'studio/skladen/' + asset.id + '.webp'
      : revision.id === 'R5' ? 'studio/prosvet/seat-r5.webp' : 'demo/media/' + revision.id.toLowerCase() + '.webp'
    asset.data = await bytes(path)
  }))))
  return entries
}
