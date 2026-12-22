# 开发与测试

首次构建见 [README](../README.md#本地运行)。

## 浏览演示

- **离线文件**　用浏览器打开 `dist/demo/index.html`。整个 `dist/demo/` 文件夹可复制到断网设备。登录页、价格设置和提醒偏好在此模式下提供只读预览。
- **本地 Go 服务**　在没有配置车主和开发者应用的环境中运行 `go run ./cmd/site`，打开 [本地演示](http://127.0.0.1:8080/demo/)。`/demo/` 只提供本版本的静态文件。此配置下服务不会打开私库，登录入口显示开发者应用未启用。

也可以用普通静态文件服务器托管 `dist/` 浏览演示。受会话保护的页面和表单由 Go 服务提供。

## 公开部署的构建选项

| 环境变量 | 作用 |
| --- | --- |
| `SITE_HOME_URL` | 页脚的“返回主页”链接 |
| `SITE_ICP` | 页脚的备案号 |
| `SITE_CARS` | 只打包列出的车模，用逗号分隔；必须包含示例数据里的 `vehicle.model` |

## 运行本地验收

在仓库根目录执行。测试自行创建临时 SQLite 库、随机密钥和本地 HTTPS 模拟身份服务，使用回环地址完成授权和令牌轮换，无需特斯拉账号或开发者凭据。

```sh
go test -count=1 ./...
```

如需单独检查实际发布文件，先生成 `dist/demo/` 再运行以下命令。

```sh
npm run build --prefix web
go test -count=1 -v -run '^TestBuiltDemoIsolation$' ./internal/site
```

这项检查比对访客与登录车主收到的十个 HTML 和全部静态资源，覆盖缓存重验证、退出后的旧 Cookie 和三种业务导出。私库中的地点标记应只出现在获准的历史与业务导出，刷新令牌标记在所有响应中均应缺席。全新检出尚无构建产物时，`TestPublicIsolation` 仍会用测试文件运行相同的隔离检查。

## 离线事件回放

`cmd/ingest` 从文件或标准输入读取 JSON 数组。每个文件是一批，最多 8 MiB。程序在一个 SQLite 事务里保存这批事件、更新受影响的活动和历史。若后续文件有误，之前已提交的批次仍可安全重放。命令只访问本地文件和数据库。

在 PowerShell 中可用以下命令建立一次性测试私库。保留同一个会话中的路径、车主标识和密钥即可重复运行最后一行。

```powershell
$env:PRIVATE_DB_PATH = Join-Path ([IO.Path]::GetTempPath()) ("paper-" + [guid]::NewGuid() + ".sqlite")
$env:TESLA_OWNER_ISSUER = 'https://offline.example.com'
$env:TESLA_OWNER_SUB = 'fixture-driver'
$env:TESLA_VEHICLE_ID = 'demo-paper-car'
$bytes = New-Object byte[] 32
$rng = [Security.Cryptography.RandomNumberGenerator]::Create()
$rng.GetBytes($bytes)
$rng.Dispose()
$env:TOKEN_ENCRYPTION_KEY = [Convert]::ToBase64String($bytes)
go run ./cmd/ingest fixtures/telemetry/01-day.json fixtures/telemetry/02-midnight.json fixtures/telemetry/03-backfill.json
```

三批共 21 次投递、20 个不同事件。每个事件同时保留车辆事件时刻 `at` 和首次入库的接收时刻 `received_at`。同一 ID 再次投递可以有新的接收时刻，同一 ID 的业务内容冲突会拒绝整批。按车辆事件时间重建行程、充电、停车及状态时间线。里程和能量是事件贡献的增量，轨迹点只使用虚构画布网格。明确断线后显示“状态未知”，缺段两侧分开绘制。未收到活动结束事件时，活动暂不进入日月汇总。[事件样例](../fixtures/telemetry/)

私库的跨年样例在 2026-12-31 23:40 出发，次日 03:30 到达。以 UTC+08 的开始时刻归日、归月，整次行程计入 **2026-12-31**。断线从 23:50 持续到 03:10。第三批补发后，12 月的两次行程合计从 11 km、1,650 Wh 修正为 15 km、2,300 Wh，充入量由 9 kWh 修正为 10 kWh，已知费用由 5.85 元修正为 6.50 元。每笔充电沿用自己的价格快照，车主实付优先，重放保留站内修改。

车主概览与手机页提供轨迹、停车、时间线和按日期或月份查询的统计。相应 GET 接口均位于 `/api/private/` 下：`trips`、`charges`、`parking`、`timeline`、`summary?day=2026-12-31` 或 `summary?month=2026-12`。查询使用现有车主会话；离线导入本身不登录，也不会将车辆推送标为在线。

## 本机小内存演练

在本机编译 Linux 二进制和演示页后，可在隔离的 Linux 环境中验证网站 96 MiB、接收程序 128 MiB 的硬上限。演练包括集中回放 5,000 条虚构事件、并发私有查询和导出、重启，以及 SQLite 在线备份和恢复。[演练与部署文件](../deploy/README.md) · [备份与恢复](../deploy/backup.md)
