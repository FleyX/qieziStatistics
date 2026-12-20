<script setup lang="ts">
import { computed, ref, watchEffect } from 'vue'
import { getConfig, type Config } from './api'
import Icon from './Icon.vue'
import Home from './Home.vue'
import Manage from './Manage.vue'
import Register from './Register.vue'
import Download from './Download.vue'
import Statistics from './Statistics.vue'

const repo = 'https://github.com/FleyX/qieziStatistics'
const docs = repo + '/blob/main/qiezi_front/README.md#接入网站'
const deploy = repo + '/blob/main/cmd/qiezi/README.md'
const manage = /^\/manage(?:\/|$)/.test(location.pathname)
const hash = ref(location.hash)
const page = computed(() => {
  if (!manage) return '首页'
  switch (hash.value.split('?')[0].replace(/\/$/, '')) {
    case '#/application/sign':
      return '注册站点'
    case '#/download':
      return '数据下载'
    default:
      return '站点管理'
  }
})
window.addEventListener('hashchange', () => {
  hash.value = location.hash
  if (manage) window.scrollTo(0, 0)
})
watchEffect(() => {
  document.title = manage ? page.value + ' · 茄子统计' : '茄子统计'
})

const config = ref<Config>()
const failed = ref(false)
const origin = computed(() => (config.value ? config.value.publicUrl || location.origin : ''))
const pagePv = ref('')
async function load() {
  failed.value = false
  try {
    config.value = await getConfig()
  } catch {
    failed.value = true
  }
}
load()
</script>
<template>
  <header>
    <div class="wrap">
      <a class="brand" href="/">
        <img class="logo" src="/logo.svg" alt="" />
        茄子统计
      </a>
      <nav>
        <a :href="docs">接入文档</a>
        <a v-if="manage" href="/manage/">站点管理</a>
        <a v-else href="/#features">核心特性</a>
        <a href="/manage/#/download">数据下载</a>
        <a :href="repo">
          <Icon name="github" />
          GitHub
          <Icon name="external" />
        </a>
      </nav>
      <a class="register" href="/manage/#/application/sign">
        注册站点
        <Icon name="arrow" />
      </a>
    </div>
  </header>
  <main class="wrap">
    <p v-if="failed" role="alert">
      无法读取部署配置。
      <button class="copy" @click="load">重新加载</button>
    </p>
    <Home v-if="!manage" :origin="origin" :page-pv="pagePv" :docs="docs" :deploy="deploy">
      <Statistics
        v-if="config?.siteKey"
        :site-key="config.siteKey"
        :origin="origin"
        @count="pagePv = $event"
      />
    </Home>
    <template v-else>
      <section class="management">
        <div class="lead">
          <a v-if="page !== '站点管理'" class="tag" href="/manage/">← 站点管理</a>
          <div v-else class="tag">
            <i></i>
            无需登录
          </div>
          <h1>{{ page }}</h1>
          <img class="art" src="/art.svg" alt="" />
        </div>
        <Download v-if="page === '数据下载'" />
        <p v-else-if="!config && !failed" role="status">正在读取站点配置…</p>
        <Register v-else-if="page === '注册站点'" :enabled="config?.registrationEnabled" :origin="origin" />
        <Manage v-else :enabled="config?.registrationEnabled" />
      </section>
      <Statistics v-if="config?.siteKey" :site-key="config.siteKey" :origin="origin" />
    </template>
  </main>
  <footer>
    <div class="wrap">
      <span>茄子统计　/　JS SDK 1.0</span>
      <a href="/manage/">站点管理</a>
    </div>
  </footer>
</template>
