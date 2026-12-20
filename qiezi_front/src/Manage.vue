<script setup lang="ts">
import Icon from './Icon.vue'
defineProps<{ enabled?: boolean }>()
</script>
<template>
  <div class="options">
    <a href="/manage/#/application/sign">
      <div class="icon"><Icon name="layers" /></div>
      <div>
        <h2>注册站点</h2>
        <p>
          {{
            enabled === false ? '注册已关闭，已有站点仍可统计和下载。' : '填写网站名和域名，获取接入凭证。'
          }}
        </p>
      </div>
      <Icon name="arrow" />
    </a>
    <a href="/manage/#/download">
      <div class="icon"><Icon name="download" /></div>
      <div>
        <h2>数据下载</h2>
        <p>使用站点 Key 和站点 Secret 导出 Excel。</p>
      </div>
      <Icon name="arrow" />
    </a>
    <a href="/#example">
      <div class="icon"><Icon name="code" /></div>
      <div>
        <h2>接入示例</h2>
        <p>复制代码，在网页上显示本页访问量。</p>
      </div>
      <Icon name="arrow" />
    </a>
  </div>
</template>
