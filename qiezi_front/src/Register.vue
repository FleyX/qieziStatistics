<script setup lang="ts">
import { ref, watch } from 'vue'
import { request, feedback, type Credentials } from './api'
import Example from './Example.vue'
import Copy from './Copy.vue'

const props = defineProps<{ enabled?: boolean; origin: string }>()
const name = ref('')
const host = ref('')
const code = ref('')
const image = ref('')
const busy = ref(false)
const error = ref('')
const credentials = ref<Credentials>()
async function refresh() {
  busy.value = true
  error.value = ''
  code.value = ''
  image.value = ''
  try {
    image.value = await request<string>('captcha/sign')
  } catch (e) {
    error.value = feedback(e)
  } finally {
    busy.value = false
  }
}
watch(
  () => props.enabled,
  (enabled) => {
    if (enabled) refresh()
  },
  { immediate: true },
)

async function sign() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    credentials.value = await request<Credentials>('application/sign', {
      name: name.value,
      host: host.value,
      code: code.value,
    })
  } catch (e) {
    error.value = feedback(e)
    code.value = ''
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <div class="panel" v-if="credentials">
    <h2>注册成功</h2>
    <p class="notice">
      请立即保存站点 Key 和站点 Secret。离开此页后无法再次查看 Secret，切勿把它写入网页或分享给他人。
    </p>
    <div class="credential" v-for="field in ['key', 'secret'] as const" :key="field">
      <strong>站点 {{ field === 'key' ? 'Key' : 'Secret' }}</strong>
      <Copy :text="credentials[field]" :label="field === 'key' ? '复制 Key' : '复制 Secret'" />
      <code>{{ credentials[field] }}</code>
    </div>
    <p>接入代码已填入站点 Key，复制到页面底部即可。</p>
    <Example :origin="origin" :site-key="credentials.key" />
  </div>
  <div v-else-if="enabled === false" class="panel">
    <h2>注册已关闭</h2>
    <p>已有站点仍可正常统计访问量和下载数据。</p>
    <a class="primary" href="/manage/#/download">数据下载</a>
  </div>
  <form v-else-if="enabled" class="panel" @submit.prevent="sign">
    <label>
      网站名
      <input v-model.trim="name" required maxlength="100" placeholder="我的博客" />
    </label>
    <label>
      域名
      <input
        v-model.trim="host"
        required
        maxlength="100"
        autocapitalize="none"
        placeholder="blog.example.com"
      />
    </label>
    <div class="challenge">
      <label>
        图形验证码
        <input v-model.trim="code" required autocomplete="off" maxlength="5" placeholder="区分大小写" />
      </label>
      <button type="button" :disabled="busy" @click="refresh">
        <img v-if="image" :src="'data:image/png;base64,' + image" alt="验证码" />
        换一张
      </button>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
    <button class="primary" :disabled="busy || !image || !name || !host || !code">注册站点</button>
  </form>
</template>
