<script setup lang="ts">
import { ref } from 'vue'
import { download, feedback } from './api'
import Icon from './Icon.vue'
const key = ref('')
const secret = ref('')
const busy = ref(false)
const error = ref('')
const done = ref(false)
function reset() {
  done.value = false
  error.value = ''
}
async function submit() {
  if (busy.value) return
  busy.value = true
  reset()
  try {
    await download({ key: key.value, secret: secret.value })
    done.value = true
  } catch (e) {
    error.value = feedback(e)
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <form class="panel" @submit.prevent="submit" @input="reset">
    <p>导出的 Excel 包含站点数据、站点日数据和页面数据。</p>
    <label>
      站点 Key
      <input v-model.trim="key" required autocomplete="off" autocapitalize="none" spellcheck="false" />
    </label>
    <label>
      站点 Secret
      <input type="password" v-model.trim="secret" required autocomplete="off" />
    </label>
    <p v-if="error" role="alert">{{ error }}</p>
    <p v-if="done" role="status">已生成 Excel，请查看浏览器下载记录。</p>
    <button class="primary" :disabled="busy || !key || !secret">
      <Icon name="download" />
      {{ busy ? '正在导出…' : '下载 Excel' }}
    </button>
  </form>
</template>
