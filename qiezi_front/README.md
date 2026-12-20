# 站长教程与 JS SDK 1.0

## 接入网站

### 注册站点

打开[官网](https://qiezi.fleyx.com)或[自托管服务](../deploy.md)，点击「立即接入」。也可以直接打开服务的 `/manage/#/application/sign`。填写网站名和域名（如 `blog.example.org`），按图输入区分大小写的验证码，点击「注册站点」。看不清时点「换一张」。验证码有效期为五分钟。

成功后立即将两项凭证保存在密码管理器中。站点 Key 公开，用于统计；站点 Secret 仅供校验和下载，**离开页面后无法再次查看，切勿写入网页**。已有凭证可跳过注册。重新注册同一域名会得到另一个独立站点。

### 在页脚显示统计

只显示本页访问量时，复制注册成功页生成的代码即可。要同时显示全站数据，把下面整段放在模板的 `</body>` 之前，将两处 `https://stats.example.org` 换为注册时使用的服务地址（末尾不带斜杠），将 `YOUR_KEY` 换为站点 Key。每页只加载一次。

```html
<span id="qieziStatisticHtmlHostPv" style="display:none">
  全站访问量 <b id="qieziStatisticHtmlHostPvValue"></b> 次
</span>
<span id="qieziStatisticHtmlHostUv" style="display:none">
  全站累计访客数 <b id="qieziStatisticHtmlHostUvValue"></b>
</span>
<span id="qieziStatisticHtmlPost" style="display:none">
  本页访问量 <b id="qieziStatisticHtmlPostPv"></b> 次
</span>
<script>
  window.qieziStatisticHost = "https://stats.example.org";
  window.qieziStatisticKey = "YOUR_KEY";
</script>
<script defer src="https://stats.example.org/qiezijs/1.0/qiezi_statistic.min.js"></script>
```

发布后打开文章，数字应从隐藏变为可见。对一个全新站点，首次访问显示 1、1、1，再刷新一次显示 2、1、2。用同一 IP 当天打开另一篇新文章显示 3、1、1。次日再访问会再次贡献 UV。详见[统计原理](../cmd/qiezi/README.md#统计与恢复)。

### 下载 Excel

在注册时使用的服务进入「数据下载」（`/manage/#/download`），填写站点 Key 和站点 Secret，点击「下载 Excel」。成功后查看浏览器下载记录。导出会先保存待写访问，无需等下一个保存周期。

| 工作表 | 内容 |
| --- | --- |
| 站点数据 | 站点名称、站点地址、累计 PV 和 UV |
| 站点日数据 | 日期及该日的站点 PV 和 UV |
| 页面数据 | 每条页面路径的累计 PV 和 UV |

## JS SDK 1.0

- 可将压缩版文件名换成 `qiezi_statistic.js`。脚本加载后读取配置和 `location.pathname`，通过 JSONP 请求一次访问，回调 `qieziStatisticHtmlCallBack` 写入上面的元素。删掉不需要的整组 `span` 即可，保留的外层和内层 ID 要成对且唯一。页面累计 UV 可从[访问接口](../docs/api.md#访问统计)的 `pageUv` 读取，默认脚本只显示上面三项。
- 两个全局变量分别优先于旧主题的 `app_host` 和 `app_key`。未配置地址时默认请求 `https://qiezi.fleyx.com`，仅改变脚本下载地址不会改变请求目的地。缺少 Key 时不发请求。
- 使用旧主题时，在加载脚本前把以下字段合并到已有配置中。若页面已有其他用途的 `window.CONFIG`，也要补齐嵌套对象，避免脚本读取时报错。`ignore_local: true` 仅在网页主机名为 `localhost` 或 `127.0.0.1` 时只读。

```js
window.CONFIG = window.CONFIG || {};
CONFIG.web_analytics = CONFIG.web_analytics || {};
CONFIG.web_analytics.qieziStatistics = {
  app_host: "https://stats.example.org",
  app_key: "YOUR_KEY",
  ignore_local: true
};
```

## 常见问题

**数字一直不显示？** 打开浏览器网络面板，依次查找脚本和 `visit` 请求。检查 Key、两处地址、元素 ID 和脚本执行顺序。HTTPS 页面使用 HTTPS 服务，内容安全策略要允许所用的配置脚本和统计服务的脚本。爬虫可能收到空响应，无效 Key 返回 JSON 错误。自托管首页还需要配置 `SITE_KEY`。

**不同链接为什么共用访问量？** 同一 Key 下，`/post?a=1` 与 `/post#comments` 都归入 `/post`，而 `/post/` 另计。脚本不会自动监听单页应用路由。若自行监听路径变化，请在每次需要计数时调用一次访问接口，避免首屏重复上报。

**UV 为什么比预期低？** 同一出口 IP 的访客可能合并。若所有流量都被计为一个访客，请核对[代理信任配置](../deploy.md#反向代理)。页面 UV 相加也可能超过站点 UV。

**注册关闭或无法下载？** 关闭注册不影响已有站点。核对服务地址、凭证是否来自同一次注册以及浏览器下载权限。遇到系统异常时联系部署者检查数据库和保存日志，反馈时不要附上 Secret 或完整下载链接。

开发者请看[本地联调、构建与浏览器回归](../CONTRIBUTING.md)。
