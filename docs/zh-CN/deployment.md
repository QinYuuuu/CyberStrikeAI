# 部署指南

本文说明 CyberStrikeAI 的常见部署方式。生产环境部署前，请先阅读 [安全模型](security-model.md)，确认授权范围、认证、HITL、审计和高风险功能开关。

## 部署前准备

基础依赖：

- Go：用于源码运行或构建二进制。
- Python：部分 MCP 服务或工具脚本需要 Python 运行环境。
- SQLite：默认使用文件型数据库，无需单独服务。
- 安全工具：`tools/` 中的 YAML 只是工具定义，实际命令如 `nmap`、`sqlmap`、`nuclei` 仍需安装到系统 PATH。
- 模型服务：至少配置一个 `ai.channels` 通道；`provider: openai_compatible` 适用于 OpenAI 兼容 API，`provider: claude` 使用 Pi 原生 Claude 组件。

`run.sh` 与 Compose 的运行目录：

```text
CyberStrikeAI-main/
  app/
    config.yaml
    data/
    tmp/
    log/
    chat_uploads/
    tools/
    roles/
    skills/
    agents/
    knowledge_base/
```

升级前应停止服务并备份整个 `app/`。仓库根目录的默认资源仍用于构建镜像；本机 `run.sh` 通过符号链接复用前端和运行时构建资源。下文直接运行二进制或 `go run` 的示例仍使用传统根目录布局。

## 快速启动

仓库提供 `run.sh`，适合本地体验和小规模部署：

```bash
chmod +x run.sh && ./run.sh
```

`run.sh` 在仓库根目录构建，然后进入 `app/` 启动，默认使用 `app/config.yaml`。数据库、日志、上传文件和临时工作区均在 `app/` 下，与 Compose 共用，二者不可同时运行。首次启动只复制尚不存在的资源目录，保留已有配置及自定义内容；前端、Pi 运行时等构建资源通过符号链接复用。额外 `-config` 的相对路径也以 `app/` 为基准，`--http`、`--https` 和 `--reset-admin-password` 均适用。

当前 Web/CLI 一键更新要求配置目录就是 Git 仓库根目录，因此此布局需在仓库根目录更新源码后重新执行 `./run.sh`。

默认配置中 `server.tls_enabled: true` 且 `tls_auto_self_sign: true`，访问地址通常是：

```text
https://127.0.0.1:8080/
```

自签证书会触发浏览器安全提示，这是本地测试的正常现象。生产环境建议配置真实证书。

自动生成的证书和私钥保存在配置目录下的 `data/tls/self-signed.pem`，后续启动和一键更新都会复用。首次从内存自签版本升级时会生成新的证书。需要轮换时，先停止服务并移走此文件，下次启动会生成新的证书。

`run.sh` 是最常用的启动入口，适合：

- 本机体验。
- 开发调试。
- 小团队临时内网使用。
- 升级后快速验证新版是否能启动。

如果需要长期运行、开机自启、日志托管或进程崩溃自动恢复，建议改用 systemd 托管二进制。

## Docker Compose

仓库提供 `Dockerfile` 和 `docker-compose.yml`，将服务与工具环境部署为 Linux 容器。需要 Docker Engine 和 Compose v2；Windows 上使用支持 Linux 容器的 Docker 环境。

在仓库根目录准备统一的 `app/` 目录。已有 Compose 部署应先执行 `docker compose down`，再复制旧目录，避免复制正在写入的数据库或工作区。以下命令保留已有 `app/` 内容，并优先沿用根目录的 `config.yaml`：

```bash
mkdir -p app
if [ ! -e app/config.yaml ]; then
  if [ -f config.yaml ]; then
    cp config.yaml app/config.yaml
  else
    cp config.example.yaml app/config.yaml
  fi
fi
for dir in data tools roles skills agents knowledge_base tmp log chat_uploads; do
  if [ ! -e "app/$dir" ]; then
    if [ -d "$dir" ]; then
      cp -a "$dir" "app/$dir"
    else
      mkdir -p "app/$dir"
    fi
  fi
done
```

Windows PowerShell 对应命令：

```powershell
New-Item -ItemType Directory -Force app | Out-Null
if (-not (Test-Path app/config.yaml)) {
    $configSource = if (Test-Path config.yaml) { 'config.yaml' } else { 'config.example.yaml' }
    Copy-Item $configSource app/config.yaml
}
foreach ($dir in @('data', 'tools', 'roles', 'skills', 'agents', 'knowledge_base', 'tmp', 'log', 'chat_uploads')) {
    if (-not (Test-Path "app/$dir")) {
        if (Test-Path $dir -PathType Container) {
            Copy-Item $dir "app/$dir" -Recurse
        } else {
            New-Item -ItemType Directory "app/$dir" | Out-Null
        }
    }
}
```

不要省略默认资源的复制：空的宿主目录会遮住镜像中的工具、角色、技能等文件。若目标子目录已经存在但不完整，请手动补齐所需文件。编辑 `app/config.yaml` 配置模型通道的 API 地址、密钥和模型，保留 `server.host: 0.0.0.0`、`server.port: 8080`，然后启动：

```bash
docker compose up -d --build
docker compose logs -f cyberstrikeai
```

Docker 构建默认使用国内 Go 依赖源 `https://goproxy.cn,direct`，直接执行上述命令即可。需要其他源时，可通过 `docker compose build --build-arg GOPROXY=<源地址>` 覆盖。

Compose 会自动将终端环境或根目录 `.env` 中的 `HTTP_PROXY`、`HTTPS_PROXY`、`NO_PROXY`（也支持小写名称）传给构建步骤，无需重复填写 `--build-arg`。设置后直接执行 `docker compose up -d --build` 即可。代理地址必须能从构建容器访问；默认桥接网络下，`127.0.0.1` 指向容器自身。这些变量用于镜像构建，不会配置运行中服务的代理。

当前 Compose 使用 `--http`，默认访问 `http://127.0.0.1:8080/`。首次使用在日志的 `ADMIN SETUP REQUIRED` 下展示一次管理员密码。`docker compose ps` 可查看 HTTP 健康检查状态。

端口默认只绑定宿主机 `127.0.0.1`。如需修改宿主端口或允许局域网访问，在仓库根目录 `.env` 中设置：

```dotenv
CYBERSTRIKE_BIND_IP=0.0.0.0
CYBERSTRIKE_PORT=8088
```

容器内端口默认仍为 `8080`。若修改了 `app/config.yaml` 中的 `server.port`，还需在 `.env` 中将 `CYBERSTRIKE_CONTAINER_PORT` 设置为相同值；端口映射和健康检查会同步使用该值。例如服务端口和访问端口都用 `9090` 时，设置 `CYBERSTRIKE_PORT=9090` 和 `CYBERSTRIKE_CONTAINER_PORT=9090`。MCP 的 `8081` 和其他监听端口没有默认发布；需要时在 Compose 的 `ports` 中增加对应 TCP/UDP 映射，并将相应服务监听地址设为 `0.0.0.0`。

**持久化：** 所有绑定挂载的宿主机路径均位于仓库的 `app/` 下：配置为 `app/config.yaml`，数据库为 `app/data/`，日志、临时文件、上传文件与资源分别为 `app/log/`、`app/tmp/`、`app/chat_uploads/`、`app/tools/`、`app/roles/`、`app/skills/`、`app/agents/` 和 `app/knowledge_base/`。各路径分别挂载到容器内 `/app/` 下的对应位置，不挂载整个宿主机 `app/`，因此没有父子目录重叠。上述初始化命令会将旧 `data/` 复制到 `app/data/`，原目录保留。Web 界面保存的配置、自定义内容与工作区会保留。不要同时使用本机 `run.sh` 和容器读写同一套数据库。Linux 下容器默认以 root 运行，新文件可能归 root 所有。

镜像包含 Go、Node.js/Pi、Python 虚拟环境、`requirements.txt` 依赖，以及 nmap、curl、git、ripgrep、DNS 查询等基础命令。`tools/` 的外部工具并未全部安装；额外工具应添加到 Dockerfile 或派生镜像中。工具执行发生在容器内，宿主机安装的工具不会自动可用。默认不挂载 Docker socket，不开启 privileged；需要特殊网络能力的工具应单独验证和配置。

停止与更新：

```bash
docker compose down
# 更新仓库源码后重新构建并启动
docker compose up -d --build
```

`down` 保留上述宿主目录。容器部署通过重建镜像升级，不使用 Web 界面的源码一键更新。备份时先停止服务，再备份整个 `app/` 目录。升级后若需同步仓库中的工具、角色等默认资源，请选择性合并到 `app/` 对应子目录，保留自定义内容。`.dockerignore` 排除本地配置、密钥、数据库和运行数据。

## 源码运行

适合开发调试。源码安装需要 Node.js 22 和 npm。`run.sh` 会在前端产物缺失或源码更新时构建前端。

```bash
go run ./cmd/server --config config.yaml
```

如果依赖下载较慢，可以先配置 Go 代理：

```bash
go env -w GOPROXY=https://goproxy.cn,direct
```

## 构建二进制

```bash
go build -o cyberstrike-ai ./cmd/server
./cyberstrike-ai --config config.yaml
```

交付二进制时仍需要携带：

- `web/static/`
- `tools/`
- `roles/`
- `skills/`
- `agents/`
- `config.yaml`

## HTTPS

本地测试可以使用自签：

```yaml
server:
  tls_enabled: true
  tls_auto_self_sign: true
```

生产环境建议使用证书文件：

```yaml
server:
  host: 0.0.0.0
  port: 8080
  tls_enabled: true
  tls_cert_path: /etc/letsencrypt/live/example.com/fullchain.pem
  tls_key_path: /etc/letsencrypt/live/example.com/privkey.pem
```

启用 TLS 后，同端口 HTTP 请求默认会 308 跳转到 HTTPS。若前面有反向代理负责 TLS，可以关闭应用内 TLS，在代理层处理 HTTPS。

## 反向代理

Nginx 示例：

```nginx
server {
    listen 443 ssl http2;
    server_name cyberstrike.example.com;

    ssl_certificate /etc/letsencrypt/live/cyberstrike.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/cyberstrike.example.com/privkey.pem;

    client_max_body_size 200m;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_buffering off;
    }
}
```

`proxy_buffering off` 对 SSE 流式输出和 WebSocket 终端更友好。

## systemd

示例服务：

```ini
[Unit]
Description=CyberStrikeAI
After=network.target

[Service]
Type=simple
WorkingDirectory=/opt/CyberStrikeAI
ExecStart=/opt/CyberStrikeAI/cyberstrike-ai --config /opt/CyberStrikeAI/config.yaml
Restart=on-failure
RestartSec=5
Environment=GIN_MODE=release

[Install]
WantedBy=multi-user.target
```

启用：

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now cyberstrikeai
sudo journalctl -u cyberstrikeai -f
```

## 数据与备份

`run.sh` 与 Compose 应备份整个 `app/`；以下路径相对于实际运行目录。根目录另行保留的 `config.yaml.backup` 也应备份。

重点备份：

- `config.yaml`
- `data/conversations.db`
- `data/knowledge.db`
- `data/pi-sessions/`
- 自定义 `tools/roles/skills/agents/knowledge_base`
- 上传文件目录 `chat_uploads/`

SQLite 热备份时最好先停止服务，或至少复制 `*.db`、`*.db-wal`、`*.db-shm` 三类文件。

## 升级

`app/` 布局请先停止服务并备份 `app/`，然后在仓库根目录更新源码，重新运行 `./run.sh` 或 `docker compose up -d --build`。以下一键更新说明适用于配置与二进制均位于仓库根目录的传统布局。

**优先用平台自带的「一键更新」**（控制台「系统设置 → 一键更新」、`POST /api/system/update/apply`、
或键盘上的 `./cyberstrike-ai -update`）。它从**更新源仓库**（默认官方仓库
`https://github.com/AIPentest/CyberStrikeAI.git`，可一处配置改成自己的二开或镜像）拉取该仓库默认分支的
最新代码：fetch → 快进合并 → `go build` → 原子换二进制（旧的留作 `cyberstrike-ai.prev`），并把
`roles/ skills/ tools/ agents/ knowledge_base/ data/ config.yaml` 等运维者内容先暂存再放回，结果里点名
保留了哪些文件。本地源码有改动、或本地历史与更新源分叉时它会拒绝并说明原因，而不是硬来。
构建失败或本机没有 Go 工具链时源码照样更新、二进制保持原样：欠编译会记在安装目录（`.update-build-pending`）
并被页面标出，装好 go 后再点一次「一键更新」即补编译。
细节见 [开发者指南](developer-guide.md) 的「一键更新」一节。

在 macOS/Linux 上，从配置文件同目录的 `cyberstrike-ai` 启动时，点击「一键更新」后，控制台在构建成功时自动切换到新二进制。
构建期间旧服务继续提供服务；切换时连接会短暂中断，页面在新服务应答后自动刷新并沿用仍然有效的登录会话。
这一步不依赖 systemd 或 launchd；长期部署仍建议用守护进程做开机自启和异常恢复。通过 API 或命令行换过
二进制后，可以在支持自动切换的安装上用控制台的「立即重启服务」启用磁盘上的版本。

更新源是 `config.yaml` `update` 段里的**一个仓库地址**（`repo`），也可以直接在控制台「一键更新」页填写保存：
想跟随官方仓库、自己的二开、别人的二开或镜像，改的都是这一处；不写就是官方仓库。**用 Release 包解压安装、
目录里没有 git 的**，在同一页点「预览并接入」（不配置也能用默认的官方仓库）：预览先列出会被目标版本替换的
文件与会保留的运维者内容，被替换的都会备份在 `.update-backup/<唯一备份目录>/overwritten/`，确认后目录成为可一键
更新的正常安装。

`upgrade.sh` 仍然可用，它现在只是这条实现的薄壳，并按安装形态分两条路：

- **本目录是 git 工作树**：直接调用 `./cyberstrike-ai -update`（还没有二进制时先
  `go build -o cyberstrike-ai ./cmd/server` 再更新；两者都没有就明确报错并说明怎么装 Go）。
  `--check` 只检查不改动，走 `-check-update`。
- **本目录不是 git 工作树**（Release tarball 安装）：才回落到"下载 Release 包 + `rsync --delete`"的老路径。
  此时源码仓库取自 `--repo owner/name` 或环境变量 `GITHUB_REPO`，两者都没给才用内置默认值，
  并且会打一行警告说明代码正从哪个仓库取。`config.yaml`、`data/`、`tools/`、`roles/`、`skills/`、
  `agents/`、`venv/`（`--no-venv` 可关闭）以及回滚点 `.update-backup/`、`.update-state.json`、
  `cyberstrike-ai.prev` 都在 rsync 的保留名单里，不会被 `--delete` 顺手删掉。

推荐流程：

1. 停止服务。
2. 备份 `config.yaml`、`data/` 和自定义目录。
3. 拉取或替换新版代码/二进制。
4. 保留原配置，按新版 `config.yaml` 示例补新增字段。
5. 启动服务，检查登录、模型测试、工具列表、知识库状态。

一键更新只做 3（以及需要时的换二进制），1/2/4/5 仍是运维者的判断：数据库结构变更不会因为二进制换了
就自动兼容。`upgrade.sh` 适合无兼容性问题的快速升级；生产环境仍建议先备份再运行。
Python 依赖方面：`venv/` 由 `run.sh` 自动创建和管理，保留它就不会被升级打掉；用 `--no-venv` 才会删除并由
`run.sh` 重装。

## 回滚

一键更新自带回滚点：`./cyberstrike-ai -update-rollback` 或页面上的回滚按钮，会撤到那次更新前的提交并把
`cyberstrike-ai.prev` 换回原位；它只在"HEAD 仍是那次更新写下的提交"时才执行，之后的工作不会被顺手抹掉。
被暂存过的内容也留在 `.update-backup/<唯一备份目录>/` 里。

除此之外，回滚时同时恢复：

- 上一版本二进制或代码。
- 升级前的 `config.yaml`。
- 升级前的 `data/`。

如果新版已经写入数据库结构变更，单独回滚二进制可能不够，建议整体恢复备份。

## 生产部署决策表

| 场景 | 推荐部署 | 关键配置 | 不建议 |
| --- | --- | --- | --- |
| 单人本机测试 | `./run.sh` + 自签 HTTPS | `tls_auto_self_sign: true` | 暴露公网 |
| 小团队内网 | 二进制 + systemd + 内网 HTTPS | 强密码、审计、备份、限制来源 IP | 所有人共用弱密码 |
| 生产红队平台 | 反向代理 + 独立运行用户 + 日志采集 | 真实证书、反向代理认证、C2 按需启用 | Web 管理面直连公网 |
| 只做知识库/对话 | 关闭 C2，禁用不需要的外部 MCP | `c2.enabled: false` | 默认开启所有高风险模块 |
| 多工具自动化 | 独立工作目录 + HITL + 工具白名单 | `workspace_root_dir`、`hitl`、`monitor` | 让 Agent 拥有全局 Shell 权限且免审批 |

## 运行时文件分层

部署时最容易出问题的是“代码、配置、运行数据混在一起”。建议按下面方式理解：

- 可替换：二进制、`web/`、默认 `tools/roles/skills/agents/docs`。
- 必须保留：`config.yaml`、`data/`、自定义工具/角色/技能/子代理、`knowledge_base/`、`chat_uploads/`。
- `data/pi-sessions/` 是会话数据，应与数据库共同备份，通过对话删除机制清理，不能当作缓存直接删除。临时 workspace、旧 payload 和工具记录按保留策略处理。

升级时如果覆盖整个目录，应先把自定义目录和 `data/` 移出或备份。很多“升级后配置丢了”的问题，本质是把运行态文件当成发布包的一部分覆盖掉。

## 启动后验收清单

启动成功不代表可用，至少做下面检查：

1. 打开 `/`，确认 HTTPS/反向代理没有跳转循环。
2. 登录后访问 `/api/auth/validate`，确认会话可用。
3. 系统设置中执行模型测试。
4. 打开工具列表，确认 `tools/` 被加载，核心工具 schema 正常。
5. 若启用知识库，访问知识库页，确认 `index-status` 正常。
6. 若启用外部 MCP，查看外部 MCP 状态和工具是否出现在对话侧。
7. 若启用 C2，只在授权网络启动一个测试 listener，并确认停止/删除正常。
8. 查看审计页面，确认登录和配置读取有记录。

## 反向代理容易踩的坑

- SSE 被缓冲：表现为 Agent 一直不输出，结束时一次性吐出。关闭 `proxy_buffering`。
- WebSocket 失败：终端或事件流异常。检查 `Upgrade` 和 `Connection` 头。
- HTTPS 混用：应用内 TLS 和 Nginx TLS 同时启用时，`proxy_pass` 协议必须匹配。
- 上传失败：调大 `client_max_body_size`，并检查应用侧上传限制。
- 308 循环：如果应用启用同端口 HTTPS 跳转，而代理又用 HTTP 回源，需要关闭应用 TLS 或改代理回源 HTTPS。

## 源码锚点

- 服务组装和路由：`internal/app/app.go`
- HTTPS 和自签证书：`internal/app/main_server_tls.go`
- HTTP 到 HTTPS 跳转：`internal/app/main_server_http_redirect.go`
- 配置结构和默认值：`internal/config/config.go`
- 配置应用逻辑：`internal/handler/config.go`
