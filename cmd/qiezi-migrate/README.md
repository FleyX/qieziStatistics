# 从旧版 MySQL 停机迁移到 PostgreSQL 18

本工具只做一次全量导入，另有只读复核模式。适用于 Java 版执行完 V2 后的 MySQL 8 InnoDB 表。若仍是 `dateNum` 旧结构，先保留完整备份并另行评估转换，**不要为迁移直接执行会删除旧日表的 V2 脚本**。

## 1. 准备与停机

1. 仅使用 [部署指南](../../deploy.md) 中固定的 `v2.0.0` 镜像或从该标签构建，后续版本不再提供和维护迁移工具。该版本镜像同时包含 `/qiezi` 和 `/qiezi-migrate`。不使用容器时，在仓库根目录用 Go 1.25 或更高版本构建 `go build -o bin/qiezi-migrate ./cmd/qiezi-migrate`。先用备份副本演练，估算全表扫描、排序、写入、复核的时间及 PostgreSQL 数据和 WAL 空间。
2. 为导入准备独立的 PostgreSQL 18 空库和可建表、修改表的库所有者。MySQL 账号只授予下列四表的 SELECT 权限。使用受保护的连接，按环境配置 TLS。不要把连接串提交到版本库。
3. 核对旧 JVM 的统计时区，将新服务的 `STATISTICS_TIMEZONE` 设为相同时区（默认 `Asia/Shanghai`）。建议在**统计时区零点前停写，过零点后切换**。不读取旧 Redis，无法恢复旧服务当天已见过的 IP。白天切换，同一 IP 当天再次访问，站点和页面可能各多计一次 UV。此例外只适用于旧版迁移。
4. 暂停访问和注册入口，等旧服务异步写入完成，再停止所有旧实例并备份 MySQL。保留旧服务、数据库和原 Redis 供回退。核对源表记录数已稳定，整个导入和复核期间保持两端服务停机。

## 2. 导入与复核

必须显式提供两条连接串，不沿用服务的开发库默认值。MySQL 按 `reader:密码@tcp(mysql主机:3306)/qiezi?charset=utf8mb4` 格式填写，PostgreSQL 按 `postgres://用户名:密码@pg主机:5432/新库` 格式填写，URL 中的特殊字符需要百分号编码。Compose 使用 `docker-compose.yml` 中已有的 `DATABASE_URL`，MySQL 连接信息通过隐藏输入传入临时容器，不写入命令参数。

### Docker Compose

在含 `docker-compose.yml` 的部署目录执行。使用发布镜像时先执行 `docker compose pull qiezi` 获取重新发布的版本。正式 `qiezi` 服务必须保持停止，两个临时容器会使用同一镜像和 Compose 配置，退出后自动删除。

```bash
umask 077
read -rs -p 'MYSQL_DSN ' MYSQL_DSN && echo
export MYSQL_DSN
docker compose run --rm --no-deps -T -e MYSQL_DSN \
  --entrypoint /qiezi-migrate qiezi > import.log 2>&1 &&
docker compose run --rm --no-deps -T -e MYSQL_DSN \
  --entrypoint /qiezi-migrate qiezi -verify > verify.log 2>&1
status=$?
unset MYSQL_DSN
echo "退出码 $status"
```

### Docker

```bash
umask 077
read -rs -p 'MYSQL_DSN ' MYSQL_DSN && echo
read -rs -p 'DATABASE_URL ' DATABASE_URL && echo
export MYSQL_DSN DATABASE_URL
docker run --rm -e DATABASE_URL -e MYSQL_DSN \
  --entrypoint /qiezi-migrate registry.cn-hangzhou.aliyuncs.com/az3/qiezi:v2.0.0 > import.log 2>&1 &&
docker run --rm -e DATABASE_URL -e MYSQL_DSN \
  --entrypoint /qiezi-migrate registry.cn-hangzhou.aliyuncs.com/az3/qiezi:v2.0.0 -verify > verify.log 2>&1
status=$?
unset MYSQL_DSN DATABASE_URL
echo "退出码 $status"
```

### 直接运行二进制

```bash
umask 077
read -rs -p 'MYSQL_DSN ' MYSQL_DSN && echo
read -rs -p 'DATABASE_URL ' DATABASE_URL && echo
export MYSQL_DSN DATABASE_URL
./bin/qiezi-migrate > import.log 2>&1 && ./bin/qiezi-migrate -verify > verify.log 2>&1
status=$?
unset MYSQL_DSN
echo "退出码 $status"
```

检查本次退出码和日志。导入失败会跳过复核，注意不要误读旧日志。两步均应退出 0，四项差异均为 0，并分别在末尾出现「迁移成功，数据已提交」「核验成功」。复核也可独立执行：容器方式只执行上述带 `-verify` 的第二条命令，源码方式运行 `./bin/qiezi-migrate -verify`，两端均为只读。开始接收新数据后，目标自然会与旧快照不同。

| MySQL | PostgreSQL | 核对内容（每项均含记录数、PV、UV 合计及逐行值） |
| --- | --- | --- |
| host | sites | 站点 ID、Key、Secret、名称、域名 |
| detail_page | pages | 页面 ID、所属站点 ID、原始 pathname |
| host_day | site_daily | 站点 ID、统计日 |
| detail_page_day | page_daily | 页面 ID、统计日 |

日表按关联 ID 和 `dayNum`（YYYYMMDD）对应，日期不做时区换算，无引用的日表自增 ID 不复制。各维度以源记录为准，早期累计值可能包含没有日明细的访问，工具不会用日表重算累计值。不同页面的 UV 也不能简单相加得到站点 UV。

导入先检查源端引用和重复路径，自动初始化 PostgreSQL 结构，再锁表检查目标为空。通过 COPY 流式写入，保留站点和页面 ID，调整站点自增序列。工具在同一个 MySQL 只读快照内重新读取四张表，逐行与目标比较，全部匹配才提交数据事务。已存在业务记录或非空保存批次时拒绝导入。独立复核也逐行比较，凭证差异只显示字段名。

## 3. 处理失败与切换

- 非零退出或缺少成功结尾时保持停机。根据报告中每表的差异数、首个异常 ID、日期及字段排查。重复路径按同站点、路径字节完全一致判定。孤立引用、重复页面、非 pathname、非法日期、负数或 UV 大于 PV 等会阻止导入。不要自动合并或丢弃记录，先在备份副本上确认修复方案。
- 核验失败会回滚本次数据写入，初始化的表结构可以保留。若提交时断线导致结果不确定，先用 `-verify` 复核。切勿清空已有库或强行重复导入，必要时换新空库重试。
- 通过后用相同的 `DATABASE_URL` 启动一个 [Go 服务](../qiezi/README.md)。等 `/health` 返回 200 和 `ready`，在放流前用旧 Key 和已知路径调用 [`visit`](../../docs/api.md#访问统计)（`notAdd=true`），用原凭证校验并下载 Excel，与停机前记录比对。保留原脚本和 API 地址，切换反向代理后观察新访问是否在原值上累计。
- 放流前若需回退，停掉新服务，恢复旧服务和原入口。放流后两库不再同步，直接切回会遗漏新访问，须先停写、备份并单独核对新增记录。

## 回归测试

准备本地 PostgreSQL 18 的 `qiezi_test` 及 Docker。测试自行启动临时 `mysql:8.0` 容器，仅绑定回环随机端口。使用合成的 V2 样本和随机 PostgreSQL schema，忽略外部数据库连接串，结束后清理。

```sh
QIEZI_MYSQL_TEST=1 go test -race -count=1 ./cmd/qiezi-migrate
```

按 [完整回归说明](../../CONTRIBUTING.md#完整回归) 准备 Node.js、Playwright、Chromium 和 `NODE_PATH`，同时设置 `QIEZI_BROWSER_TEST=1` 可在浏览器中用两版原脚本检查迁移后计数。
