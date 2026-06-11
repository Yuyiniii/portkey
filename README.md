# Portkey

轻量级 SSH 自动部署平台，面向个人开发者与小团队。`git push` 后自动 SSH 到目标服务器拉取代码并执行部署步骤，实时推送日志。

**极简是核心设计**：单二进制（前端内嵌）、部署机制不依赖 Docker、无数据库（TOML 文件存储）、空闲内存 ~20MB。目标服务器无需安装任何 agent，只要能 SSH。（Portkey 自身也可选用 Docker 运行，见下方「用 Docker 运行 Portkey」。）

## 快速开始

```bash
# 构建（前端 → 内嵌到 Go 二进制）
cd web && npm install && npm run build && cd ..
go build -o portkey ./cmd/main.go

# 初始化并启动
./portkey init     # 生成 portkey.toml 与 data/ 目录
vi portkey.toml    # ⚠ 必须修改默认登录密码
./portkey start    # 监听 :8123

# 可选：注册 systemd 服务（需 root）
sudo ./portkey install
```

## 用 Docker 运行 Portkey

不想装 Go / Node 工具链，可直接用 Docker 跑——前端已内嵌进二进制，**整个服务一个容器、一个端口**：

```bash
docker compose up -d           # 构建并后台启动
# 浏览器访问 http://宿主机IP:8123
```

首次启动会在 `./data/` 下生成 `portkey.toml`（默认密码 `changeme`）。**改密码后重启**：

```bash
vi ./data/portkey.toml         # 修改 password
docker compose restart
```

- **持久化**：所有状态（配置 / SSH 密钥 / 部署日志）都在宿主机 `./data/` 目录，备份直接拷它；容器可随意重建。
- **SSH 回宿主机**：若部署目标就是宿主机本身，「服务器」地址填 `host.docker.internal`（compose 已配好 `host-gateway`）。
- **镜像**：多阶段构建（node 构前端 → go 静态编译 → alpine），约 15–20MB，不含 git/ssh 客户端（git 在目标服务器上跑）。
- **运行用户**：容器内以 root 运行，以便直接读写宿主机挂载的 `./data` 并满足 SSH 私钥 600 权限；这是单用户自托管场景下的取舍。生产暴露公网时务必前置反代做 HTTPS（见「公网部署建议」）。

只构建镜像不用 compose：

```bash
docker build -t portkey .
docker run -d --name portkey -p 8123:8123 \
  -v "$PWD/data:/data" --add-host host.docker.internal:host-gateway \
  --restart unless-stopped portkey
```

## 核心概念

- **服务器**：部署目标，SSH 连接信息 + `env_source`（每次执行命令前自动 `source`，解决非交互式 SSH 不加载 ~/.bashrc 导致 node/java 找不到的问题）。
- **仓库**：git 来源（平台 / 地址 / 认证）。一个仓库可被多个项目复用。
- **项目**：核心单元 = 仓库+分支 → 服务器+路径 + 有序部署步骤 + 环境变量。
- **模板**：可复用的步骤集合，`{{变量}}` 在导入时填充。

## 部署流程

每次部署引擎自动执行：

1. **代码同步**（内建步骤）：目录没有代码 → 自动 `git clone`；已有 → fetch 并强制同步到项目配置分支的远端最新。回滚时同步到指定历史 commit（始终停留在分支上，不产生 detached HEAD）。
2. 依次执行项目配置的部署步骤（任一步失败，后续全部跳过；运行中可随时取消）。

非 git 项目（纯文件分发等）可在项目设置中勾选「关闭 git 同步」。

### 私有仓库认证

在仓库配置中选择认证方式：

- **Access Token**（推荐）：仓库地址用 `https://` 形式，填入平台的访问令牌（GitHub PAT / GitLab・Gitee 私人令牌）。token 只随单次 git 命令使用，不会写入目标服务器磁盘，日志中自动脱敏。
- **SSH 部署密钥**：仓库地址用 `git@` 形式。到「服务器详情 → 部署公钥」一键生成公钥，添加到 git 平台的 Deploy Key 设置。

## Webhook 自动部署

项目详情页复制 Webhook URL（形如 `http://你的地址:8123/webhook/{项目ID}/{secret}`），配置到 git 平台：

| 平台 | 验证方式 | 配置要点 |
|------|----------|----------|
| GitHub | HMAC-SHA256 | Secret 填项目的 webhook secret，Content type 选 `application/json` |
| Gitea | HMAC-SHA256 | 同上 |
| GitLab | Token 比对 | Secret Token 填项目的 webhook secret |
| Gitee | Token 比对 | WebHook 密码填项目的 webhook secret |

push 后未触发部署？项目详情页「Webhook → 最近触发记录」可看到每次请求被接受/拒绝的原因。

## 公网部署建议

Portkey 本身只跑 HTTP。暴露公网时建议前置反向代理做 HTTPS：

**Caddy（自动证书，推荐）**

```
deploy.example.com {
    reverse_proxy localhost:8123
}
```

**Nginx**

```nginx
server {
    listen 443 ssl;
    server_name deploy.example.com;
    ssl_certificate     /path/fullchain.pem;
    ssl_certificate_key /path/privkey.pem;
    location / {
        proxy_pass http://127.0.0.1:8123;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header X-Forwarded-For $remote_addr;
        # WebSocket（实时日志 / 终端）
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 3600s;
    }
}
```

内置防护：登录失败 5 次锁定 60 秒、WebSocket 同源校验、webhook 签名恒定时间比较、改密码后全部会话失效。请务必使用强登录密码。

## 从旧版本升级注意

引擎已内建「代码同步」步骤。如果你的项目步骤里还有早期模板带入的 **`git pull origin main`，请删除该步骤**——在新流程下它可能把 main 分支错误合入当前部署分支。

## 监控

「监控」页提供三块视图，全部**按需采集、零持久化**——只在你打开页面、点击某台服务器「开始监控」后才建立 SSH 长连采集，关闭即停：

- **服务器资源**：CPU / 内存 / 磁盘 / 负载实时曲线（每 3 秒一帧，浏览器内累积 60 点，关页即弃）。
- **项目状态**：每个项目的存活检查结果、当前部署运行态、最近部署结果，以及「运行日志」实时查看。
- **部署统计**：基于已有部署历史现算的成功率、平均耗时。

**存活检查**（项目设置中可选配置）：

| 方式 | 目标填写 | 检查命令（在目标服务器上执行） |
|------|----------|--------------------------------|
| HTTP | `http://localhost:8080/health` | `curl -sf` 探测，2xx 视为存活 |
| TCP 端口 | `8080` | 探测端口可连接 |
| 进程 | `app.jar` | `pgrep -f` 匹配进程存在 |

**运行日志**：项目设置中填写「运行日志命令」（任意命令，自行决定日志位置），监控页即可实时查看。常见写法：

- 日志文件：`tail -n 200 -f /opt/app/app.log`
- systemd：`journalctl -u myapp -f -n 200`
- PM2：`pm2 logs myapp --lines 200`
- Docker：`docker logs -f --tail 200 myapp`

## 已知限制

- 部署路径不支持包含空格（整条命令管线均未做 shell 引号包装）。
- webhook 触发记录、监控曲线均保存在内存/浏览器，重启或关页后清空。
- 监控存活检查的 TCP 方式依赖目标服务器有 bash（用 `/dev/tcp` 伪设备）。
- 反代场景必须正确传递 `Host` 头（见上方 Nginx 示例），否则 WebSocket 同源校验会拒绝连接。

## 数据与备份

所有状态在 `data/` 目录（TOML 配置 + SSH 密钥 + 部署日志），备份/迁移直接拷贝整个目录即可。servers/repos/projects/templates 的手动修改即时生效；`portkey.toml`（端口/密码/日志策略）修改后需重启。

**页面备份（推荐）**：「系统设置 → 数据备份」可一键**导出**为 zip（含全部服务器/仓库/项目/模板配置与 SSH 私钥，不含部署日志），在另一台实例「**导入**」即可迁移。导入为**覆盖式**（替换同名配置）、即时生效无需重启。⚠ 导出的 zip 含密钥明文，请妥善保管。

## 开发

```bash
go run ./cmd/main.go start          # 后端 :8123
cd web && npm run dev               # 前端 Vite :5173，/api 与 /ws 代理到 :8123
go test ./...                       # 测试
```
