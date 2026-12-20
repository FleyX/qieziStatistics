<script setup lang="ts">
import Icon from './Icon.vue'
import Example from './Example.vue'
defineProps<{ origin: string; docs: string; deploy: string; pagePv: string }>()
</script>
<template>
  <section class="intro">
    <div>
      <div class="tag"><i></i>开源的网站访问计数器</div>
      <h1>
        让每一次访问，<br />都<span
          >看得见<svg viewBox="0 0 200 15">
            <path
              d="M4 12Q90-3 196 8"
              fill="none"
              stroke="#8add98"
              stroke-linecap="round"
              stroke-width="7"
            /></svg></span
        >。
      </h1>
      <p>为博客和网站统计访问量与访客数。<br />嵌入几行代码，就能把数字展示在网页上。</p>
      <div class="cta">
        <a href="/manage/#/application/sign">立即接入<Icon name="arrow" /></a
        ><a :href="deploy"><Icon name="server" />自托管</a>
      </div>
    </div>
    <img class="art" src="/art.svg" alt="微笑的茄子站在逐级升高的统计柱旁挥手" />
  </section>
  <slot />
  <section class="features" id="features">
    <h2>核心特性</h2>
    <div>
      <article>
        <div class="icon"><Icon name="layers" /></div>
        <h3>站点与页面分开统计</h3>
        <p>既能查看全站总访问量，也能单独显示每篇文章的访问次数。</p>
      </article>
      <article>
        <div class="icon"><Icon name="users" /></div>
        <h3>访客每天按 IP 去重</h3>
        <p>同一 IP 一天内多次访问，站点只计一位访客。累计访客数按日相加。</p>
      </article>
      <article>
        <div class="icon"><Icon name="download" /></div>
        <h3>导出 Excel</h3>
        <p>用站点 Key 和站点 Secret 下载站点汇总、每日统计和页面数据。</p>
      </article>
    </div>
  </section>
  <section class="sample" id="example">
    <div>
      <h2>在页脚显示访问量</h2>
      <p>注册站点，复制示例到页面底部，再用你的站点 Key 替换 YOUR_KEY。刷新页面就能看到本页访问量。</p>
      <a :href="docs">查看接入文档<Icon name="arrow" /></a>
    </div>
    <Example v-if="origin" :origin="origin" :page-pv="pagePv" />
  </section>
</template>
