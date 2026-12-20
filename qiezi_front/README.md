# 茄子统计前端

## 接入网站

1. 打开茄子统计首页的「立即接入」，输入网站名、域名和验证码。看不清时点击「换一张」。如果部署者已关闭注册，已有站点仍可继续使用。
2. 保存站点 Key 和站点 Secret。站点 Key 用于网页统计。站点 Secret 用于下载，离开成功页后无法重新查看，请勿放到网页上。
3. 复制注册成功页的代码，粘贴到需要计数的网页底部，在 `</body>` 之前加载一次。已有站点也可以复制首页示例，将 `YOUR_KEY` 替换为站点 Key。保留示例中的服务地址和元素 ID。
4. 打开该网页，确认显示本页访问量。刷新一次，页面和站点各增加一次 PV。同一 IP 在同一统计日重复访问同一页面，页面和站点都只增加一次 UV。
5. 进入「数据下载」，填写站点 Key 和站点 Secret，点击「下载 Excel」。工作簿包含站点数据、站点日数据和页面数据。

统计脚本按路径区分页面。若未显示数字，请检查站点 Key、脚本地址和统计服务地址。HTTPS 网页应使用 HTTPS 服务地址。更多配置见 [Go 服务与 SDK](../cmd/qiezi/README.md)。

## 开发与构建

使用 Node.js 22.12+ 和 npm。在本目录运行以下命令。

```sh
npm ci
npm run dev
```

开发服务器将 `/qiezi/api` 和 `/qiezijs` 转发至本机 Go 服务，默认地址为 `http://127.0.0.1:8080`。开发时可通过 `QIEZI_BACKEND` 指向其他本地端口。生产页面从同源的 `GET /qiezi/api/config` 读取[公开配置](../cmd/qiezi/README.md)，无需把部署地址或凭证写入构建环境。

执行 `npm run check` 检查类型，执行 `npm run build` 检查类型并生成 `dist/`。将产物部署在根路径，`/`、`/manage`、`/manage/` 和 `/manage/index.html` 使用同一入口 HTML，静态资源按原路径提供。管理页沿用 `/manage/#/application/sign` 和 `/manage/#/download`。统计脚本由 Go 的 `internal/sdk` 提供。

## 浏览器联调

先构建前端，按 [Go 服务说明](../cmd/qiezi/README.md) 准备本机 PostgreSQL 18 的 `qiezi_test`。在仓库根目录执行以下命令，Playwright 独立安装，无需加入前端依赖。

```sh
deps=$(mktemp -d)
npm install --prefix "$deps" playwright@1.64.1
"$deps/node_modules/.bin/playwright" install chromium
NODE_PATH="$deps/node_modules" QIEZI_FRONTEND_TEST=1 go test -race -count=1 -run TestFrontend -v ./internal/sites
```

两个视口分别使用随机 schema，浏览器只放行本次测试创建的本机服务。测试通过临时文件读取测试进程中的验证码，实际注册、访问、校验和下载均走原接口。最后读取 Excel，比对三个工作表中的计数。
