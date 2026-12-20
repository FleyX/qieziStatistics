# 单实例部署茄子统计

一个 Go 进程在 8080 端口提供官网、管理页、1.0 脚本和 API。只需外部 PostgreSQL 18。提前创建数据库并为服务账号授予目标 schema 的建表和升级权限。容器内的 localhost 指向容器自身，请使用容器可达的数据库地址。

## 准备运行时配置

在仓库根目录执行命令。将示例地址和账号替换为实际值，连接串里的用户名和密码需要 URL 编码。示例使用受系统信任的 TLS 证书。请用部署环境的密钥管理机制注入真实凭证，不要提交到仓库。

```sh
export DATABASE_URL='postgres://qiezi:CHANGE_ME@db.example.org:5432/qiezi?sslmode=verify-full'
export PUBLIC_URL='https://stats.example.org'
export SITE_KEY=''
```

`PUBLIC_URL` 只填协议、域名和可选端口。直接访问本机时可留空，网页会使用当前来源。开启本站统计时填写已注册的站点 Key，切勿填写站点 Secret。更多配置见 [Go 服务说明](cmd/qiezi/README.md)。

## 本地构建

安装 Go 1.25+、Node.js 22.12+ 和 npm。构建脚本先安装锁定的依赖、执行类型检查和 Vite 构建，再将前端产物嵌入可独立运行的二进制。

```sh
./build.sh
./bin/qiezi
```

纯后端开发和测试可直接执行 `go run ./cmd/qiezi` 和 `go test ./...`，无需构建前端。构建前端后可用 `go test -tags frontend ./...` 验证内嵌资源。测试需要本机独立的 `qiezi_test`，见 [Go 服务说明](cmd/qiezi/README.md)。

## 构建镜像

使用 Docker BuildKit 从源码构建，无需先执行本地构建脚本。构建阶段使用构建机架构，支持交叉编译 linux/amd64 和 linux/arm64。

```sh
docker build -t qiezi:local .
```

以下两种方式任选其一，同一数据库只运行一个服务实例。

### Docker

```sh
docker run -d --name qiezi --stop-timeout 60 -p 8080:8080 \
  -e DATABASE_URL -e PUBLIC_URL -e SITE_KEY qiezi:local
```

修改配置后执行 `docker stop qiezi` 和 `docker rm qiezi`，再用新环境变量执行上面的启动命令。

### Docker Compose

```sh
docker compose up -d --wait
```

默认使用上面构建的 `qiezi:local`，可用 `QIEZI_IMAGE` 指定其他镜像，用 `QIEZI_PORT` 修改宿主端口。更换部署地址或数据库凭证后重新执行 `docker compose up -d --wait` 即可，无需重建镜像。停止用 `docker compose down`。

## 验证和升级

首次启动自动初始化空库。升级前备份数据库，正常停止旧实例后再启动新版本。服务会逐版升级受支持的 PostgreSQL 结构并恢复当日去重记录。旧 MySQL 数据请按[停机迁移说明](cmd/qiezi-migrate/README.md)单独处理。

```sh
curl -i http://localhost:8080/health
curl -fsS http://localhost:8080/qiezi/api/config
curl -fsS http://localhost:8080/qiezijs/1.0/qiezi_statistic.min.js
```

恢复期间所有请求返回 503 和 `recovering`。健康检查返回 200 和 `ready` 后，访问 [官网](http://localhost:8080/) 或 [管理页](http://localhost:8080/manage/)，按[接入教程](qiezi_front/README.md)验证计数。

正常停止时服务先处理在途请求并保存剩余统计。示例给容器 60 秒退出，若数据库不可用，请先恢复数据库或延长停止等待时间。超时强杀可能丢失上次成功保存后的访问。

## GitHub Actions 验证与发布

[验证与发布镜像](.github/workflows/images.yml) 在 GitHub 仓库运行。仅向 Gitea 推送不会触发此流程。

1. 在 GitHub 启用 Actions，允许发布任务使用内置 `GITHUB_TOKEN` 写入 Packages。若 GHCR 已有同名包，为此仓库授予该包的写入权限。
2. 在 Settings → Environments 创建 `release`，限制部署来源为受保护的 `main` 分支和受信任的 `v*` 标签，按需配置审批。将有权拉取和推送 `az3/qiezi` 的阿里云仓库用户名与登录密码存为该环境的 Secrets `ACR_USERNAME`、`ACR_PASSWORD`。保护能创建发布标签及修改工作流的权限。
3. PR 和 `main` 推送只做验证。验证任务只有源码读取权限，执行前端类型检查、网页与 Go 集成构建、带竞态检测的 Go 测试（临时 PostgreSQL 18 的 `qiezi_test` 和 MySQL 8.0）以及双架构镜像构建。
4. 正式发布时向 GitHub 推送版本标签（如 `v1.2.3`），或在 Actions → 验证与发布镜像 → Run workflow 选择 `main`，输入版本号。手动发布使用所选提交，不创建 Git 标签。版本号保留小写 `v` 前缀，之后为 1 至 127 个英文字母、数字、点、下划线或短横线。每次发布都会更新 `latest`，请使用新版本号，避免并发发版。

只有验证通过的发布请求会进入 `release` 环境。发布任务校验 OCI 归档的 SHA-256，用同一份归档依次发布至 `ghcr.io/<小写 owner>/<小写 repository>` 和 `registry.cn-hangzhou.aliyuncs.com/az3/qiezi`。两端的版本索引均须与构建索引逐字节一致。按子清单摘要从各仓库拉取并运行 linux/amd64 和 linux/arm64（QEMU），每次使用独立 PostgreSQL 18 容器内的 `qiezi_test.smoke` schema。检查 `/health`、首页及其 JS、管理页、两份 1.0 统计脚本和配置 API。四组检查通过后才更新两端 `latest`，再回读并比对全部四个标签。

在运行的 Summary 查看标签、索引和架构摘要及运行验收结果。任一步失败都不能视为发布完成。跨仓库更新无法原子回滚，失败时先核查已写入的标签。修复权限或网络后，可在验证制品保留期（3 天）内重跑失败的发布任务，复用原制品。重跑前确认没有更新版本发布，以免覆盖 `latest`。
