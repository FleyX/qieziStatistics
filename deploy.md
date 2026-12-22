# 单实例部署茄子统计

准备一个容器可访问的 PostgreSQL 18 空库，账号需有建表和读写权限。每个库只运行一个实例。**旧版 MySQL 导入和核验仅在 [`v2.0.0`](cmd/qiezi-migrate/README.md) 提供。** 后续版本不再维护该工具。请先使用固定的 `v2.0.0` 迁移并核验，再升级到目标版本，勿用 `latest` 迁移。

1. 在独立部署目录下载 [Compose 文件](docker-compose.yml)，执行 `umask 077 && curl -fLO https://raw.githubusercontent.com/FleyX/qieziStatistics/v2.0.0/docker-compose.yml`。已有配置请先备份，避免覆盖。
2. 编辑 `docker-compose.yml` 中的 `DATABASE_URL`。默认信任代理转发的访客 IP。**若客户端直连服务**，请在 `environment` 下增加 `BEHIND_PROXY: "false"`，防止伪造 IP 影响 UV。使用[反向代理](#反向代理)时只允许代理访问后端。
3. 执行 `docker compose up -d --wait`，打开 [本机首页](http://127.0.0.1:13433/) 或访问服务器的 13433 端口。

## 数据库与配置

容器内的 `localhost` 指向容器自身。连接串中的用户名和密码需要 URL 百分号编码，特别是 `@`、`$`、`#` 等字符。示例的 `sslmode=verify-full` 要求数据库证书受信任且匹配域名。配置含有密码，请限制文件权限，不要提交到版本库。

如需建库，可由管理员在 PostgreSQL 18 的 `psql` 中执行以下命令。

```sql
CREATE ROLE qiezi LOGIN;
\password qiezi
CREATE DATABASE qiezi OWNER qiezi;
```

## 高级配置

按需在 Compose 的 `environment` 中与 `DATABASE_URL` 并列添加设置。修改后重新执行 `docker compose up -d --wait`。网页根据浏览器当前地址生成接入示例，请从正式域名访问。服务每 30 秒尝试保存一次统计数据。

| 变量 | 默认值 | 用途 |
| --- | --- | --- |
| `BEHIND_PROXY` | `"true"` | 读取代理转发的访客 IP，直接对外提供服务时设为 `"false"` |
| `SITE_KEY` | 空 | 在官网和管理页展示本站统计，填写公开 Key，切勿填写 Secret |
| `REGISTRATION_ENABLED` | `"true"` | 设为 `"false"` 关闭新注册，不影响已有站点 |
| `STATISTICS_TIMEZONE` | `Asia/Shanghai` | 按当地零点划分统计日，旧版迁移时与原服务保持一致 |

## 反向代理

默认取最后一个 `X-Forwarded-For` 地址，缺失或无效时使用连接来源 IP。**必须阻止外部绕过代理直连后端**，否则访客可以自行填写该头。同机 Nginx 直接面向访客时，将 Compose 端口映射改为 `"127.0.0.1:13433:13433"`，在 HTTPS 站点中配置以下内容。

```nginx
location / {
    proxy_pass http://127.0.0.1:13433;
    proxy_set_header Host $host;
    proxy_set_header X-Forwarded-For $remote_addr;
    proxy_cache off;
    access_log off;
}
```

若前面还有 CDN 或其他代理，最后一层代理须先根据可信上游还原访客 IP，再覆盖该头，避免把上一层代理计为访客。下载 URL 含 Secret，检查各层日志脱敏。用不同出口 IP 验证 UV，并检查同一出口修改转发头不会增加 UV。

## 验证

```sh
docker compose logs qiezi
curl -fsS http://127.0.0.1:13433/health
```

恢复期间返回 503 和 `recovering`，就绪后返回 200 和 `ready`。若启动失败，检查数据库地址、证书和权限。

## 源码构建与 Docker

在源码根目录执行 `docker build -t qiezi:local .`，将部署目录中的 Compose 镜像改为 `qiezi:local`。不使用 Compose 时可在 Bash 中运行以下命令。

```bash
read -rs -p 'DATABASE_URL ' DATABASE_URL && echo
export DATABASE_URL
docker run -d --name qiezi --restart unless-stopped --stop-timeout 60 \
  -p 13433:13433 -e DATABASE_URL -e BEHIND_PROXY=false qiezi:local
unset DATABASE_URL
```

## 停机与升级

若已部署早期的 `v2.0.0`，请先保存原镜像 ID 和配置，按新版 Compose 重新填写连接串和可选设置，修改代理上游端口为 `13433`。同名标签不会自动刷新，停止原服务后执行 `docker compose pull qiezi` 和 `docker compose up -d --wait`。已有 PostgreSQL 数据无需再次导入。

1. 记录当前镜像、配置、统计时区及样本计数。暂停入口，检查保存日志和数据库可用性，正常停止旧实例，确认成功退出后备份 PostgreSQL（如使用 `pg_dump -Fc`）并验证可恢复性。
2. 构建新镜像或选用已发布的固定版本，沿用原数据库、时区和公开地址。按上述方式只启动一个实例。服务自动初始化空库或按版本升级受支持的 PostgreSQL 表并恢复当日去重。不要手动修改 `schema_migrations`。
3. 等待就绪，用[只读访问](docs/api.md#访问统计)和 Excel 比对历史数据，再开放流量。同日原 IP 重访同一路径只增加 PV。升级失败时保留日志，停止新实例，使用备份恢复匹配旧版本的库和配置再回退。放流后须先另行保存和核对新增数据。

正常停机收到 SIGTERM 后，服务等待在途请求完成并重试保存直至成功。Docker 和 Compose 示例给出 60 秒宽限期。若数据库故障或积压较多，应先恢复写入或延长宽限期，避免超时强杀。**异常退出可能丢失上次成功保存后的全部未写入访问和相应去重状态**。默认每 30 秒尝试一次保存，故障期间可能远超 30 秒。健康检查表示可以在内存计数，仍需监控保存失败和内存占用。

## 本地构建双架构制品

只需宿主机架构时用上面的 `docker build` 即可。需要在发布前检查两种架构时，使用支持多平台和 OCI 导出的 Buildx 构建器。以下命令只生成本地归档，不会推送。

```sh
mkdir -p bin
docker buildx build --platform linux/amd64,linux/arm64 --provenance=false \
  --output type=oci,dest=bin/image.tar .
```

## GitHub Actions 验证与发布

[验证与发布镜像](.github/workflows/images.yml) 在 GitHub 仓库运行。通过 Gitea 同步时，先确认 GitHub 的 `main` 已包含目标提交，再核对版本标签指向该提交，且 Actions 中出现对应标签与提交的 push 运行。任一项缺失时暂停发布。

1. 在 GitHub 启用 Actions，允许发布任务使用内置 `GITHUB_TOKEN` 写入 Packages。若 GHCR 已有同名包，为此仓库授予该包的写入权限。
2. 在 Settings → Environments 创建 `release`，限制来源为受信任的 `v*` 标签，按需配置审批。仅在允许从 `main` 手动发布 GHCR 时才将该分支加入允许列表。阿里云凭据仅保存在本地 Docker 登录配置中。
3. PR、`dev` 和 `main` 推送只验证，包含前端类型检查与构建、带竞态检测的 Go 测试、PostgreSQL 18 结构升级测试、双架构构建。
4. 正式发布使用已合入 GitHub `main` 的版本标签（如 `v2.1.0`）。工作流校验 OCI 制品摘要后推送 GHCR 版本标签，回读索引并按摘要分别运行 linux/amd64 和 linux/arm64（QEMU）。两个架构的健康检查、网页、两份 SDK 和配置 API 均通过后，才更新 GHCR 的 `latest`，再核对两个标签。手动运行只处理 GHCR。

### 本地发布阿里云镜像

维护者使用本地发布脚本协调两个仓库。准备 Git、Python 3.11+、已认证的 GitHub CLI、支持多平台 OCI 导出的 Docker Buildx 和 `regctl`，用 `docker login registry.cn-hangzhou.aliyuncs.com` 登录有权读写 `az3/qiezi` 的账号。个人脚本、配置和断点记录位于未纳入 Git 的 `local/` 目录。

标签工作流启动后，本地从同一提交导出源码，使用相同 Dockerfile 交叉构建 linux/amd64 和 linux/arm64。应用测试和运行验收全部由 Actions 执行。本地只检查镜像结构和摘要，无需 QEMU，也无需下载 GHCR 镜像或 Actions 构建制品。只有标签工作流成功后，本地才向 `registry.cn-hangzhou.aliyuncs.com/az3/qiezi` 推送版本标签，回读确认后按摘要更新 `latest`。两次构建的摘要可能不同，各自核对。双端完成后才创建 GitHub Release，自动部署以阿里云索引和目标架构摘要为准。

两个仓库的更新不具备原子性。阿里云发布失败时，GHCR 的 `latest` 可能已更新。保留本地 OCI 目录和发布记录，核实远端状态后从原版本继续。遇到版本摘要冲突或 `latest` 被其他发布改写时，先排查冲突。若 GitHub 发布任务失败，可在制品保留期（3 天）内重跑原标签事件的失败任务。避免多个版本同时发布。
