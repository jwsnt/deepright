# Linux 服务部署与 Nginx 转发

本文只记录 DeepRight `server` Java 服务的 Linux 部署、服务进程和 Nginx 转发。线上 Nginx 已通过 SSH 读取 `/etc/nginx/sites-enabled/deepright` 与 `/etc/nginx/sites-enabled/deepright-integration` 的生效配置；部署新版本时按本文保留现有路由，不要覆盖整个站点配置。

## 线上链路与端口

```text
浏览器
  └─ HTTPS www.deepright.cn:443
       └─ Nginx
            ├─ /v1/chat/completions、/cli/get、/cli/pub、/data ────────────┐
            ├─ 静态文件未命中后的 @backend ─────────┤
            │                                        ▼
            │                              backend_9998 → Java 127.0.0.1:9998
            │
            └─ /site、/api、其他 /v1 路径、Integration 根路径接口
                 └─ integration_57896 → HTTPS :57896
                      └─ integration_57897 → HTTP 127.0.0.1:57897
```

线上 Nginx 的 `upstream backend_9998` 指向 `127.0.0.1:9998`。Java 服务默认端口来自 `right-global.properties` 的 `chat.http.port`，默认值为 `9998`；默认绑定地址是 `0.0.0.0`。当前线上进程因此监听所有网卡上的 `9998`，但 Nginx 只通过回环地址连接。新部署若 Nginx 和 Java 在同一台机器，建议把 `CHAT_HTTP_BINDING` 设为 `127.0.0.1`，并且不要在云安全组或主机防火墙开放公网 `9998`。

当前线上 Java 进程使用 Java 22，JAR 为 `/home/ubuntu/deepright-1.0.jar`，端口由 `chat.http.port` 默认值提供。进程属于云厂商 `tat_agent.service` 的 cgroup，没有独立的 DeepRight server systemd unit。下面给出独立 `deepright-server.service` 的部署方式；不要把云厂商的 TAT Agent unit 当成应用服务模板。

线上 `9998` 当前已被该 Java 进程占用。若在这台机器迁移到独立 systemd 服务，先通过当前 TAT/进程管理方式停止旧进程，再确认 `9998` 已释放后启用新 unit；不要同时启动两个实例。全新主机部署时无需此迁移步骤。

| 端口/域名 | 当前用途 |
|---|---|
| `www.deepright.cn:443` | 对公网 HTTPS 主入口 |
| `www.deepright.cn:80` | 301 跳转到 HTTPS |
| `127.0.0.1:9998` | Java server HTTP API；供本机 Nginx 和 Integration 调用 |
| `127.0.0.1:57897` | Integration HTTP 服务，不属于 Java server |
| `www.deepright.cn:57896` | Nginx TLS 到 Integration 的入口，不属于 Java server |

主站证书当前位于 `/etc/nginx/ssl/deepright.cn/deepright.cn_bundle.pem` 和 `/etc/nginx/ssl/deepright.cn/deepright.cn.key`。`deepright.cn:443` 当前返回 401；用户访问主站应使用 `www.deepright.cn`。

## 构建 server JAR

`server` 依赖同一仓库中的 `right-framework` 快照包 `ai.open.right:right-starter:0.01-SNAPSHOT`。在包含 `right-framework/` 和 `server/` 两个目录的仓库根目录，先把 framework 安装到 Maven 本地仓库，再打包 server：

```sh
cd right-framework
./mvnw -DskipTests install

cd ../server
./mvnw -DskipTests package
```

部署文件是 `server/target/deepright-1.0.jar`。不要部署 `deepright-1.0.jar.original`；它是 Spring Boot 重打包前的原始 JAR。服务要求 Java 22。仓库的 `start.sh` 能自动下载 Java 22 并以 `nohup` 启动，但它会自行后台化进程；生产环境使用下面的 systemd 单元直接以前台 Java 进程运行。

## 安装和启动 Java 服务

示例使用专用系统用户和固定数据目录。固定 `WorkingDirectory` 是为了让相对路径生成的数据在升级 JAR 后仍留在同一位置。

```sh
sudo useradd --system --create-home --home-dir /opt/deepright/server \
  --shell /usr/sbin/nologin deepright
sudo install -d -o deepright -g deepright /opt/deepright/server
```

从构建机仓库根目录上传 JAR（替换 SSH 用户和主机地址）：

```sh
cd /path/to/deepright
scp server/target/deepright-1.0.jar ubuntu@<server-host>:/tmp/deepright-1.0.jar
```

在服务主机安装文件并建立环境文件：

```sh
sudo install -o deepright -g deepright -m 0644 \
  /tmp/deepright-1.0.jar /opt/deepright/server/deepright-1.0.jar
sudo install -d -o root -g deepright -m 0750 /etc/deepright
sudo tee /etc/deepright/server.env >/dev/null <<'EOF'
CHAT_HTTP_BINDING=127.0.0.1
CHAT_HTTP_PORT=9998
CHAT_HTTP_HOST=https://www.deepright.cn
EOF
sudo chown root:deepright /etc/deepright/server.env
sudo chmod 0640 /etc/deepright/server.env
```

`CHAT_HTTP_BINDING` 控制 Java HTTP 服务的监听地址；`CHAT_HTTP_PORT` 控制监听端口。`CHAT_HTTP_HOST` 是应用使用的公网服务地址，不是 Nginx 的上游地址。若域名不同，更新该值。若暂时必须绑定 `0.0.0.0`，在云安全组和主机防火墙中仍须禁止公网访问 `9998`。

先确认系统 Java 是 22：

```sh
java -version
readlink -f "$(command -v java)"
```

创建 `/etc/systemd/system/deepright-server.service`：

```sh
sudo tee /etc/systemd/system/deepright-server.service >/dev/null <<'EOF'
[Unit]
Description=DeepRight server API
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=deepright
Group=deepright
WorkingDirectory=/opt/deepright/server
EnvironmentFile=/etc/deepright/server.env
ExecStart=/usr/bin/java -Xms3g -Xmx3g -XX:+UseG1GC -jar /opt/deepright/server/deepright-1.0.jar
Restart=on-failure
RestartSec=5s
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
EOF
```

示例堆大小沿用项目 `start.sh` 的默认 3 GB；若主机内存不足，应按主机资源调整 `-Xms` 和 `-Xmx`。如果 Java 22 不在 `/usr/bin/java`，将 `ExecStart` 改成 `readlink -f "$(command -v java)"` 返回的实际路径。

启用并检查服务：

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now deepright-server
sudo systemctl status --no-pager -l deepright-server
sudo journalctl -u deepright-server -n 100 --no-pager
sudo ss -lntp | grep ':9998'
```

升级时先备份现有 JAR，再用新 JAR 替换并重启服务。不要删除 `/opt/deepright/server` 的运行数据目录：

```sh
sudo cp -a /opt/deepright/server/deepright-1.0.jar \
  /opt/deepright/server/deepright-1.0.jar.previous
sudo install -o deepright -g deepright -m 0644 \
  /tmp/deepright-1.0.jar /opt/deepright/server/deepright-1.0.jar
sudo systemctl restart deepright-server
sudo systemctl status --no-pager -l deepright-server
```

## Nginx 转发配置

线上站点配置文件为 `/etc/nginx/sites-enabled/deepright`。编辑前备份：

```sh
sudo cp -a /etc/nginx/sites-enabled/deepright \
  /root/deepright.before-server-deploy
sudo nano /etc/nginx/sites-enabled/deepright
```

在 `http` 上下文（当前该文件由 Nginx 的 `http` 配置 include）确认存在 Java upstream。不要把它放进 `server` 块：

```nginx
upstream backend_9998 {
    server 127.0.0.1:9998;
    keepalive 32;
}
```

当前同一台 Nginx 也提供客户端 Integration 路由：公网 443 的 `integration_57896` upstream 指向本机 TLS `57896`，并配置 `keepalive 32`；Integration Nginx 的 `integration_57897` upstream 指向 HTTP `127.0.0.1:57897`，也配置 `keepalive 32`。这两条是客户端到 Integration 的路径，部署 Java server 时保留现有定义，不要重复创建或改成 `backend_9998`。

以下位置需要位于现有 `server_name www.deepright.cn` 的 443 `server` 块内。保留已有 TLS 证书、`root /var/www/html`、静态目录和其他 Integration `location`；只在缺失时补充服务端位置，不要用此片段覆盖整个站点：

```nginx
# 聊天 SSE 精确路径直达 Java，复用 backend_9998 的 HTTP keepalive 连接
location = /v1/chat/completions {
    proxy_pass http://backend_9998;
    proxy_http_version 1.1;
    proxy_set_header Connection "";
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto https;
    proxy_buffering off;
    proxy_cache off;
    chunked_transfer_encoding on;
    proxy_connect_timeout 60s;
    proxy_read_timeout 600s;
    proxy_send_timeout 600s;
}

# SSE 轮询接口
location /cli/get {
    proxy_pass http://backend_9998;
    proxy_http_version 1.1;
    proxy_set_header Connection "";
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto https;
    proxy_buffering off;
    proxy_cache off;
    chunked_transfer_encoding on;
    proxy_connect_timeout 60s;
    proxy_read_timeout 300s;
    proxy_send_timeout 300s;
}

# SSE 发布接口，同时接收上传请求体
location /cli/pub {
    proxy_pass http://backend_9998;
    client_max_body_size 50m;
    proxy_http_version 1.1;
    proxy_set_header Connection "";
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto https;
    proxy_buffering off;
    proxy_cache off;
    chunked_transfer_encoding on;
    proxy_connect_timeout 60s;
    proxy_read_timeout 300s;
    proxy_send_timeout 300s;
}

# 支持 Range 的大文件下载
location /data {
    proxy_pass http://backend_9998;
    proxy_buffering on;
    proxy_buffer_size 128k;
    proxy_buffers 8 256k;
    proxy_busy_buffers_size 512k;
    proxy_max_temp_file_size 2048m;
    proxy_temp_file_write_size 512k;
    proxy_connect_timeout 60s;
    proxy_read_timeout 1200s;
    proxy_send_timeout 1200s;
    proxy_set_header Range $http_range;
    proxy_set_header If-Range $http_if_range;
    proxy_http_version 1.1;
    proxy_set_header Connection "";
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto https;
}

# 保留现有静态文件优先和后端回退
location / {
    try_files $uri $uri/ @backend;
}

location @backend {
    proxy_pass http://backend_9998;
    proxy_http_version 1.1;
    proxy_set_header Connection "";
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto https;
    proxy_buffering off;
    proxy_cache off;
    proxy_connect_timeout 60s;
    proxy_read_timeout 43200s;
    proxy_send_timeout 43200s;
    proxy_set_header Chunked-Transfer-Encoding on;
}
```

`proxy_pass` 不附加 URI，因此 `/cli/get`、`/cli/pub`、`/data` 和回退请求会把原路径传给 Java 服务。静态文件存在时，`try_files` 先由 `/var/www/html` 提供；只有文件不存在时才进入 `@backend`。`proxy_read_timeout` 是两次上游读取之间的空闲间隔，不是完整请求总时长。`/cli/get` 和 `/cli/pub` SSE 每 300 秒无上游数据会被 Nginx 断开；`/v1/chat/completions` SSE 的空闲上限是 600 秒；`/data` 的空闲上限是 1200 秒，普通回退请求是 43200 秒。

线上 `/site`、`/api`、通用 `/v1` 路径以及 `/knowledge`、`/skills_warning`、`/mcp_warning`、`/file/lastUpdate` 等根路径接口走 `integration_57896`（当前目标 `https://127.0.0.1:57896`），再由 Integration Nginx 的 `integration_57897` 转发到 `127.0.0.1:57897`。`/v1/chat/completions` 使用精确 location，直达 Java `backend_9998`；不要让该精确路径落入通用 `/v1/` Integration location。

`/api/chat/completions` 是客户端 Integration 的 SSE 接口，匹配 `/api/` 并走 `integration_57896` → `integration_57897`；两段代理均使用 HTTP/1.1、`Connection ""`、`proxy_buffering off` 和 `keepalive 32`，读取空闲超时为 43200 秒。`/v1/chat/completions` 是 Java SSE 接口，走 `backend_9998` 的 `keepalive 32` upstream，HTTP/1.1、`Connection ""`、关闭缓冲，读取空闲超时为 600 秒。读取超时是上游连续无数据的空闲上限，不是完整 SSE 响应的总时长。

客户端 Integration 的 systemd、TLS 57896 入口和 `/api`、`/site` 路由部署步骤见 [客户端 Nginx 部署文档](../client/build/NGINX_CONFIG.md)。

浏览器聊天链路是 Nginx 443 → Java server `127.0.0.1:9998`。本地 HTML → Integration 使用 `/api/chat/completions`；Integration 向服务端提交 `/v1/chat/completions`，不再经过线上 Integration，因此不会用服务器 Integration 的设备 ID 覆盖客户端 ID。线上 Integration 的内部上游 host 仍为 `http://127.0.0.1:9998`，供它自己的任务使用。

```sh
./integration host get --addr http://127.0.0.1:57897
./integration host set --value http://127.0.0.1:9998 \
  --addr http://127.0.0.1:57897
```

如果 Java server 与 Nginx/Integration 分机部署，需要同时修改 Nginx 的 `backend_9998` 和 Integration 的 host 为 Java server 内网地址；将 `CHAT_HTTP_BINDING` 改为该内网地址（或受防火墙保护的 `0.0.0.0`），并仅允许 Nginx/Integration 主机访问 TCP `9998`。不要把 `9998` 暴露到公网。

## 防火墙、验证与日志

- 公网开放 `443`；需要 HTTP 跳转时开放 `80`。
- Java server 的 `9998`、Integration 的 `57897` 不开放公网。若 Nginx 和 Integration 与 Java server 在同机，使用回环地址通信。
- `57896` 只有需要直接访问 Integration HTTPS 端口时才开放；仅通过主站 443 转发时不需要对公网开放。
- 修改 Nginx 后先执行 `sudo nginx -t`；通过后再执行 `sudo systemctl reload nginx`。
- 检查 `sudo nginx -T` 中 `backend_9998`、`www.deepright.cn` 的 `location` 和超时，确认精确 `/v1/chat/completions` 指向 `backend_9998`，而 `/api` 与其他 `/v1` 路径继续转向 Integration。
- 检查 Java 服务：`sudo systemctl status deepright-server`、`sudo journalctl -u deepright-server -n 100 --no-pager`、`sudo ss -lntp | grep ':9998'`。
- 检查 Nginx 日志：`sudo tail -n 100 /var/log/nginx/access.log` 和 `sudo tail -n 100 /var/log/nginx/error.log`。

| 现象 | 检查项 |
|---|---|
| Nginx 返回 502/504 | Java 服务是否运行；`127.0.0.1:9998` 是否监听；`upstream backend_9998` 是否正确 |
| `/cli/get`、`/cli/pub` 断流 | Nginx 对应 location 是否 `proxy_buffering off`；SSE 空闲是否超过 300 秒 |
| `/data` 下载中断或 Range 不生效 | `/data` location 是否保留 Range 头、buffer 设置和 1200 秒超时 |
| `/v1/chat/completions` 连接失败或绕圈 | 精确 location 是否指向 `backend_9998`；upstream 是否有 `keepalive 32`；SSE 是否关闭 buffering 并保留 600 秒空闲超时 |
| 413 Request Entity Too Large | `/cli/pub` 是否配置 `client_max_body_size 50m`；如请求实际进入其他 location，检查该 location 的大小限制 |
