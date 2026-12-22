# 单实例部署茄子统计

同一个 Go 进程在 8080 端口提供官网、管理页、JS SDK 1.0 和 API。只需外部 PostgreSQL 18。镜像内没有数据库，直接访问无需 Nginx。**同一个库只运行一个服务实例**，Docker 与 Compose 任选其一。

**从 Java 版升级时，仅 `v2.0.0` 支持旧版 MySQL 数据的导入和核验。** 后续版本不再提供或维护迁移工具。请先在仓库外备份原配置和数据，按[迁移指南](cmd/qiezi-migrate/README.md)使用固定版本 `v2.0.0` 完成迁移和核验，再按[停机与升级](#停机与升级)升级到目标版本。不要使用 `latest` 迁移或沿用旧版环境文件。

以下步骤适用于从当前源码构建的新部署。

## 准备数据库和镜像

1. 安装支持 BuildKit 的 Docker，使用 Compose 时安装支持 `up --wait` 的 Compose 插件。无需在宿主机安装 Go 或 Node.js。
2. 在 PostgreSQL 18 上准备独立的空库和服务账号。例如管理员在 `psql` 中执行下列命令，交互设置新密码。允许服务所在网络连接，服务账号须有目标 schema 的建表、升级和读写权限。

```sql
CREATE ROLE qiezi LOGIN;
\password qiezi
CREATE DATABASE qiezi OWNER qiezi;
```

在仓库根目录构建镜像并创建仅本机使用的配置文件。已有 `.env` 时先核对内容再编辑，避免覆写。

```sh
docker build -t qiezi:local .
umask 077
cp -n .env.example .env
```

编辑 `.env`，将 `DATABASE_URL` 改成容器可达的地址。容器内的 `localhost` 指向自身。用户名和密码做 URL 百分号编码。示例使用受系统信任的证书，数据库域名须匹配证书。不要提交凭证。若用密钥管理服务，直接注入对应环境变量。

```ini
DATABASE_URL=postgres://qiezi:CHANGE_ME@db.example.org:5432/qiezi?sslmode=verify-full
```

首次可保留其余[示例设置](.env.example)。`PUBLIC_URL` 为空时网页使用浏览器当前来源。对外发布时可指定如 `https://stats.example.org`，不带路径。若要显示官网和管理页自身的访问量，先注册站点，再将公开 Key 写入 `SITE_KEY`，切勿填入 Secret。私有部署可在注册完成后设置 `REGISTRATION_ENABLED=false`。见[完整配置与默认值](cmd/qiezi/README.md)。

## Docker

```sh
docker run -d --name qiezi --stop-timeout 60 -p 127.0.0.1:8080:8080 \
  --env-file .env qiezi:local
docker logs qiezi
```

修改配置后执行 `docker stop qiezi`，确认正常保存并退出后 `docker rm qiezi`，再运行上面的启动命令。单纯 restart 不会重新读取文件。

## Docker Compose

```sh
docker compose up -d --wait
docker compose ps
docker compose logs qiezi
```

[Compose 文件](docker-compose.yml)通过 `.env` 插值，当前 shell 同名变量优先。镜像默认 `qiezi:local`，用 `QIEZI_IMAGE` 覆盖。宿主端口 `QIEZI_PORT` 默认 `8080`（所有接口），示例明确设为 `127.0.0.1:8080`，仅供本机或同机代理访问。两个变量只控制 Compose。保持容器内端口 8080。更新配置后重新执行 `docker compose up -d --wait`，无需重建镜像。停止用 `docker compose down`。

## 验证

```sh
curl -i http://127.0.0.1:8080/health
curl -fsS http://127.0.0.1:8080/qiezi/api/config
curl -fsS http://127.0.0.1:8080/qiezijs/1.0/qiezi_statistic.min.js
```

初始化和恢复期间返回 503 和 `recovering`，完成后健康检查返回 200 和 `ready`。若进程退出，查看日志，检查数据库地址、证书、权限和配置格式。打开[首页](http://127.0.0.1:8080/)与[管理页](http://127.0.0.1:8080/manage/)，按[接入教程](qiezi_front/README.md#接入网站)注册、刷新计数并下载工作簿。改变宿主端口后同步调整验证地址。

## 反向代理

可选。以下为同机 Nginx 直接面向访客的 HTTPS 配置，放入 `http` 块内。替换域名和证书路径，执行 `nginx -t` 通过后重载。保留根路径和查询参数，禁用接口缓存；下载 URL 含 Secret，应同时检查上游、错误日志和监控的脱敏策略。

```nginx
server {
    listen 443 ssl;
    server_name stats.example.org;
    ssl_certificate /etc/nginx/fullchain.pem;
    ssl_certificate_key /etc/nginx/key.pem;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_cache off;
        access_log off;
    }
}
```

将 `TRUSTED_PROXIES` 设为 **Go 实际看到的代理对端** 的 CIDR。例如代理和服务直接通过回环通信时填 `127.0.0.1/32`。经过容器端口映射时可能看到网桥网关，请按实际网络确认，并限制直连来源。不要信任所有地址。若存在多层代理，最外层覆盖来访者自带的转发头，内层逐跳追加真实对端 IP，配置所有可信跳点。用两个不同出口 IP 访问同一示例页面，确认各计一个 UV；同一出口修改客户端转发头不应增加 UV。

## 停机与升级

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
