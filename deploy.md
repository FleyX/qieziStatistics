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
