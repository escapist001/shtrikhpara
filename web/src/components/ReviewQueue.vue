<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import type { Check } from '../engine'

const props = defineProps<{ checks: Check[]; selected: string }>()
const emit = defineEmits<{ select: [id: string] }>()
const filter = shallowRef<'all' | 'open'>('all')
const visible = computed(() => props.checks.filter((check) => filter.value === 'all' || check.state === 'open'))

const stateLabels = { open: 'Нужно сверить', resolved: 'Сверено', unchanged: 'Без изменений' }
const kinds = { step: 'Артикул', photo: 'Фото', quantity: 'Количество' }
</script>

<template>
  <aside class="review-list" aria-labelledby="review-title">
    <div class="section-head">
      <h3 id="review-title">Проверки инструкции</h3>
      <button class="text-action" type="button" :aria-pressed="filter === 'open'" @click="filter = filter === 'open' ? 'all' : 'open'">
        {{ filter === 'all' ? 'Только открытые' : 'Показать все' }}
      </button>
    </div>
    <ul class="finding-list">
      <li v-for="check in visible" :key="check.id">
        <button type="button" class="finding" :data-tour="check.id === 'step-04' ? 'checks' : undefined" :aria-pressed="selected === check.id" @click="emit('select', check.id)">
          <span class="finding-category mono">{{ kinds[check.kind] }} · С. {{ check.page }}</span>
          <strong>{{ check.label }}</strong>
          <span class="finding-state" :data-state="check.state">{{ stateLabels[check.state] }}</span>
        </button>
      </li>
    </ul>
    <p v-if="!visible.length" class="empty-note">Все замечания закрыты.</p>
  </aside>
</template>
