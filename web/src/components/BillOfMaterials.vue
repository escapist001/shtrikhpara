<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import type { BomRow, Review } from '../engine'

const props = defineProps<{ rows: BomRow[]; before: string; after: string; csv: Review['csv'] }>()
const emit = defineEmits<{ select: [part: string] }>()
const onlyChanges = shallowRef(false)
const rows = computed(() => props.rows.filter((row) => !onlyChanges.value || row.state !== 'unchanged'))
const labels = { added: 'Добавлено', removed: 'Снято', quantity: 'Новое количество', unchanged: 'Без изменений' }
const parts = new Map([
  ['ST-20', 'Стойка 20 мм'], ['ST-25', 'Стойка 25 мм'],
  ['CTRL-01', 'Плата контроллера'], ['SCR-M3', 'Винт крепления'],
])
</script>

<template>
  <section class="view-panel" aria-labelledby="bom-title">
    <div class="section-head">
      <div>
        <h3 id="bom-title">Сравнение ведомостей</h3>
        <p>Выберите артикул, чтобы выделить деталь на модели.</p>
      </div>
      <label class="filter-toggle"><input v-model="onlyChanges" type="checkbox"> Только изменения</label>
    </div>
    <div class="data-scroll" tabindex="0" role="region" aria-label="Состав комплекта по версиям">
      <table class="data-table">
        <thead><tr><th scope="col">Деталь</th><th scope="col">{{ before }}, шт.</th><th scope="col">{{ after }}, шт.</th><th scope="col">Изменение</th></tr></thead>
        <tbody>
          <tr v-for="row in rows" :key="row.part">
            <th scope="row"><button class="text-action mono" type="button" @click="emit('select', row.part)">{{ row.part }}</button> <span>{{ parts.get(row.part) }}</span></th>
            <td class="mono">{{ row.beforeQty }}</td><td class="mono">{{ row.afterQty }}</td>
            <td><span class="state-chip" :data-change="row.state">{{ labels[row.state] }}</span></td>
          </tr>
        </tbody>
      </table>
    </div>
    <div class="data-links">
      <a :href="csv.before" :download="'revision-' + before.toLowerCase() + '.csv'">Ведомость {{ before }} · CSV</a>
      <a :href="csv.after" :download="'revision-' + after.toLowerCase() + '.csv'">Ведомость {{ after }} · CSV</a>
    </div>
  </section>
</template>
