<script setup lang="ts">
defineProps<{ src: string; height: 20 | 25 }>()
</script>

<template>
  <div class="photo-frame">
    <img :src="src" width="1280" height="840" :alt="'Плата на четырёх латунных стойках высотой ' + height + ' мм'">
    <span class="dimension mono" :data-height="height" aria-hidden="true"><span>{{ height }} мм</span></span>
    <slot />
  </div>
</template>
