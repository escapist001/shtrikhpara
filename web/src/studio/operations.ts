import type { Issue, Revision, Step } from './types'

export const kindLabels: Record<string, string> = {
  'unbound-sku': 'Привязка детали',
  'missing-step': 'Нужен шаг',
  'unknown-sku': 'Артикул',
  'manual-count': 'Количество в инструкции',
  'allocation': 'Установка и запас',
  'occurrence-count': 'Экземпляры',
  'unknown-occurrence': 'Экземпляр',
  'occurrence-sku': 'Связь с артикулом',
  'occurrence-configuration': 'Комплектация',
  'step-order': 'Порядок сборки',
  'asset-missing': 'Нужен снимок',
  'asset-configuration': 'Снимок комплектации',
  'asset-changed': 'Сверка снимка',
  'sku-changed': 'Замена артикула',
}

export function suggestion(issue: Issue, revision: Revision) {
  const block = revision.steps.find(({ id }) => id === issue.step)
  const occurrence = revision.occurrences.find(({ id }) => id === issue.occurrence)
    ?? revision.occurrences.find(({ id }) => block?.occurrences.includes(id))
  const part = revision.bom.find(({ sku }) => sku === issue.sku)
  const installed = revision.occurrences.filter(({ sku }) => sku === part?.sku)
  const correctCount = part?.install !== undefined && installed.length ? installed.length : part?.install ?? part?.quantity

  switch (issue.kind) {
    case 'allocation':
    case 'occurrence-count': {
      if (!part || !installed.length || installed.length > part.quantity) return
      const spare = part.quantity - installed.length
      if (part.install === installed.length && part.spare === spare) return
      return { label: 'Установить ' + installed.length + ' · в запас ' + spare, change: (draft: Revision) => {
        const row = draft.bom.find(({ sku }) => sku === part.sku)!
        row.install = installed.length
        row.spare = spare
      } }
    }
    case 'manual-count': {
      if (!part || correctCount === undefined) return
      const target = block ?? revision.steps.find(({ sku }) => sku === part.sku)
      if (!target || target.quantity === correctCount) return
      return { label: 'Указать ' + correctCount + ' в шаге', change: (draft: Revision) => {
        draft.steps.find(({ id }) => id === target.id)!.quantity = correctCount
      } }
    }
    case 'unknown-sku':
    case 'occurrence-sku': {
      if (!block || !occurrence || block.sku === occurrence.sku) return
      return { label: 'Заменить на ' + occurrence.sku, change: (draft: Revision) => {
        draft.steps.find(({ id }) => id === block.id)!.sku = occurrence.sku
      } }
    }
    case 'unbound-sku': {
      if (!part || !installed.length) return
      const target = block ?? revision.steps.find(({ sku }) => sku === part.sku)
      const unbound = installed.filter(({ id }) => !revision.steps.some(({ occurrences }) => occurrences.includes(id)))
      if (!unbound.length) return
      return { label: target ? 'Дополнить привязки' : 'Добавить шаг и привязку', change: (draft: Revision) => {
        if (target) {
          const step = draft.steps.find(({ id }) => id === target.id)!
          step.occurrences.push(...unbound.map(({ id }) => id))
        } else {
          draft.steps.push(createStep(part.sku, part.name, correctCount ?? 1, unbound.map(({ id }) => id)))
        }
      } }
    }
    case 'missing-step': {
      if (!part) return
      return { label: 'Добавить шаг', change: (draft: Revision) => {
        draft.steps.push(createStep(part.sku, part.name, correctCount ?? 1, installed.map(({ id }) => id)))
      } }
    }
    case 'step-order': {
      const prerequisite = block?.after?.find((id) => revision.steps.findIndex((step) => step.id === id) > revision.steps.indexOf(block))
      if (!block || !prerequisite) return
      return { label: 'Поставить после предыдущей операции', change: (draft: Revision) => {
        const index = draft.steps.findIndex(({ id }) => id === block.id)
        const [step] = draft.steps.splice(index, 1)
        const after = draft.steps.findIndex(({ id }) => id === prerequisite)
        draft.steps.splice(after + 1, 0, step)
      } }
    }
    case 'asset-configuration': {
      if (!block) return
      const photo = revision.assets?.find(({ configuration }) => configuration === block.configuration)
      if (!photo) return
      return { label: 'Выбрать «' + photo.name + '»', change: (draft: Revision) => {
        draft.steps.find(({ id }) => id === block.id)!.asset = photo.id
      } }
    }
  }
}

export function createStep(sku: string, name: string, quantity = 1, occurrences: string[] = []): Step {
  return { id: crypto.randomUUID(), title: 'Установить · ' + name, text: '', sku, quantity, occurrences }
}
