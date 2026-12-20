<script setup lang="ts">
import { ref, onUnmounted } from 'vue'
import Icon from './Icon.vue'
const props = defineProps<{ text: string; label: string }>()
const status = ref('')
let timer: number
async function copy() {
  try {
    if (navigator.clipboard) await navigator.clipboard.writeText(props.text)
    else {
      // HTTP on a private network may lack the Clipboard API.
      const input = document.createElement('textarea')
      input.value = props.text
      input.style.position = 'fixed'
      document.body.append(input)
      input.select()
      try {
        if (!document.execCommand('copy')) throw new Error()
      } finally {
        input.remove()
      }
    }
    status.value = '已复制'
  } catch {
    status.value = '请手动复制'
  }
  clearTimeout(timer)
  timer = window.setTimeout(() => (status.value = ''), 2200)
}
onUnmounted(() => clearTimeout(timer))
</script>
<template>
  <button type="button" class="copy" aria-live="polite" @click="copy">
    <Icon name="copy" />{{ status || label }}
  </button>
</template>
