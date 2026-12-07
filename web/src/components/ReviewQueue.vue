<script setup lang="ts">
import type { Check } from '../engine'

defineProps<{ checks: Check[]; remaining: number }>()
const emit = defineEmits<{ step: [check: Check]; photo: []; download: [] }>()

const reasons: Record<string, string> = {
  wrong_replacement: 'Выбран другой артикул.',
  photo_not_confirmed: 'Подтвердите новый кадр.',
  photo_hash_mismatch: 'Файл кадра не совпадает с указанной версией.',
  replacement_missing: 'Для артикула не задана замена.',
}

function description(check: Check) {
  if (check.reason && reasons[check.reason]) return reasons[check.reason]
  if (check.state === 'unchanged') return 'Плата осталась в ведомости.'
  if (check.state === 'resolved') return check.kind === 'photo' ? 'Новый кадр подтверждён.' : 'Артикул в шаге обновлён.'
  return check.kind === 'photo' ? 'На снимке стойки прежней высоты.' : 'В шаге указан снятый артикул.'
}
</script>

<template>
  <aside id="release-review" class="review" tabindex="-1" aria-labelledby="review-title">
    <header class="review-heading">
      <h3 id="review-title">Проверка выпуска</h3>
      <div class="total" role="status" aria-atomic="true">
        <span data-testid="remaining" class="total-number mono" :class="{ complete: remaining === 0 }">{{ remaining }}</span>
        <span>{{ remaining ? 'Осталось проверить' : 'Проверки пройдены' }}</span>
      </div>
    </header>
    <ol class="check-list">
      <li v-for="check in checks" :key="check.id" :data-state="check.state">
        <span class="check-mark" aria-hidden="true"></span>
        <div>
          <p class="check-title">{{ check.label }} <span class="mono">· С. {{ check.page }}</span></p>
          <p class="check-context">{{ description(check) }}</p>
          <button v-if="check.kind === 'step' && check.targetPart" class="quiet action" type="button" @click="emit('step', check)">
            {{ check.state === 'resolved' ? 'Вернуть ' + check.previousPart : 'Заменить на ' + check.targetPart }}
          </button>
          <button v-else-if="check.kind === 'photo' && check.targetPart" class="quiet action" type="button" @click="emit('photo')">
            {{ check.state === 'resolved' ? 'Открыть сравнение' : 'Сверить фото' }}
          </button>
        </div>
      </li>
    </ol>
    <footer class="review-actions">
      <button class="button" :class="{ primary: remaining === 0 }" type="button" @click="emit('download')">
        {{ remaining ? 'Скачать текущий отчёт' : 'Скачать манифест' }}
      </button>
      <p>JSON · решения и контрольные суммы</p>
    </footer>
  </aside>
</template>
