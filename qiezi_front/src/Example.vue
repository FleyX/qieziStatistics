<script setup lang="ts">
import { computed } from 'vue'
import Copy from './Copy.vue'
import Icon from './Icon.vue'
const props = defineProps<{ origin: string; siteKey?: string; pagePv?: string }>()
const source = computed(
  () => `<span id="qieziStatisticHtmlPost" style="display:none">
  本页访问量 <b id="qieziStatisticHtmlPostPv"></b> 次
</span>
<script>
  window.qieziStatisticHost = "${props.origin}";
  window.qieziStatisticKey = "${props.siteKey || 'YOUR_KEY'}";
<\/script>
<script defer
  src="${props.origin}/qiezijs/1.0/qiezi_statistic.min.js">
<\/script>`,
)
const lines = computed(() =>
  source.value.split('\n').map((line) => line.split(/("[^"]*"|<\/?\w+|>|window)/g)),
)
</script>
<template>
  <section class="editor">
    <div class="file">
      <span><Icon name="code" />index.html</span><Copy :text="source" label="复制代码" />
    </div>
    <div class="src">
      <div v-for="(line, i) in lines" :key="i" :data-ln="i + 1">
        <code
          ><span
            v-for="(part, j) in line"
            :key="j"
            :class="{ literal: part.startsWith('&quot;'), token: j % 2 }"
            >{{ part }}</span
          ></code
        >
      </div>
    </div>
    <div class="result" v-if="pagePv">
      <span><Icon name="eye" />显示效果 <small>本站</small></span
      ><span
        >本页访问量 <b>{{ pagePv }}</b> 次</span
      >
    </div>
  </section>
</template>
