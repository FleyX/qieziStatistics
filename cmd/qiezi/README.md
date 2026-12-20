# Go 站点服务

在仓库根目录使用 Go 1.25 或更高版本运行 `go run ./cmd/qiezi`。先在 PostgreSQL 18 创建空数据库，启动时自动建表或逐版升级。无需 Redis。

| 环境变量 | 默认值 | 用途 |
| --- | --- | --- |
| `DATABASE_URL` | `postgres://postgres:postgres@localhost:5432/qiezi_dev?sslmode=disable` | 仅供本地开发的默认连接。部署时设置独立的 PostgreSQL 连接串与凭证。 |
| `LISTEN_ADDR` | `:8080` | HTTP 监听地址 |
| `REGISTRATION_ENABLED` | `true` | 设为 `false` 后重启，拒绝新注册，已有凭证仍可校验。 |

- `GET /qiezi/api/captcha/sign` 返回 Base64 编码的 PNG。验证码区分大小写，五分钟有效，成功匹配后失效，重启后清空。
- `POST /qiezi/api/application/sign` 接收 JSON 字段 `name`、`host`、`code`，返回站点 Key 和站点 Secret。请保存凭证。
- `POST /qiezi/api/application/check` 接收 JSON 字段 `key`、`secret`。响应中 `code` 为 1 时，`data` 的布尔值表示凭证是否匹配。业务错误返回 `code` 为 0 和 `message`。

数据库迁移脚本位于 `internal/database`，按三位序号追加。版本 1 建立站点及凭证表，版本 2 为已有站点补充初值为零的累计 PV、UV。该升级流程只处理本服务管理的 PostgreSQL 结构，不读取旧 MySQL。

运行 `go test -race -count=1 ./...` 前，在同一本地 PostgreSQL 18 实例上准备 `qiezi_test`。测试固定连接该库，忽略 `DATABASE_URL`，仅清理各自新建的随机 schema。
