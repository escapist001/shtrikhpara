<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import type { Check, PhotoSources } from '../engine'
import FixturePhoto from './FixturePhoto.vue'

const props = defineProps<{ check: Check; images: PhotoSources; before: string; after: string }>()
const emit = defineEmits<{ step: [check: Check]; photo: []; quantity: [check: Check, qty: number]; undo: [check: Check] }>()
const quantity = shallowRef<number>()
watch(() => props.check.id, () => { quantity.value = undefined })
const resolved = computed(() => props.check.state === 'resolved')
const options = computed(() => {
  const { previousQty, targetQty } = props.check
  if (previousQty === undefined || targetQty === undefined) return []
  return [...new Set([previousQty, targetQty, targetQty + 2])].sort((a, b) => a - b)
})
</script>

<template>
  <article class="sheet inspection" aria-labelledby="inspection-title">
    <div class="folio mono"><span>Инструкция по сборке</span><span>С. {{ String(check.page).padStart(2, '0') }}</span></div>
    <Transition name="sheet-swap" mode="out-in">
      <div :key="check.id" class="sheet-body">
        <template v-if="check.kind === 'step' && check.state !== 'unchanged'">
          <h3 id="inspection-title">Установите четыре стойки</h3>
          <blockquote class="manual-quote">Закрепите плату на стойках <code :class="{ 'needs-review': !resolved }">{{ check.currentPart }}</code>.</blockquote>
          <p v-if="check.targetPart" class="inspection-note">
            {{ resolved ? 'Артикул в шаге теперь совпадает с новой ведомостью.' : 'Старая стойка снята с комплектации. Обновите артикул в шаге сборки.' }}
          </p>
          <p v-else class="inspection-note">Для снятого артикула пока не указана замена. Его можно передать в отчёте как замечание.</p>
          <button v-if="check.targetPart" class="button" :class="{ primary: !resolved }" type="button" @click="emit('step', check)">
            {{ resolved ? 'Вернуть ' + check.previousPart : 'Заменить на ' + check.targetPart }}
          </button>
        </template>

        <template v-else-if="check.kind === 'photo'">
          <h3 id="inspection-title">Сверьте фото крепления</h3>
          <p class="inspection-note">{{ resolved ? 'В инструкции подтверждён кадр новой версии.' : 'В инструкции остался кадр со стойками 20 мм. Откройте обе версии в одном масштабе.' }}</p>
          <div class="inspection-photo">
            <FixturePhoto :src="resolved && images.after ? images.after : images.before" :height="resolved ? 25 : 20">
              <span class="photo-marker mono" :class="{ 'needs-review': !resolved }">{{ resolved ? after : before }}</span>
            </FixturePhoto>
          </div>
          <button v-if="check.targetPart" class="button" :class="{ primary: !resolved }" type="button" @click="emit('photo')">
            {{ resolved ? 'Открыть сравнение' : 'Сверить фото' }}
          </button>
        </template>

        <template v-else-if="check.kind === 'quantity'">
          <h3 id="inspection-title">Проверьте количество винтов</h3>
          <blockquote class="manual-quote">Для крепления подготовьте <code :class="{ 'needs-review': !resolved }">{{ check.currentQty }} шт.</code> <span class="mono">{{ check.currentPart }}</span>.</blockquote>
          <p class="inspection-note">В ведомости {{ after }} для <span class="mono">{{ check.currentPart }}</span> указано {{ check.targetQty }} шт.</p>
          <p v-if="check.reason === 'wrong_quantity'" class="inline-error" role="status">Количество в инструкции пока расходится с ведомостью.</p>
          <form v-if="!resolved" @submit.prevent="quantity !== undefined && emit('quantity', check, quantity)">
            <fieldset class="qty-options">
              <legend>Количество для новой инструкции</legend>
              <label v-for="value in options" :key="value">
                <input v-model="quantity" type="radio" name="quantity" :value="value">
                <span class="mono">{{ value }} шт.</span>
              </label>
            </fieldset>
            <button type="submit" class="button primary" :disabled="quantity === undefined">Проверить количество</button>
          </form>
          <button v-else type="button" class="button" @click="emit('undo', check)">Отменить сверку количества</button>
        </template>

        <template v-else>
          <h3 id="inspection-title">Проверьте артикул платы</h3>
          <blockquote class="manual-quote">Используйте плату контроллера <code>{{ check.currentPart }}</code>.</blockquote>
          <p class="inspection-note">Артикул есть в обеих ведомостях. Проверка пройдена автоматически.</p>
        </template>
      </div>
    </Transition>
  </article>
</template>
