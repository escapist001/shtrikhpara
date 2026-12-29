<script setup lang="ts">
import { computed, ref } from 'vue'
import type { BundleInspection } from './gateway'

const props = defineProps<{ data: BundleInspection }>()
const query = ref('')
const visible = computed(() => {
  const part = query.value.trim().toLowerCase()
  return props.data.files.filter(item => item.path.toLowerCase().includes(part))
})
const size = (n: number) => n < 1024 ? n + ' Б' :
  (n < 1048576 ? n / 1024 : n / 1048576).toLocaleString('ru', { maximumFractionDigits: 1 }) +
  (n < 1048576 ? ' КиБ' : ' МиБ')
</script>

<template>
  <details data-inspection open>
    <summary>Состав выпуска <small>{{ data.files.length }}</small></summary>
    <div class="ledger">
      <dl>
        <div><dt>Файлы в ZIP</dt><dd>{{ size(data.compressedBytes) }}</dd></div>
        <div><dt>После распаковки</dt><dd>{{ size(data.totalBytes) }}</dd></div>
      </dl>
      <label><input v-model="query" type="search" aria-label="Найти файл" placeholder="Найти файл">
        <span role="status">{{ visible.length }} из {{ data.files.length }}</span>
      </label>
      <ol>
        <li v-for="file in visible" :key="file.path" data-entry>
          <span>{{ file.path }}</span>
          <div class="meter" aria-hidden="true"><i :style="{width: 100 * file.bytes / Math.max(1, data.totalBytes) + '%'}"></i></div>
          <b :title="file.bytes + ' Б'">{{ size(file.bytes) }}</b>
        </li>
      </ol>
      <p v-if="!visible.length">Такого файла в выпуске нет. <button class="studio-button" type="button" @click="query = ''">Сбросить поиск</button></p>
    </div>
  </details>
</template>

<style scoped>
details { border-block: 1px solid var(--ink); }
summary { padding: .8rem 0; font: 520 1.4rem var(--serif); }
small { font: .9rem var(--mono); color: var(--green); }
.ledger { padding-bottom: 1rem; }
dl { display: flex; flex-wrap: wrap; gap: .8rem 2rem; margin: 0 0 1rem; }
dt { font-size: .84rem; color: var(--muted); }
dd { margin: .25rem 0 0; font: 500 1.15rem var(--mono); }
label { display: flex; align-items: center; gap: .8rem; }
label span, b { white-space: nowrap; font-weight: 500; }
label input { min-width: 0; max-width: 29rem; }
ol { list-style: none; padding: 0; margin: .65rem 0; }
li { display: grid; grid-template-columns: minmax(0, 1fr) 24% 6rem; align-items: center; gap: 1rem; border-top: 1px solid var(--line); padding: .75rem 0; font: .88rem/1.5 var(--mono); }
li span { overflow-wrap: anywhere; }
li b { text-align: right; }
.meter { height: .45rem; background: var(--desk); }
i { display: block; height: 100%; background: var(--green); }
@media (prefers-reduced-motion:no-preference) {
  details[open] .ledger { animation: reveal .24s var(--ease); }
  @keyframes reveal { from { opacity: 0; transform: translateY(-6px); } }
}
@media (max-width: 620px) {
  li { grid-template-columns: minmax(0,1fr) auto; gap: .6rem; font-size: .8rem; }
  .meter { grid-column: 1 / -1; grid-row: 2; height: .25rem; }
}
</style>
