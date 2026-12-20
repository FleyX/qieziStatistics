<script setup lang="ts">
const paths = {
  github:
    'M9 21.5v-3.3q0-1 .6-1.7C6 16 4 14.6 4 11q0-2 1.6-3.6Q5 6 5.7 4q2 0 3.7 1Q12 4.3 15 5q1.7-1 3.5-1 .6 1.8 0 3.5Q20 9 20 11q0 4.5-5.6 5.5.6.7.6 1.7v3.3M9 19q-4 1-5-1.5-.5-1-1.7-1.2',
  external: 'M6 18 18 6M7 6h11v11',
  arrow: 'M4 12h16m-7-7 7 7-7 7',
  server:
    'M5 3h14q2 0 2 2v4q0 2-2 2H5q-2 0-2-2V5q0-2 2-2ZM5 13h14q2 0 2 2v4q0 2-2 2H5q-2 0-2-2v-4q0-2 2-2ZM7 7h1m-1 10h1',
  eye: 'M1.5 12Q12-5 22.5 12Q12 29 1.5 12ZM15.5 12a3.5 3.5 0 1 1-7 0 3.5 3.5 0 0 1 7 0Z',
  users:
    'M15 20v-1q0-5-6.5-5T2 19v1M12 7.5a3.5 3.5 0 1 1-7 0 3.5 3.5 0 0 1 7 0ZM16 4q6 3.5 0 7m1 3.5q5 .5 5 5.5',
  page: 'M5 4q0-2 2-2h7l5 5v13q0 2-2 2H7q-2 0-2-2ZM13 3v5h5m-9 5h6m-6 4h4',
  layers: 'M2 7l10-5 10 5-10 5ZM2 12l10 5 10-5M2 17l10 5 10-5',
  download: 'M12 3v12m-5-5 5 5 5-5M3 16v3q0 2 2 2h14q2 0 2-2v-3',
  code: 'M6.5 6 1 12l5.5 6m11-12 5.5 6-5.5 6M14 3l-4 18',
  copy: 'M9 8h10q2 0 2 2v10q0 2-2 2H9q-2 0-2-2V10q0-2 2-2ZM3 15V4q0-2 2-2h10',
}
defineProps<{ name: keyof typeof paths }>()
</script>
<template>
  <svg class="ic" viewBox="0 0 24 24" aria-hidden="true"><path :d="paths[name]" /></svg>
</template>
