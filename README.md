# 茄子统计

给博客、文章和网站加一个访问计数器。把脚本放进页脚，就能显示全站访问量（PV）、累计访客数（UV）和本页访问量。无需登录，用站点凭证即可下载 Excel。

![茄子统计首页，含本站统计和接入示例](docs/images/home.png)

*本地运行截图，数字来自示例站点。未配置本站 Key 时，首页隐藏统计栏。*

## 快速开始

1. 打开[官网](https://qiezi.fleyx.com)或自己的部署，进入「注册站点」。填写网站名、域名和图形验证码，保存站点 Key 和站点 Secret。**只有 Key 可以写进网页。**
2. 复制成功页的代码，放到网站模板的 `</body>` 前，每页只加载一次。已有 Key 可直接使用[完整页脚示例](qiezi_front/README.md#接入网站)。
3. 打开文章后刷新一次，本页 PV 应再加 1。同一 IP 同一天重复访问只贡献 1 个页面 UV。进入「数据下载」，用两项凭证导出站点汇总、逐日统计和页面汇总。

### 自己部署

**已有 Java 版数据请先[使用 `v2.0.0` 迁移并核验](cmd/qiezi-migrate/README.md)，再升级到目标版本。** 后续版本不再提供或维护迁移工具，请勿使用 `latest` 迁移。

首次部署请准备 Docker、Compose 和一个容器可访问的外部 PostgreSQL 18 空库，在仓库根目录执行：

```sh
docker build -t qiezi:local .
umask 077
cp -n .env.example .env
# 首次部署请先编辑 .env，替换 DATABASE_URL，再执行以下两行
docker compose up -d --wait
curl -fsS http://127.0.0.1:8080/health
```

返回 `ready` 后打开[本机首页](http://127.0.0.1:8080/)。仅运行一个实例。

## 文档

| 想做什么 | 从这里开始 |
| --- | --- |
| 注册、展示数字、下载 Excel | [站长教程与 JS SDK 1.0](qiezi_front/README.md) · [常见问题](qiezi_front/README.md#常见问题) |
| 调用接口、自定义展示 | [HTTP API 与 JSONP](docs/api.md) |
| 部署、反向代理、备份与升级 | [Docker 和 Compose](deploy.md) · [配置默认值与故障处理](cmd/qiezi/README.md) |
| 理解 PV、UV、跨日和重启 | [统计原理与架构](cmd/qiezi/README.md#统计与恢复) · [领域术语](CONTEXT.md) |
| 参与开发 | [贡献、构建和测试](CONTRIBUTING.md) · [版本记录](CHANGELOG.md) · [Apache-2.0 许可](LICENSE) |

架构决策：[单实例与缓存](docs/adr/0001-single-instance-without-redis.md) · [旧版兼容](docs/adr/0002-preserve-existing-integrations.md) · [批量持久化](docs/adr/0003-batch-statistics-writes.md)
