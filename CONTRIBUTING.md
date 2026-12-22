# 贡献指南

先了解[领域术语](CONTEXT.md)、[架构和统计原理](cmd/qiezi/README.md#统计与恢复)及[架构决策](docs/adr/)。变更前说明要解决的问题、复现步骤和兼容性影响。旧脚本、已有站点凭证、管理入口与 Excel 格式有用户依赖，改动时请补充回归用例。

## 准备环境

使用 Go 1.25+、Node.js 22.12+ 和 npm（CI 使用 Go 1.26 和 Node.js 24），竞态检测需要支持 cgo 的工具链。PostgreSQL 18 在本机 `localhost:5432`，用户名和密码均为 `postgres`，**仅供本地开发测试**。在本地空实例上用 `psql` 创建所需数据库，已有库请跳过对应命令。

```sh
psql -h localhost -U postgres -d postgres -c 'CREATE DATABASE qiezi_dev'
psql -h localhost -U postgres -d postgres -c 'CREATE DATABASE qiezi_test'
```

开发默认使用 `qiezi_dev`。集成测试固定连接本机 PG18 的 `qiezi_test`，忽略 `DATABASE_URL`，在[隔离工具](internal/testdb/testdb.go)创建的随机 schema 中执行，结束时只删除各自的 schema。不要把开发或生产数据放到测试库。服务自动建表，新增 SQL 在 [internal/database](internal/database/) 依次追加三位编号，保留已发布脚本并测试旧结构升级。

## 本地联调

在仓库根目录执行 `go run ./cmd/qiezi`，确保当前环境没有指向其他库的 `DATABASE_URL`。默认监听 `:8080`，仅提供 API、统计脚本和健康检查。另开终端执行：

```sh
cd qiezi_front
npm ci
npm run dev
```

打开 Vite 输出的地址，`/qiezi/api` 和 `/qiezijs` 默认转发到 `http://127.0.0.1:8080`，可用 `QIEZI_BACKEND` 修改。网页从同源配置接口获取公开设置，联调时留空 `PUBLIC_URL` 可使用当前来源。`npm run check` 检查类型，`npm run build` 还会生成 `dist/`。

## 集成构建

停止上面的开发服务后，在根目录执行：

```sh
./build.sh
./bin/qiezi
```

构建脚本按锁文件安装依赖、检查类型、构建 Vue 网页，再以 `frontend` 标签将资源嵌入 Go 二进制。打开 `http://127.0.0.1:8080/` 和 `/manage/` 验证，同一入口也支持 `/manage`、`/manage/index.html`。单独构建迁移工具用 `go build -o bin/qiezi-migrate ./cmd/qiezi-migrate`。容器构建无需预先执行本地构建，见[部署与发布](deploy.md)。

## 完整回归

快速后端检查可在准备好测试库后执行 `go test -race -count=1 ./...`。完整回归还需要 Docker（临时 MySQL 8.0）、Playwright 和 Chromium 的系统依赖。以下命令在根目录执行，浏览器依赖装入临时目录。

```sh
./build.sh
deps=$(mktemp -d)
npm install --prefix "$deps" playwright@1.64.1
"$deps/node_modules/.bin/playwright" install chromium
NODE_PATH="$deps/node_modules" QIEZI_MYSQL_TEST=1 QIEZI_BROWSER_TEST=1 \
  QIEZI_FRONTEND_TEST=1 go test -race -count=1 -tags frontend -v ./...
```

检查输出中对应测试实际执行，省略开关会跳过可选测试。测试完成后可删除本次创建的临时依赖目录。

| 范围 | 验证内容 |
| --- | --- |
| `cmd/qiezi`、`internal/database` | 实际进程、就绪门控、逐版升级、定时保存、强杀、正常停机与重启去重 |
| `internal/statistics` | 站点隔离、代理、并发、时区、跨日断库重试和批次幂等 |
| `cmd/qiezi-migrate` | 启动临时 MySQL 8.0，使用合成样本验证导入、逐行复核、失败回滚及旧凭证和脚本 |
| `internal/sdk`、`internal/sites`、`qiezi_front` | 两版旧脚本、嵌入资源、1260 和 390 像素视口的注册开关、复制、统计、校验及三张 Excel 表 |

浏览器测试仅向本机测试服务请求数据。验证码答案通过测试进程写入临时文件，服务没有测试专用 HTTP 入口。容器变更还要按[部署说明](deploy.md)分别从空环境验证 Docker 与 Compose，使用独立测试库和隔离 schema。发布流程与双架构验收见 [GitHub Actions](deploy.md#github-actions-验证与发布)。

## 提交变更

日常开发和拉取请求以 `dev` 为基线，通过验证后再合入稳定分支 `main`。两条分支的推送和拉取请求只触发验证。修改发布流程后，在仓库根目录运行 `.github/scripts/test-release.sh` 和 `.github/scripts/test-publish.sh`，分别检查发布条件和 GHCR 推送、验收顺序。个人脚本、Agent 规范、配置和发布记录放在已忽略的根目录 `local/` 下，请勿强制加入 Git。

保持改动聚焦，对修改的 Go 文件执行 `gofmt`。提交前检查 `git diff --check`，同步更新教程、[版本记录](CHANGELOG.md)和必要的 ADR。请勿提交数据库凭证、站点 Secret、导出数据或本地构建产物。拉取请求中列出测试结果、未覆盖项、迁移及回退影响；页面变更附桌面和移动截图。项目使用 [Apache License 2.0](LICENSE)。
