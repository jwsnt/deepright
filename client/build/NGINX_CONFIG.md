# Linux 客户端部署后的 Nginx 转发配置

本文记录原生 Linux Integration 客户端部署后的 systemd 与 Nginx 转发步骤，重点区分浏览器到 Integration 的 `/api/chat/completions`，以及 Integration 到 Java 服务的 `/v1/chat/completions`。

## 相关用户指南

- [`WINDOWS_GUIDE.md`](WINDOWS_GUIDE.md)：Windows 上通过 WSL2 安装 Linux release 的构建与安装手册，主要说明 `install.bat`、`install.ps1`、`start.bat` 和 WSL 发行版。
- 本文：原生 Linux 服务启动后，如何由 Nginx 提供 TLS 入口并将网页和 API 路径转发到 Integration。

本文只说明 Integration 客户端的部署转发。Java API 后端 `9998` 是已有服务，不在本文中安装或升级。

## 请求链路

网页由 Integration 提供；聊天入口和 Java 上游使用不同路径：

```text
浏览器 POST /api/chat/completions
  → 主站 Nginx 443 /api/...
  → Integration Nginx TLS 57896
  → Integration HTTP 57897
  → Integration 将请求转发到 host + /v1/chat/completions
  → Java API 9998

当客户端 Integration 与 Java 服务分机时，host 可为 https://www.deepright.cn；
主站 Nginx 的精确 /v1/chat/completions location 将请求直接送到 Java。
当 Integration 与 Java 同机时，host 应为 http://127.0.0.1:9998。
```

| 端口 | 当前用途 | 对公网是否需要开放 |
|---|---|---|
| `443` | `www.deepright.cn` 的 HTTPS 入口 | 是 |
| `57896` | Nginx 的 TLS 入口；443 的选定路径会转到这里 | 同机转发时不必为 443 路径单独开放；若要直接使用 `https://www.deepright.cn:57896`，则需开放 |
| `57897` | Linux `integration` 进程的 HTTP 监听端口 | 不要作为公网入口开放 |
| `9998` | 已有 Java API 后端 | 仅供 Nginx/Integration 等服务端组件内部访问 |

当前端口关系中，`57896` 属于 Nginx，`57897` 属于 Integration。不要让两个进程同时监听同一个端口。

## 由 443 转发的路径

在 `www.deepright.cn` 的 `listen 443 ssl` 虚拟主机内配置以下路由：

| 443 上的路径 | 转发目标 | 用途 |
|---|---|---|
| `/site`、`/site/...` | `integration_57896`（`https://127.0.0.1:57896`）的相同路径 | Integration 网页 |
| `/api`、`/api/...` | 同上 | Integration API |
| `/v1`、其他 `/v1/...` | `integration_57896`（`https://127.0.0.1:57896`） | Integration API；聊天精确路径除外 |
| 精确路径 `/v1/chat/completions` | `http://backend_9998` | Java 服务聊天 SSE 接口 |
| `/knowledge`、`/knowledge/...`、`/knowledge_lastUpdate`、`/knowledge_path` | 同上 | Integration 知识库接口 |
| `/skills_warning`、`/mcp_warning`、`/file/lastUpdate`、`/install_app`、`/log_round`、`/log_skill`、`/log_skill_status`、`/launch` | 同上 | Integration 页面调用的根路径接口 |

前端使用 `/api/chat/completions` 调用当前页面同源的 Integration。Integration 上游请求仍使用 `/v1/chat/completions`；主站 Nginx 必须用精确 location 将该路径送到 Java `9998`，不能让它落入通用 `/v1/` Integration 规则。这样原始客户端 `deviceId` 不会再被第二个 Integration 实例覆盖。最后一组根路径接口不在 `/api` 下，仍需单独转发。

主站未列出的路径仍由现有配置处理：`/cli/get`、`/cli/pub`、`/data` 和静态文件回退继续走原有 `backend_9998` 路由。迁移 Integration 时不要覆盖整个 `location /`，否则会改变这些旧路由。

## 部署 Linux Integration 服务

先将匹配目标设备架构的 Linux release 解压到固定目录。当前示例使用 `ubuntu` 用户和 x86_64 release；新设备需将目录替换为实际路径，并确认 release 至少包含 `integration`、`config/`、`site/`、`agent/`、`knowledge/` 等运行文件。

```sh
sudo chown -R ubuntu:ubuntu /home/ubuntu/DeepRight-linux-x86_64-RELEASE_DIR
sudo chmod +x /home/ubuntu/DeepRight-linux-x86_64-RELEASE_DIR/integration
```

创建 `/etc/systemd/system/deepright-integration.service`。将示例中的 `RELEASE_DIR` 替换成真实目录名。此示例假设 Integration 与 Java 服务同机，因此 `--host` 指向本机 `9998`；分机部署时按下一节改为对应的公网域名或 Java 内网地址：

```ini
[Unit]
Description=DeepRight Integration
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=ubuntu
Group=ubuntu
WorkingDirectory=/home/ubuntu/DeepRight-linux-x86_64-RELEASE_DIR
Environment=HOME=/home/ubuntu
ExecStart=/home/ubuntu/DeepRight-linux-x86_64-RELEASE_DIR/integration serve --port=57897 --host=http://127.0.0.1:9998 --cooperation_config=true --cooperation_default=true
Restart=on-failure
RestartSec=5
TimeoutStopSec=30

[Install]
WantedBy=multi-user.target
```

启用并检查服务：

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now deepright-integration
sudo systemctl status deepright-integration --no-pager
sudo ss -ltnp | grep ':57897'
```

### 设置 Integration 的上游 host

Integration 的 `host` 是转发聊天请求时使用的基础地址；程序会在后面追加 `/v1/chat/completions`。按 Integration 与 Java 服务的部署位置选择：

| Integration 所在位置 | `host` | 请求去向 |
|---|---|---|
| 与 Java 服务同机 | `http://127.0.0.1:9998` | 直接进入本机 Java 服务 |
| 独立客户端设备，通过公网域名访问中心服务 | `https://www.deepright.cn` | 主站 Nginx 精确匹配 `/v1/chat/completions` 后直达 Java `backend_9998` |

同机部署的配置命令：

```sh
cd /home/ubuntu/DeepRight-linux-x86_64-RELEASE_DIR
sudo -u ubuntu ./integration host set \
  --value http://127.0.0.1:9998 \
  --addr http://127.0.0.1:57897
sudo -u ubuntu ./integration host get --addr http://127.0.0.1:57897
```

独立客户端设备应把 `--value` 设为 `https://www.deepright.cn`。不要把上游设为 `https://www.deepright.cn:57896`：该端口是 Integration TLS 入口，会把聊天请求送回 Integration，造成循环转发。

## Integration 主机上的 Nginx TLS 入口

在 Integration 主机的 Nginx 中启用 `57896` TLS 虚拟主机。当前配置文件为：

```text
/etc/nginx/sites-available/deepright-integration
```

当前 `sites-enabled/deepright-integration` 指向该文件。该文件由 Nginx 的 `http` 上下文加载，因此可在 `server` 块之前定义 upstream。保留或添加 `integration_57897` upstream，再配置 TLS `server` 块：

```nginx
upstream integration_57897 {
    server 127.0.0.1:57897;
    keepalive 32;
}

server {
    listen 57896 ssl;
    listen [::]:57896 ssl;
    server_name www.deepright.cn;

    ssl_certificate     /etc/nginx/ssl/deepright.cn/deepright.cn_bundle.pem;
    ssl_certificate_key /etc/nginx/ssl/deepright.cn/deepright.cn.key;
    ssl_protocols TLSv1.2 TLSv1.3;
    ssl_session_cache shared:DR57896SSL:10m;
    ssl_session_timeout 1d;
    ssl_session_tickets off;

    client_max_body_size 50m;

    location / {
        proxy_pass http://integration_57897;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_set_header Host $http_host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header X-Forwarded-Port $server_port;
        proxy_buffering off;
        proxy_cache off;
        proxy_connect_timeout 60s;
        proxy_read_timeout 43200s;
        proxy_send_timeout 43200s;
    }
}
```

证书必须包含 `www.deepright.cn`。当前服务器使用：

```text
/etc/nginx/ssl/deepright.cn/deepright.cn_bundle.pem
/etc/nginx/ssl/deepright.cn/deepright.cn.key
```

新设备要把有效证书和私钥安装到对应路径，或同步修改 Nginx 路径。当前证书有效期截至 **2027-01-27**，新部署时先检查有效期并确保有续期安排：

```sh
sudo openssl x509 -in /etc/nginx/ssl/deepright.cn/deepright.cn_bundle.pem \
  -noout -subject -dates -ext subjectAltName
```

### 可选：通过公网 IP 的 HTTP 访问客户端

当前服务器还将 `http://43.155.234.33/` 转发到本机 `57897`。只有需要通过公网 IP 的 HTTP 入口时才添加此块；通过域名访问时，`www.deepright.cn:80` 由主站配置重定向到 HTTPS 443。

```nginx
server {
    listen 80;
    listen [::]:80;
    server_name 43.155.234.33;

    client_max_body_size 50m;

    location / {
        proxy_pass http://integration_57897;
        proxy_http_version 1.1;
        proxy_set_header Connection "";
        proxy_set_header Host $http_host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_buffering off;
        proxy_cache off;
        proxy_connect_timeout 60s;
        proxy_read_timeout 43200s;
        proxy_send_timeout 43200s;
    }
}
```

新设备使用时，将可选配置中的 `server_name 43.155.234.33;` 换成该设备的公网 IP；如果不需要通过 IP 的 HTTP 入口，则不添加这个可选块。

## 公网 Nginx 的 443 虚拟主机

在现有 `server_name www.deepright.cn; listen 443 ssl;` 块中添加下列规则，不要另建一个相同 `server_name` 的 443 虚拟主机。当前文件为 `/etc/nginx/sites-enabled/deepright`。

为了避免每条规则重复同一组代理设置，可以先创建 `/etc/nginx/snippets/deepright-integration-upstream.conf`。示例假设公网 Nginx 与 Integration Nginx 在同一台主机；若分机部署，将 `127.0.0.1` 换成 Integration 主机的**内网 IP**，并在 Integration 主机证书中使用 `www.deepright.cn` 对应的 SNI/证书：

```sh
sudo install -d /etc/nginx/snippets
sudo tee /etc/nginx/snippets/deepright-integration-upstream.conf >/dev/null <<'EOF'
proxy_pass https://integration_57896;
proxy_ssl_server_name on;
proxy_ssl_name www.deepright.cn;
proxy_http_version 1.1;
proxy_set_header Connection "";
proxy_set_header Host $host;
proxy_set_header X-Real-IP $remote_addr;
proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
proxy_set_header X-Forwarded-Proto https;
proxy_set_header X-Forwarded-Port 443;
proxy_buffering off;
proxy_cache off;
proxy_connect_timeout 60s;
EOF
```

在现有 `www.deepright.cn` 的 443 `server` 块中添加以下 `location`。这些规则保留请求路径。编辑前先备份主站配置；将规则放在该 `server` 内，保留原有 `location /` 静态文件及 Java 后端回退规则：

```sh
sudo cp -a /etc/nginx/sites-enabled/deepright /root/deepright.before-integration
sudo nano /etc/nginx/sites-enabled/deepright
```

在现有 `upstream backend_9998` 中确认 Java 地址和 keepalive 配置正确，并定义 `integration_57896` upstream。两者都必须位于 `http` 上下文，不能放进 `server` 块；若已存在则修改原有块，不要重复定义：

```nginx
upstream backend_9998 {
    server 127.0.0.1:9998;
    keepalive 32;
}

upstream integration_57896 {
    server 127.0.0.1:57896;
    keepalive 32;
}
```

如果 Java 与 Nginx 不在同一台机器，将 `backend_9998` 的地址替换为 Java 服务可达的内网地址。如果 Integration Nginx 与公网 Nginx 分机部署，将 `integration_57896` 的地址替换为 Integration 主机的内网 IP 和 `57896` 端口。

```nginx
# /site 和 /api：保留同一路径转发
location = /site {
    include /etc/nginx/snippets/deepright-integration-upstream.conf;
    proxy_read_timeout 43200s;
    proxy_send_timeout 43200s;
}
location ^~ /site/ {
    include /etc/nginx/snippets/deepright-integration-upstream.conf;
    proxy_read_timeout 43200s;
    proxy_send_timeout 43200s;
}
location = /api {
    include /etc/nginx/snippets/deepright-integration-upstream.conf;
    proxy_read_timeout 43200s;
    proxy_send_timeout 43200s;
}
location ^~ /api/ {
    include /etc/nginx/snippets/deepright-integration-upstream.conf;
    proxy_read_timeout 43200s;
    proxy_send_timeout 43200s;
}

# /v1：保留同一路径转发，SSE 超时 10 分钟
location = /v1 {
    include /etc/nginx/snippets/deepright-integration-upstream.conf;
    proxy_read_timeout 600s;
    proxy_send_timeout 600s;
}
location ^~ /v1/ {
    include /etc/nginx/snippets/deepright-integration-upstream.conf;
    proxy_read_timeout 600s;
    proxy_send_timeout 600s;
}
# 聊天 SSE 精确路径直达 Java；使用 backend_9998 的 HTTP keepalive upstream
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

# Integration UI 使用的根路径接口，不属于 /api 前缀
location ~ ^/(knowledge(/.*)?|knowledge_lastUpdate|knowledge_path|skills_warning|mcp_warning|file/lastUpdate|install_app|log_round|log_skill(_status)?|launch)$ {
    include /etc/nginx/snippets/deepright-integration-upstream.conf;
    proxy_read_timeout 43200s;
    proxy_send_timeout 43200s;
}
```

先创建 Integration snippet，再添加上述 `location`。当前服务器把共同代理指令内联在每个 `location` 中；使用 snippet 后转发行为相同。若现有配置已经有 `/v1/chat/completions` 规则，修改该规则，不要重复添加；它必须使用 `backend_9998`，并保留 HTTP/1.1、`Connection ""` 和 SSE 设置。

### `/v1/chat/completions` 的 SSE 等待与超时

该接口持续返回 SSE 数据。精确 `location` 把请求直接发往 Java upstream `backend_9998`；`keepalive 32` 与 `proxy_http_version 1.1`、`proxy_set_header Connection ""` 配合复用 HTTP 上游连接。`proxy_buffering off` 和 `chunked_transfer_encoding on` 保持流式传输。精确路径优先于通用 `/v1/` Integration location。

`/api/chat/completions` 命中 `/api/` 规则，先到 `integration_57896`，再由 57896 Nginx 转到 `integration_57897`。这两段 upstream 都配置 `keepalive 32`、HTTP/1.1 和空 `Connection` 头；两层均关闭响应缓冲并设置 43200 秒读取超时。该超时限制上游连续无数据的间隔，不限制 SSE 响应总时长。keepalive pool 用于复用空闲连接；SSE 流持续期间由未缓冲的 HTTP/1.1 代理连接承载。

精确路径直达 Java 后，443 入口的 `proxy_read_timeout 600s` 表示上游连续 10 分钟没有新数据时断开，是读取间隔的空闲时限，不是完整响应总时长；持续到达的 SSE 数据不会因总时长而中断。`proxy_connect_timeout 60s` 限制建立连接，`proxy_send_timeout 600s` 限制向上游连续写入的空闲时间。该请求不经过 57896/57897 这一层的代理超时。

如果公网 Nginx 与客户端分开部署，路径链路按入口区分：

```text
页面与 Integration API：公网 Nginx :443 → HTTPS <Integration 内网 IP>:57896 → HTTP 127.0.0.1:57897
聊天 `/v1/chat/completions`：公网 Nginx :443 → Java `backend_9998`
```

此时在云安全组/主机防火墙中，仅允许公网 Nginx 的内网 IP 访问 Integration 主机的 TCP `57896`。不要把应用端口 `57897` 暴露到公网。

## DNS 与防火墙

- `www.deepright.cn` 的 A 记录应指向提供公网 443 的 Nginx 主机。若将公网入口整体迁到新设备，才修改该记录。
- 公网通过域名访问时，至少允许入站 TCP `443`；如需 HTTP 自动跳转，再允许 TCP `80`。
- 如果用户还要直接访问 `https://www.deepright.cn:57896/site/`，需额外允许入站 TCP `57896`。只经 443 的路径转发、且两层 Nginx 同机时，云安全组不需要对公网开放 `57896`。
- Nginx 到 Integration 使用本机 TCP `57897`；不要开放 `57897` 公网入口。
- 9998 只应允许 Nginx、Integration 等服务端组件访问，不要为网页访问额外公开它。若 Nginx 与 Java 分机部署，应只放行 Nginx 主机到 Java 主机的内网访问。

## 部署后检查

先检查应用和端口：

```sh
sudo systemctl is-active deepright-integration
sudo ss -ltnp | grep -E ':(443|57896|57897|9998)\b'
```

再检查 Nginx 配置并加载：

```sh
sudo nginx -t
sudo systemctl reload nginx
sudo systemctl is-active nginx
```

同机时，从服务器本机验证 `57896` TLS 入口（`--resolve` 保证使用正确域名/SNI）：

```sh
curl -I --resolve www.deepright.cn:57896:127.0.0.1 \
  https://www.deepright.cn:57896/site/
```

通过公网 443 验证：

```sh
curl -I https://www.deepright.cn/site/
curl -I https://www.deepright.cn/api/heartbeat
```

`/v1/chat/completions` 是 POST/SSE 接口，需使用真实客户端请求验证；不要把实际 token 写进 shell 历史或文档。

查看运行日志：

```sh
sudo journalctl -u deepright-integration -n 100 --no-pager
sudo tail -n 100 /var/log/nginx/access.log
sudo tail -n 100 /var/log/nginx/error.log
```

## 常见故障

| 现象 | 优先检查 |
|---|---|
| 443 返回 502/504 | Integration 是否在 `57897` 监听；Nginx `57896` 是否正常；443 上游地址/SNI 是否正确 |
| `/site` 正常，但 `/knowledge`、`/skills_warning` 返回旧后端错误 | 443 虚拟主机是否添加根路径接口的正则 `location`；这些路径不在 `/api` 下 |
| Integration 发起的聊天请求出现 `499`、`SSE EOF` 或请求绕圈 | 确认公网 Nginx 的精确 `location = /v1/chat/completions` 使用 `backend_9998`，没有被改成 Integration 上游；独立客户端的 `host` 可以是 `https://www.deepright.cn`，但不要带 `:57896`，以免请求回到 Integration |
| 443 可用，但直接访问 `:57896` 超时 | 检查云安全组是否开放 TCP `57896`；只使用 443 路由时这条公网规则不是必需的 |
| TLS 报证书域名错误或证书过期 | 检查证书 SAN 是否包含 `www.deepright.cn`、证书路径和有效期 |
| 修改 Nginx 后仍走旧后端 | 检查请求路径是否命中更具体的旧 `location`，再执行 `nginx -T` 查看最终合并配置 |

每次修改 Nginx 后都先运行 `sudo nginx -t`；只有检查通过后再运行 `sudo systemctl reload nginx`。
