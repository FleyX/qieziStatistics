# Go 站点服务

需要内嵌官网和管理页时，请按[本地构建与容器部署](../../deploy.md)运行集成版本。

在仓库根目录使用 Go 1.25 或更高版本运行 `go run ./cmd/qiezi`。先在 PostgreSQL 18 创建空数据库，启动时自动建表或逐版升级。无需 Redis。

| 环境变量 | 默认值 | 用途 |
| --- | --- | --- |
| `DATABASE_URL` | `postgres://postgres:postgres@localhost:5432/qiezi_dev?sslmode=disable` | 仅供本地开发的默认连接。部署时设置独立的 PostgreSQL 连接串与凭证。 |
| `LISTEN_ADDR` | `:8080` | HTTP 监听地址 |
| `REGISTRATION_ENABLED` | `true` | 设为 `false` 后重启，拒绝新注册，已有站点仍可统计、校验凭证和下载。 |
| `PUBLIC_URL` | 空 | 统计服务的公开 HTTP(S) 地址，如 `https://stats.example.org`，可带端口，不带路径、账号、查询参数或片段。默认使用浏览器当前来源。用于本站统计请求和网页接入示例。 |
| `SITE_KEY` | 空 | 用于官网及管理页的公开站点 Key，留空则隐藏本站统计。请勿填入站点 Secret。 |
| `STATISTICS_TIMEZONE` | `Asia/Shanghai` | 按指定 IANA 时区的当地零点划分统计日。 |
| `FLUSH_INTERVAL` | `30s` | 批量保存间隔，使用正数时长，如 `1m`。 |
| `TRUSTED_PROXIES` | 空 | 可信代理的 CIDR 列表，逗号分隔，如 `127.0.0.1/32,::1/128`。 |

- `GET /qiezi/api/config` 只返回公开的 `registrationEnabled`、`publicUrl`、`siteKey`。配置变更后重启服务并刷新页面即可生效。注册、凭证校验和下载始终使用当前来源。
- `GET /qiezi/api/captcha/sign` 返回 Base64 编码的 PNG。验证码区分大小写，五分钟有效，成功匹配后失效，重启后清空。
- `POST /qiezi/api/application/sign` 接收 JSON 字段 `name`、`host`、`code`，返回站点 Key 和站点 Secret。请保存凭证。
- `POST /qiezi/api/application/check` 接收 JSON 字段 `key`、`secret`。响应中 `code` 为 1 时，`data` 的布尔值表示凭证是否匹配。业务错误返回 `code` 为 0 和 `message`。
- `GET /qiezi/api/application/visit?callBack=qieziStatisticHtmlCallBack&key=站点Key&path=%2F&notAdd=false` 返回 JSONP，包含本次访问后的 `totalPv`、`totalUv`、`pagePv`、`pageUv`。传入 URL 编码的 pathname，查询参数和片段不参与计数。回调支持 ASCII 函数名和点分名称。沿用旧版爬虫名单，匹配时忽略大小写，命中返回空响应。`notAdd=true` 只读，省略或旧脚本在缺少 `ignore_local` 时传入的 `undefined` 均按 `false` 处理。
- `GET /qiezi/api/application/download?key=站点Key&secret=站点Secret` 返回包含「站点数据」「站点日数据」「页面数据」的 Excel 文件。凭证错误返回 `{"code":0,"message":"key,secret不存在"}`。旧接口通过查询参数传递 Secret，请使用 HTTPS，避免代理在日志中记录下载链接。
- `GET /qiezijs/1.0/qiezi_statistic.js` 和 `GET /qiezijs/1.0/qiezi_statistic.min.js` 由 Go 直接提供。原脚本保存在 `internal/sdk` 并随二进制内嵌，前端升级时无需重新压缩或复制它们。脚本默认请求 `https://qiezi.fleyx.com`，自托管时请在加载脚本前设置 `window.qieziStatisticHost` 和 `window.qieziStatisticKey`。旧主题仍可通过 `CONFIG.web_analytics.qieziStatistics` 设置 `app_host`、`app_key` 和 `ignore_local`。
- `GET /health` 在升级和恢复期间返回 503 和 `recovering`，此时不接受访问。恢复后返回 200 和 `ready`，表示可在内存计数。

默认使用 TCP 对端 IP。只有对端属于可信代理时才从右向左检查 `X-Forwarded-For`，取首个不可信地址，缺少该头时才读取 `X-Real-IP`。请只信任实际代理，并确保入口代理覆盖客户端传来的伪造头，后续各层追加真实对端 IP。

## 统计与恢复

同一数据库只运行一个实例。启动时加载站点和页面累计值，从当日页面 IP 记录恢复页面与站点去重集合。每个统计日，同一 IP 对同一站点和同一页面各贡献一次 UV。新注册的站点立即可用。

每批在同一事务保存新增页面、累计和每日增量、当日页面 IP 和批次标识。跨日后首次保存清理过期 IP。保存失败时继续在内存计数，下次先按原批次重试。收到 SIGTERM 或 SIGINT 后停止接收、等待在途请求完成，再重试直到保存成功。强制退出可能丢失上次成功保存后的访问，数据库故障期间可能超过一个保存周期。应按站点、页面、当日访客和积压增量的规模预留内存。

导出先校验凭证，等待 `Store.Flush(ctx)` 成功，再用一个只读的 `REPEATABLE READ` 事务查询所有工作表。这样能包含调用前已完成的访问，后续批次也不会让不同工作表读到不同版本。

数据库迁移脚本位于 `internal/database`，按三位序号追加。版本 1 建立站点及凭证表，版本 2 为已有站点补充初值为零的累计 PV、UV，版本 3 添加页面、每日统计、去重记录和批次标识。该升级流程只处理本服务管理的 PostgreSQL 结构。旧 MySQL 数据请按[停机迁移与核验说明](../qiezi-migrate/README.md)单独导入。

运行 `go test -race -count=1 ./...` 前，在同一本地 PostgreSQL 18 实例上准备 `qiezi_test`。测试固定连接该库，忽略 `DATABASE_URL`，仅清理各自新建的随机 schema。

浏览器回归测试需要 Node.js、Playwright 和对应的 Chromium。可在仓库根目录单独执行以下命令。测试拦截浏览器请求，只向回环地址上的 Go 测试服务读取脚本和 JSONP，不会向默认站点发送统计请求。

```sh
deps=$(mktemp -d)
npm install --prefix "$deps" playwright@1.64.1
"$deps/node_modules/.bin/playwright" install chromium
NODE_PATH="$deps/node_modules" QIEZI_BROWSER_TEST=1 go test -count=1 -v ./internal/sdk
```
