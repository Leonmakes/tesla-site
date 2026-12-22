# 车主配置

服务从进程环境读取配置。`.env.example` 是变量清单。车主标识、应用密钥和固定加密密钥由服务器环境注入，勿写进仓库、浏览器脚本或演示文件。[变量清单](../.env.example)

| 用途 | 环境变量与要求 |
| --- | --- |
| 身份与车辆绑定 | `TESLA_OWNER_ISSUER`、`TESLA_OWNER_SUB` 必须与身份令牌的签发者和账号标识一致。`TESLA_VEHICLE_ID` 绑定唯一车辆。三项均由车主预设。 |
| 国区开发者应用 | `TESLA_CLIENT_ID`、`TESLA_CLIENT_SECRET` 对应车主自己的应用。回调地址为站点 HTTPS 来源加 `/auth/callback`。 |
| 网站来源 | `SITE_ORIGIN` 填浏览器使用的 HTTPS 来源，只包含协议、主机和可选端口。前置反向代理终止 TLS，向本地 Go 服务转发，保留浏览器的 Origin。 |
| 独立密钥 | `TOKEN_ENCRYPTION_KEY` 用于加密刷新令牌，`SESSION_SECRET` 用于签发会话绑定的表单防伪令牌。各自使用独立生成的 32 字节随机数据，分别按标准 Base64 编码。重启时保留同一组值。 |
| 私库与公开文件 | `PRIVATE_DB_PATH` 指向站点专用的 SQLite 文件。数据库及其 WAL、SHM 文件放在仓库和公开静态目录之外的私有目录，仅服务账号可访问。`DEMO_DIR` 可指定演示目录，默认 `dist/demo`。 |
| 监听 | `LISTEN_ADDR` 指定 Go 服务的监听地址，默认 `127.0.0.1:8080`。 |

车主入口为 `/login`。登录成功后进入 `/owner/`，手机入口为 `/owner/mobile`。网站会话有效期为 30 天，Cookie 带 Secure、HttpOnly 和 SameSite=Lax。页面分别显示网站会话、特斯拉授权和车辆推送状态。若采集授权失效，车主在网站会话有效期内仍可查看和导出已有记录。

车主设置、电价、单次实付和提醒规则仅写入本站。导出入口在车主页面，提供行程 CSV、充电 CSV 和车辆业务 JSON。刷新令牌加密后保存在私库，通过同一 SQLite 写事务轮换。`/owner/` 和 `/api/private/` 的响应使用 `Cache-Control: no-store`。反向代理须保留这一策略，访问日志仅保留必要的运行事件或状态，排除请求 URL、查询串、请求头、请求与响应正文，以免记录授权码、令牌或坐标。

真实车辆接入留待国区开发者应用审批后验证。邮件相关环境变量为后续提醒发送预留。
