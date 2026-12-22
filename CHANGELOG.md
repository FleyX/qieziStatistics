# 版本记录

## 未发布

- 移除旧版 MySQL 迁移工具及其专用依赖和测试，后续版本不再维护。Java 版用户请先按[迁移指南](cmd/qiezi-migrate/README.md)使用固定版本 `v2.0.0` 导入并核验，再升级到目标版本。PostgreSQL 结构自动升级不受影响。

## v2.0.0

- 重新发布同名镜像，宿主机和容器端口统一为 `13433`。已有部署请备份配置和数据库，按新版 Compose 填写 `DATABASE_URL`，执行 `docker compose pull qiezi` 后重建容器。原环境文件不再使用。
- 代理模式默认开启，取 `X-Forwarded-For` 最右侧地址。直连请设 `BEHIND_PROXY=false`。网页自动使用当前来源，保存周期固定为 30 秒。
- GitHub Actions 负责测试和 GHCR 发布，阿里云双架构镜像由本地从同一提交独立构建。两个仓库分别校验摘要。
- 茄子统计以 Go 重写，单个镜像内置 Vue 3 官网、管理、注册和下载页面。每个数据库只运行一个实例，外部仅需 PostgreSQL 18。旧版部署配置不兼容，请按[部署指南](https://github.com/FleyX/qieziStatistics/blob/v2.0.0/deploy.md)重新配置。
- 保留原版和压缩版 JS SDK 1.0、JSONP、站点凭证和三张 Excel 表。站点和页面的 PV、UV 默认每 30 秒批量保存，正常停机时写入剩余增量，重启后恢复当天去重状态。
- 从 Java 版升级前，请备份旧数据和配置，保留旧服务、MySQL 和 Redis。按[迁移指南](https://github.com/FleyX/qieziStatistics/blob/v2.0.0/cmd/qiezi-migrate/README.md)停机，用镜像内的 `/qiezi-migrate` 导入空库，再用 `-verify` 独立核验。旧 Redis 的去重记录不会迁移，建议按原统计时区在零点前停写、零点后切换，避免当天 UV 重复计数。
- 恢复流量前如需回退，停止新服务并恢复旧服务和原入口。恢复流量后两库不再同步，回退前须先停写、备份并核对新增记录。

## 历史版本 · Java

旧版基于 Java、MySQL 和 Redis。重构前的源码可用 `git log -- qieziBackend` 追溯，重构前快照为 `f0388df`。迁移前请备份原数据与配置，不要将历史配置用于新部署。
