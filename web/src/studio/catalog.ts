export type SceneCard = {
  id: string
  name: string
  type: string
  caption: string
  question: string
  operation: string
  poster: string
  tone: string
  seconds: number
}

export const publicURL = (path: string) => new URL(import.meta.env.BASE_URL + path, document.baseURI).href

const card = (id: string, name: string, type: string, caption: string, question: string, operation: string, tone: string, seconds: number): SceneCard =>
  ({ id, name, type, caption, question, operation, tone, seconds, poster: publicURL(id === 'prosvet' ? 'demo/media/r4.webp' : 'studio/' + id + '/still.webp') })

export const scenes = [
  card('prosvet', 'Просвет', 'Световой стол', 'Плата поднялась на пять миллиметров. Проверь крепёж, шаг сборки и фотографию.', 'Что меняют пять миллиметров?', 'Ревизии и фотографии', 'circuit', 7),
  card('diafragma', 'Диафрагма', 'Механическая камера', 'Новое кольцо спрятано между группами линз. Проверь, когда его нужно установить.', 'Что скрыто за объективом?', 'Порядок операций', 'optics', 8),
  card('perelist', 'Перелист', 'Перекидное табло', 'В поставке 14 кассет, а мест на табло 12. Разберись с запасом и пустой ячейкой.', 'Почему одна ячейка пуста?', 'Комплектация и запас', 'paper', 8),
  card('skladen', 'Складень', 'Городской велосипед', 'Грузовая комплектация получила новую площадку. Найди старый кадр в инструкции.', 'В какой версии этот узел?', 'Применимость шагов', 'enamel', 8),
  card('oranzhereya', 'Оранжерея', 'Сборный павильон', 'У павильона появился четвёртый пролёт. Проверь, дошёл ли он до инструкции.', 'Как один пролёт меняет комплект?', 'Модульная сборка', 'wood', 5),
]

export const findScene = (id?: string) => scenes.find((scene) => scene.id === id)
