# 小内存部署演练

在自己的电脑完成编译、限额演练和恢复核对。网站用 Go 提供车主页面和接口，Nginx 终止 TLS 并直接提供公开演示文件。接收程序每次处理一个本地 JSON 批次。SQLite 由两个程序共用。

## 在本机编译

`go.mod` 要求 Go 1.26.0 或更新版本。前端构建还需要 Node.js 18 或更新版本和 npm。以下命令在本机的 POSIX shell 中、仓库根目录执行。示例目标是 Linux x86-64，Linux ARM64 对应 `target_arch=arm64`。先构建演示页，以便构建脚本能在本机架构上运行数据生成器。

```sh
npm ci --prefix web
npm run build --prefix web
go test -count=1 ./...
go vet ./...

target_arch=amd64
mkdir -p dist/bin
CGO_ENABLED=0 GOOS=linux GOARCH="$target_arch" go build -trimpath -o dist/bin/site ./cmd/site
CGO_ENABLED=0 GOOS=linux GOARCH="$target_arch" go build -trimpath -o dist/bin/ingest ./cmd/ingest
CGO_ENABLED=0 GOOS=linux GOARCH="$target_arch" go build -trimpath -o dist/bin/db-backup ./cmd/db-backup
CGO_ENABLED=0 GOOS=linux GOARCH="$target_arch" go build -trimpath -o dist/bin/drill-helper ./deploy/drill-helper
```

首次构建需要准备好 Go 和 npm 依赖缓存。已有缓存时可设 `GOPROXY=off` 并使用 `npm ci --offline --prefix web`。SQLite 驱动随 Go 二进制编入。以后获准上服务器时，只上传 `site`、`ingest`、`db-backup`、完整的 `dist/demo/` 和选用的部署配置。服务器无需 Go、Node.js 或 npm。`drill-helper` 只供本机演练。

## 本机限额演练

在本机 Linux 或 WSL2 中运行。内核需要 cgroup v2 的 memory 控制器和 `memory.peak`，工具需要 `unshare`、`ip`、`awk`、`stat` 和 `cmp`。使用上一步编译的同架构二进制，并保留仓库中的三批虚构事件。以下命令在仓库根目录执行。

```sh
sudo sh deploy/drill.sh "$(pwd)/dist/bin" "$(pwd)/dist/demo"
```

演练、服务单元均按网站 96 MiB、接收程序 128 MiB 设置内存硬上限，交换上限为 0。Go 的 `GOMEMLIMIT` 分别为 72 MiB 和 96 MiB，给其他内存开销留出空间；是否达到验收条件以 cgroup 峰值和 OOM 计数为准。[演练脚本](drill.sh) · [数据库备份与恢复](backup.md)

脚本创建独立的 PID、挂载及网络命名空间，只启用回环网卡。它在新建的临时 SQLite 库中预置一次性演练会话，检查匿名查询返回 401 和车主查询成功，无需调用登录接口。默认在 `/sys/fs/cgroup` 下新建两个组；也可用 `DRILL_CGROUP_PARENT` 指定可写且已委派 memory 控制器的目录。若父目录已有其他子组，须预先启用其 memory 控制器。临时库、会话和这两个组在退出时清理。

先导入三批原始样例，再集中处理 25 批共 5,000 条新事件。读取客户端、备份和恢复工具在服务 cgroup 外运行。峰值来自内核的 `memory.peak`；积压清空时间从启动本轮接收到全部事务提交并退出为止；磁盘增量取突发前后主库、WAL、SHM 三个文件逻辑字节数之差。脚本对比重启前、重启后、重放后与新库恢复后的 HTTP 结果及业务行摘要，同时复核实际提供给浏览器的 12 月演示数据。

### 2026-12-10 本机实测

在本机用 Go 1.27.5 编译 Linux amd64 产物，在 WSL2（Linux 6.18.33.2）以 cgroup v2 硬限制运行上述命令。下表记录本次完整演练的内核高水位。

| 程序 | 内存硬上限 | 峰值 | OOM / OOM kill |
| --- | ---: | ---: | ---: |
| 网站 | 96 MiB | 32,993,280 字节（31.46 MiB） | 0 / 0 |
| 接收程序 | 128 MiB | 31,985,664 字节（30.50 MiB） | 0 / 0 |

5,000 条集中回放耗时 0.41 秒。连续读取共完成 9 轮，其中 7 轮在接收期间完成。每轮检查演示页、匿名 401、两个私有月报和业务导出。主库连同 WAL、SHM 由 205,504 增至 6,980,024 字节，增量 6,774,520 字节（6.46 MiB）。

两个程序重启并重放后，5,020 个唯一事件、1,880 个活动及 1,254 条行程或充电导出记录保持一致。在线备份成功，恢复到新库后，三个月的月报、轨迹、充电、停车、状态时间线、导出及数据库业务行的 SHA-256 全部与恢复前相同。SQL 完整性检查通过。

演示站实际返回的数据文件和 12 月对账测试都得到 280 km、160.71 Wh/km、54 kWh、43.60 元。全量 `go test`、`go vet` 和 Nginx 1.28.3 的 `nginx -t` 均通过。临时证书仅用于本机语法检查。真实服务器的负载与磁盘余量需要另外实测。

## Linux 文件位置和服务

| 位置 | 内容和权限 |
| --- | --- |
| `/opt/tesla-site/bin/` | 本机编译的三个正式程序，由管理员写入，服务账号可执行。 |
| `/opt/tesla-site/dist/demo/` | 完整静态构建目录，由管理员写入，Nginx 和网站账号可读取。示例配置使用实际目录和文件。 |
| `/etc/tesla-site/` | `shared.env` 和 `site.env`，由管理员保管。目录权限 0700，两份文件权限 0600，由 systemd 注入进程环境。 |
| `/var/lib/tesla-site/` | 两个服务共享的 `StateDirectory`，权限 0700，账号及组为 `tesla-site`。数据库、WAL 和 SHM 位于此处。 |
| `/var/lib/tesla-batches/pending.json` | 接收程序下一批输入。批次目录和文件需允许服务账号读取，放在 Web 根目录之外。 |
| `/etc/systemd/system/` | 放置 [tesla-site.service](tesla-site.service) 和 [tesla-ingest.service](tesla-ingest.service)。系统需已有专用账号及组 `tesla-site`。 |

`tesla-site.service` 持续监听本机环回，失败可自动重启。`tesla-ingest.service` 是一个 `Type=oneshot` 单元，处理完一批即退出。使用时先把完整 JSON 写在批次目录下的临时文件，再在同一文件系统内改名为 `pending.json`。运行 `systemctl start tesla-ingest.service` 并等待完成后再换下一批。成功导入后重复运行会按事件 ID 去重；失败时本批 SQLite 事务回滚。该单元只处理虚构事件文件，不需要网络。

## 填写环境文件

按根目录的变量清单在服务器私有目录填写，每行一个 `名称=值`。systemd 读取文件时不会运行 shell 命令。生成好的密钥通过服务器环境注入。仓库和静态发布包只保留变量说明。[变量清单](../.env.example)

| 环境文件 | 变量 | 填写方法 |
| --- | --- | --- |
| `shared.env` | `DEMO_DIR` | 示例布局使用 `/opt/tesla-site/dist/demo`。与 Nginx 的静态目录保持一致。 |
| `shared.env` | `PRIVATE_DB_PATH` | 示例布局使用 `/var/lib/tesla-site/owner.sqlite`。 |
| `shared.env` | `TESLA_OWNER_ISSUER`、`TESLA_OWNER_SUB`、`TESLA_VEHICLE_ID` | 预先确定的 HTTPS 签发者、唯一车主标识和唯一车辆标识。离线夹具使用同一份虚构绑定。 |
| `shared.env` | `TOKEN_ENCRYPTION_KEY` | 独立生成的 32 个随机字节，以标准 Base64 编码。两个进程读同一值。恢复现有数据库时继续使用原值和原绑定。 |
| `site.env` | `LISTEN_ADDR` | 默认 `127.0.0.1:8080`。修改端口时同步修改 Nginx 的 `proxy_pass`。 |
| `site.env` | `SITE_ORIGIN` | 站点 HTTPS 来源，填 `https://car.example.com`。 |
| `site.env` | `TESLA_CLIENT_ID`、`TESLA_CLIENT_SECRET` | 真实接入获准后由车主注入。车主绑定或应用配置不完整时，网站仅提供演示模式。 |
| `site.env` | `SESSION_SECRET` | 另一组独立的 32 个随机字节，以标准 Base64 编码，供网站生成会话绑定的表单防伪令牌。 |

邮件相关变量在本阶段可留空。不要在环境文件填写授权码、访问令牌或刷新令牌。网站自己加密和轮换数据库内的刷新令牌。

## Nginx 站点配置

把站点片段纳入现有 Nginx 的 `http` 上下文。片段内的证书路径相对于主配置所在目录，例如主配置为 `/etc/nginx/nginx.conf` 时，完整证书链和对应私钥分别位于 `/etc/nginx/tesla-site/tls/fullchain.pem` 和 `/etc/nginx/tesla-site/tls/privkey.pem`。Nginx 需要 SSL、HTTP 代理和正则位置匹配支持。[站点配置](nginx/tesla-site.conf)

`/demo/` 只允许发布的十个 HTML 和构建出的静态资源，公开资源每次使用前重新验证缓存。车主页面、登录回调和 `/api/private/` 均流式转发给 Go，由 Go 验证会话。代理关闭私有响应缓存，统一返回 `Cache-Control: no-store`。本站的 Nginx 访问日志关闭，错误日志也不落盘，以免请求 URL、授权码或坐标写入日志。

本机 Linux 有 Nginx 和 OpenSSL 时，运行以下命令验证实际站点片段。脚本在临时目录生成自签证书并执行 `nginx -t`，检查完成后删除临时材料，全程不启动或重载服务。

```sh
sh deploy/check-nginx.sh
```
