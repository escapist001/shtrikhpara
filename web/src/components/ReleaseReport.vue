<script setup lang="ts">
import type { Manifest } from '../engine'

defineProps<{ report: Manifest; json: string }>()
const emit = defineEmits<{ select: [id: string] }>()
</script>

<template>
  <section class="view-panel" aria-labelledby="report-title">
    <div class="section-head">
      <div>
        <h3 id="report-title">{{ report.open ? 'Отчёт о замечаниях' : 'Манифест выпуска' }}</h3>
        <p>{{ report.open ? 'Текущие решения и открытые замечания можно передать коллеге.' : 'Все проверки пройдены. Манифест фиксирует решение по каждому месту и контрольные суммы файлов.' }}</p>
      </div>
      <span class="mono report-version">{{ report.before }} → {{ report.after }}</span>
    </div>
    <ul class="report-checks">
      <li v-for="check in report.checks" :key="check.id">
        <button class="text-action" type="button" @click="emit('select', check.id)">{{ check.label }}</button>
        <span>
          {{ check.state === 'open' ? 'Нужно сверить' : check.state === 'unchanged' ? 'Без изменений' : 'Сверено' }}
        </span>
        <span v-if="check.kind === 'quantity'" class="mono">{{ check.previousQty }} → {{ check.currentQty }} шт.</span>
        <span v-else-if="check.state === 'resolved'" class="mono">{{ check.previousPart }} → {{ check.currentPart }}</span>
        <span v-else class="mono">{{ check.currentPart }}</span>
      </li>
    </ul>
    <details class="report-json">
      <summary>Посмотреть JSON и контрольные суммы</summary>
      <pre tabindex="0">{{ json }}</pre>
    </details>
  </section>
</template>
