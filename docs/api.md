# HTTP API

以服务根地址为起点。注册、校验的 POST 请求发送 `Content-Type: application/json`，请求体最多 16 KiB。查询参数分别做 URL 编码。恢复期间所有路径均可返回 HTTP 503 和文本 `recovering`。业务错误即使 HTTP 200 也会返回 `{"code":0,"message":"…"}`，调用方需检查响应类型和内容。

## 健康与网页配置

| 请求 | 就绪时的响应示例 |
| --- | --- |
| `GET /health` | HTTP 200，纯文本 `ready` |
| `GET /qiezi/api/config` | `{"registrationEnabled":true,"publicUrl":"","siteKey":""}` |

配置接口直接返回公开字段。网页同源请求管理接口，跨站统计使用[JS SDK](../qiezi_front/README.md)和 JSONP。

## 注册与下载

以下路径均加前缀 `/qiezi/api`。表中 Key、Secret 和验证码仅作示例。

| 请求 | 输入 | 成功响应 |
| --- | --- | --- |
| `GET /captcha/sign` | 无，刷新时重新请求 | `{"code":1,"data":"…"}`，data 为 PNG 的 Base64，显示时加 `data:image/png;base64,` |
| `POST /application/sign` | `{"name":"示例","host":"blog.example.org","code":"Ab123"}` | `{"code":1,"data":{"key":"KEY","secret":"SECRET"}}` |
| `POST /application/check` | `{"key":"KEY","secret":"SECRET"}` | `{"code":1,"data":true}`，不匹配时 data 为 false |
| `GET /application/download` | 查询参数 `key` 和 `secret` | Excel 附件（.xlsx），见[三张工作表](../qiezi_front/README.md#下载-excel) |

网站名、域名均必填，各最多 100 字符。验证码区分大小写，五分钟有效，成功匹配即消耗，重启清空。注册被拒时可能收到「验证码错误」或「注册已关闭」。校验接口缺参数会返回「key不能为空」或「secret不能为空」。下载凭证错误返回 `{"code":0,"message":"key,secret不存在"}`。数据库访问或保存失败可能返回「系统异常，请稍后重试」。

下载接口沿用查询参数传递 Secret，务必通过 HTTPS，代理与监控应避免记录包含凭证的 URL、请求体和响应体。先检查响应类型，再保存文件。

## 访问统计

`GET /qiezi/api/application/visit` 返回 JavaScript。以下命令只读，替换 Key 后可用于迁移核验。

```sh
curl -fsSG http://127.0.0.1:8080/qiezi/api/application/visit \
  --data-urlencode 'callBack=showStats' \
  --data-urlencode 'key=YOUR_KEY' \
  --data-urlencode 'path=/post' \
  --data-urlencode 'notAdd=true'
```

| 参数 | 约定 |
| --- | --- |
| `callBack` | 必填，大小写如左。支持 ASCII 字母、下划线、美元符号开头的标识符，后续可有数字，可用点分隔多段 |
| `key` | 必填，公开的站点 Key |
| `path` | 必填，传入浏览器的 pathname，忽略查询和片段 |
| `notAdd` | `true/on/yes/1` 只读；省略、空值、`false/off/no/0/undefined` 计数。HEAD 不计数 |

成功时响应在 try/catch 中调用指定函数，例如 `showStats({"totalPv":3,"totalUv":1,"pagePv":2,"pageUv":1})`。依次为站点累计 PV、站点累计 UV、页面累计 PV、页面累计 UV。计数请求包含本次访问，只读请求对未访问过的页面返回两个页面零值。

命中旧版爬虫名单（如 Googlebot、Bingbot）返回空响应。无效站点返回 `{"code":0,"message":"key无效:YOUR_KEY"}`。缺少必填参数返回对应字段错误，非法回调或非法布尔值返回系统异常。上述请求均不增加统计。自定义 JSONP 展示时，先定义回调，再以脚本标签加载接口，同一访问不要同时加载 SDK 计数。
