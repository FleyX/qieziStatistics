# Go 站点服务

自托管请从 [Docker 和 Compose 部署](../../deploy.md) 开始。服务用同一端口提供 Vue 3 网页、旧版统计脚本和 API，仅依赖 PostgreSQL 18。源码运行、内嵌构建与回归见[贡献指南](../../CONTRIBUTING.md)。

## 运行时配置

服务进程只读取环境变量。Docker 通过 `--env-file` 注入，Compose 读取仓库根目录的 `.env`，直接运行二进制时由 shell 或进程管理器设置。修改后重建容器或重启进程，刷新网页。以下为服务默认值，Compose 要求显式提供数据库地址。

| 环境变量 | 默认值 | 用途 |
| --- | --- | --- |
| `DATABASE_URL` | `postgres://postgres:postgres@localhost:5432/qiezi_dev?sslmode=disable` | 仅供本地开发的默认连接。部署时设置独立的 PostgreSQL 连接串与凭证。 |
| `LISTEN_ADDR` | `:8080` | HTTP 监听地址 |
| `REGISTRATION_ENABLED` | `true` | 设为 `false` 后重启，拒绝新注册，已有站点仍可统计、校验凭证和下载。 |
| `PUBLIC_URL` | 空 | 统计服务的公开 HTTP(S) 地址，如 `https://stats.example.org`，可带端口，不带路径、账号、查询参数或片段。默认使用浏览器当前来源。用于本站统计请求和网页接入示例。 |
| `SITE_KEY` | 空 | 用于官网及管理页的公开站点 Key，留空则隐藏本站统计。最多 32 个英文字母、数字、下划线或短横线。请勿填入站点 Secret。 |
| `STATISTICS_TIMEZONE` | `Asia/Shanghai` | 按指定 IANA 时区的当地零点划分统计日。 |
| `FLUSH_INTERVAL` | `30s` | 批量保存间隔，使用正数时长，如 `1m`。 |
| `TRUSTED_PROXIES` | 空 | 可信代理的 CIDR 列表，逗号分隔，如 `127.0.0.1/32,::1/128`。 |

[接口说明](../../docs/api.md)列出健康检查、公开配置、验证码、注册、凭证校验、访问与下载协议。[JS SDK 教程](../../qiezi_front/README.md#接入网站)说明如何在网页上展示统计。

默认使用 TCP 对端 IP。只有对端属于可信代理时才从右向左检查 `X-Forwarded-For`，取首个不可信地址，缺少该头时才读取 `X-Real-IP`。请只信任实际代理，并确保入口代理覆盖客户端传来的伪造头，后续各层追加真实对端 IP。

## 统计与恢复

### 一次访问如何计数

[旧版脚本](../../internal/sdk/qiezijs/1.0/qiezi_statistic.js)读取路径并发起 JSONP 请求。[访问处理器](../../internal/statistics/http.go)校验参数、过滤爬虫、识别访客 IP。[内存统计](../../internal/statistics/store.go)按站点 Key 隔离，页面取 pathname。只读请求不创建页面。计数请求在同一把锁内选择统计日、更新站点和页面、返回累计值。同一 IP 当日并发首次访问同页 N 次，两级各增加 N PV、1 UV。

例如同一 IP 当天访问甲两次、乙一次，次日再访问甲，以全新站点为例：

| 时点 | 站点累计 PV / UV | 甲累计 PV / UV | 乙累计 PV / UV |
| --- | --- | --- | --- |
| 首日结束 | 3 / 1 | 2 / 1 | 1 / 1 |
| 次日访问后 | 4 / 2 | 3 / 2 | 1 / 1 |

累计 UV 为历日 UV 之和。跨日时按统计时区的零点重置内存去重集合，未保存的增量仍按各自统计日保留。站点 UV 不能用各页面 UV 直接相加。术语见 [CONTEXT](../../CONTEXT.md)。

### 启动、批量保存与导出

同一数据库只运行一个实例。启动时加载站点和页面累计值，从当日页面 IP 记录恢复页面与站点去重集合。每个统计日，同一 IP 对同一站点和同一页面各贡献一次 UV。新注册的站点立即可用。验证码保存在进程内，注册写库成功后加入内存索引。多个进程无法共享验证码、页面编号、去重集合和待写增量。

[保存逻辑](../../internal/statistics/postgres.go)先切出待写批次，后续请求继续向新批次累加。每批在同一事务保存新增页面、累计和每日增量、当日页面 IP 和批次标识。跨日后首次保存清理过期 IP。保存失败时继续在内存计数，下次先按原批次重试。若提交成功但响应丢失，重试识别相同批次标识并跳过重复写入。

数据库离线时已有站点仍能在内存计数，注册、凭证校验和导出可能失败。收到 SIGTERM 或 SIGINT 后停止接收、等待在途请求完成，再重试直到保存成功。强制退出可能丢失上次成功保存后的访问，数据库故障期间可能超过一个保存周期。应按站点、页面、当日访客和积压增量的规模预留内存。

导出先校验凭证，等待 `Store.Flush(ctx)` 成功，再用一个只读的 `REPEATABLE READ` 事务查询所有工作表。这样能包含调用前已完成的访问，后续批次也不会让不同工作表读到不同版本。

数据库迁移脚本位于 `internal/database`，按三位序号追加。版本 1 建立站点及凭证表，版本 2 为已有站点补充初值为零的累计 PV、UV，版本 3 添加页面、每日统计、去重记录和批次标识。该升级流程只处理本服务管理的 PostgreSQL 结构。旧版 MySQL 数据仅可通过 [`v2.0.0` 迁移并核验](../qiezi-migrate/README.md)，完成后再升级到目标版本。

相关决策见 [ADR-0001 单实例](../../docs/adr/0001-single-instance-without-redis.md)、[ADR-0002 兼容接入](../../docs/adr/0002-preserve-existing-integrations.md)、[ADR-0003 批量写入](../../docs/adr/0003-batch-statistics-writes.md)。
