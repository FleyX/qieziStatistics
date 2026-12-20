<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import Icon from './Icon.vue'
const props = defineProps<{ siteKey: string; origin: string }>()
const emit = defineEmits<{ count: [string] }>()
const stats = ref<HTMLElement>()
const ready = ref(false)

// SDK 1.0 writes all three values synchronously to its reserved DOM IDs.
const observer = new MutationObserver(() => {
  const values = stats.value!.querySelectorAll('b')
  if (!values[2].textContent) return
  observer.disconnect()
  for (const node of values) node.textContent = BigInt(node.textContent!).toLocaleString('zh-CN')
  emit('count', values[2].textContent)
  ready.value = true
})
onMounted(() => {
  observer.observe(stats.value!, { childList: true, subtree: true })
  Object.assign(window, { qieziStatisticHost: props.origin, qieziStatisticKey: props.siteKey })
  const script = document.createElement('script')
  script.src = '/qiezijs/1.0/qiezi_statistic.min.js'
  document.head.appendChild(script)
})
onUnmounted(() => observer.disconnect())
</script>
<template>
  <section v-show="ready" class="stats" ref="stats">
    <div class="stat-title">
      <h2>本站统计</h2>
      <small>实时数据</small>
    </div>
    <div class="metric">
      <div><Icon name="eye" />站点访问量 <span>PV</span></div>
      <span id="qieziStatisticHtmlHostPv"><b id="qieziStatisticHtmlHostPvValue"></b></span>
    </div>
    <div class="metric">
      <div><Icon name="users" />站点累计访客数 <span>UV</span></div>
      <span id="qieziStatisticHtmlHostUv"><b id="qieziStatisticHtmlHostUvValue"></b></span>
    </div>
    <div class="metric">
      <div><Icon name="page" />本页访问量 <span>PV</span></div>
      <span id="qieziStatisticHtmlPost"><b id="qieziStatisticHtmlPostPv"></b></span>
    </div>
  </section>
</template>
