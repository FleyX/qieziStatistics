# 从 Java 版迁移到 Go 版

**只有 `v2.0.0` 支持旧版 MySQL 数据导入和独立核验。** 后续版本不再提供或维护 `qiezi-migrate`。请勿使用 `latest` 或当前分支执行迁移。

1. 备份旧配置、MySQL 和 Redis。按 [v2.0.0 停机迁移与核验指南](https://github.com/FleyX/qieziStatistics/blob/v2.0.0/cmd/qiezi-migrate/README.md) 检查源表并用备份副本演练。工具只支持已完成 V2 的表结构。若日表仍使用 `dateNum`，请暂停迁移，避免直接运行会删除旧日表的 V2 脚本。
2. 使用固定的 `v2.0.0` 镜像，或从 Git 标签 `v2.0.0` 构建。按指南停写，将数据导入独立的 PostgreSQL 18 空库，再用同一版本执行 `-verify`。核验失败时保持停机，按指南排查。
3. 核验通过后，启动 `v2.0.0` 服务并检查旧凭证、统计和下载。备份 PostgreSQL，再按[停机与升级](../../deploy.md#停机与升级)升级到目标版本。

已使用 Go 版和 PostgreSQL 的部署可直接按正常流程升级，无需重新导入。
