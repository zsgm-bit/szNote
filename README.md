# szNote

[![build](https://github.com/zsgm-bit/szNote/actions/workflows/build.yml/badge.svg)](https://github.com/zsgm-bit/szNote/actions/workflows/build.yml)
[![license](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

![szNote 适合怎么用？](docs/scenarios.png)

szNote 是自托管的网页笔记服务，参考了 [note.ms](https://note.ms)。服务端为 Go 编写的单一二进制，前端资源编译内嵌，无需数据库或外部依赖。每条笔记对应一个 URL 地址，支持 Markdown 编辑、图片粘贴与附件上传，并按设定的有效期自动清除。

## 一、概述

- 服务端基于 Go 标准库实现，编译为单一二进制；前端依赖 marked 与 DOMPurify 内嵌于二进制，构建过程不联网。
- 数据以文件形式持久化于 `./data` 目录，不使用数据库，容器重建后数据保留。
- 每条笔记对应唯一 URL 路径，路径支持自定义。
- 支持站点级密码与笔记级密码，笔记正文可采用 AES-256-GCM 加密存储。
- 采用 Apache License 2.0。

## 二、用途与应用场景

- **临时文本分享**：将文本、日志或配置写入笔记并把链接交付接收方，接收方打开即可读取，内容到期后由系统自动清除。有效期可选 1、3、5、7 天。
- **图片与文件分享**：支持通过 `Ctrl+V` 粘贴剪贴板图片并自动插入正文引用；文件可拖拽至编辑区或附件面板上传。
- **笔记编辑**：提供 Markdown 语法、分屏预览、纯文本模式（避免日志中的 `#`、`*` 被解析）以及代码块高亮与复制。
- **访问控制**：可为单条笔记设置独立密码，正文加密落盘；未持有密码者无法读取内容。
- **自动化集成**：提供 HTTP API，可通过 `curl` 管道读写正文，便于在运维脚本中写入日志或读取结果。

适用场景包括个人自建笔记站、内网文本与文件交换，以及经 HTTPS 反向代理对外提供临时分享服务。

## 三、使用指南

### 3.1 部署与运行

**Docker**

```bash
docker compose up -d --build
```

随后访问 `http://localhost:9720`。Compose 默认仅绑定回环地址 `127.0.0.1`；配置文件以只读方式挂载 `./config.json`，数据写入 `./data`，日志写入 `./logs`。

**单二进制**

从 [Releases](https://github.com/zsgm-bit/szNote/releases) 下载对应平台的压缩包并解压，将 `config.json` 与二进制置于同一目录后执行：

```bash
./sznote                      # Linux / macOS
sznote_windows_amd64.exe      # Windows
```

二进制默认读取当前工作目录下的 `config.json`，可通过 `SZN_CONFIG=/path/to/config.json` 指定其他路径。

**源码构建**

```bash
git clone https://github.com/zsgm-bit/szNote.git
cd szNote
cp config.example.json config.json
make build && ./sznote        # 或使用 make run 构建并运行
```

### 3.2 配置

全部参数集中于 `config.json`。以下为开箱即用的内网免密配置：

```json
{
  "server": {
    "port": 9720,
    "password": "",
    "password_hash": "",
    "session_days": 7,
    "session_idle_minutes": 30
  },
  "storage": {
    "data_dir": "./data",
    "max_note_mb": 5,
    "max_file_mb": 10,
    "inline_preview_kb": 512,
    "max_note_total_mb": 200
  },
  "transfer": {
    "enabled": true,
    "max_file_mb": 10,
    "up_kbps": 100,
    "down_kbps": 100,
    "expire_hours": 24,
    "max_storage_mb": 50,
    "ext_whitelist": [".zip"]
  },
  "policy": {
    "default_ttl_hours": 24,
    "rate_kbps": 100,
    "renew_by_access": false
  },
  "security": {
    "max_login_attempts": 5,
    "lock_minutes": 10,
    "trusted_proxies": ["127.0.0.1", "::1"],
    "rate_rps": 50,
    "allow_anonymous": true
  }
}
```

配置约定：

- 所有字段均可省略，省略时采用内置默认值。完整字段说明见 `config.example.json`（含中文注释）。版本升级时建议基于该文件重新生成 `config.json`，以免遗漏新增字段。
- 配置保存后约 3 秒生效。`port`、`data_dir` 与 `logging` 段不支持热加载，修改后需重启进程。
- Docker 部署中配置文件以只读方式挂载，修改后执行 `docker compose restart`，无需重建镜像。

常用字段：

| 字段 | 默认值 | 说明 |
|---|---|---|
| `server.port` | 9720 | 监听端口 |
| `server.password` / `password_hash` | 空 | 站点密码，二选一；哈希优先，由 `./sznote -hash '密码'` 生成 |
| `server.session_days` / `session_idle_minutes` | 7 / 30 | 会话最长有效天数 / 空闲多少分钟后自动登出（0 表示不启用） |
| `storage.data_dir` | ./data | 数据目录 |
| `storage.max_note_mb` / `max_file_mb` | 5 / 10 | 单条正文上限 / 单个附件上限（MB） |
| `storage.inline_preview_kb` | 512 | 文本附件在线预览上限，超出则改为下载（KB） |
| `storage.max_note_total_mb` | 200 | 单条笔记（正文、附件与历史）总量上限，0 表示不限制 |
| `transfer.enabled` | true | 文件互传开关，关闭后顶栏隐藏「互传」入口 |
| `transfer.max_file_mb` / `max_storage_mb` | 10 / 50 | 单个中转文件上限 / 中转目录总配额（MB） |
| `transfer.up_kbps` / `down_kbps` | 100 / 100 | 全局上下行限速（KB/s），0 表示不限制 |
| `transfer.expire_hours` | 24 | 中转文件保留时长（小时），到期自动清理 |
| `transfer.ext_whitelist` | [".zip"] | 允许中转的扩展名，服务端另校验 zip 的 PK 文件头 |
| `policy.default_ttl_hours` | 24 | 新笔记默认有效期，仅接受 24 / 72 / 120 / 168 |
| `policy.renew_by_access` | false | 到期口径。`false`：按创建时间硬到期，到期必删，访问 / 下载 / 导出均不续期；`true`：恢复旧行为，每次访问把到期时间向后推 |
| `policy.rate_kbps` | 100 | 每连接下载限速，内网环境建议设为 0 |
| `security.max_login_attempts` / `lock_minutes` | 5 / 10 | 同一 IP 允许的连续登录失败次数 / 锁定时长（分钟） |
| `security.trusted_proxies` | 127.0.0.1, ::1 | 可信反向代理地址，命中后才解析 `X-Forwarded-For` 获取真实客户端 IP |
| `security.rate_rps` | 50 | 每 IP 全局请求速率上限（req/s） |
| `security.allow_anonymous` | true | 是否允许无密码匿名访问；公网部署应设密码并改为 false |

单个参数可由环境变量覆盖（`SZN_` 前缀，兼容旧版 `QN_` 前缀）：`SZN_CONFIG`、`SZN_PORT`、`SZN_PASSWORD`、`SZN_DATA`、`SZN_TTL_HOURS`、`SZN_RENEW_BY_ACCESS`、`SZN_LOG_DIR`、`SZN_LOG_ENABLED`、`SZN_AUDIT_READS`、`SZN_RATE_KBPS`、`SZN_UPDATE_API`。`SZN_RENEW_BY_ACCESS=1` 与 `policy.renew_by_access=true` 等价。

密码哈希生成方式：

```bash
./sznote -hash '你的密码'
# 输出形如 pbkdf2$210000$<salt>$<hash>，整行填入 server.password_hash
```

公网部署前，应配置 `password_hash`、将 `security.allow_anonymous` 改为 `false`，并部署 Nginx 或 Caddy 等反向代理以提供 HTTPS（服务本身不提供 TLS）。反向代理需透传 `Host` 请求头，否则同源校验将拒绝写操作；代理地址应加入 `security.trusted_proxies`，以便限速与登录锁定获取真实客户端 IP。

### 3.3 命令行读写

```bash
B=http://127.0.0.1:9720

cat 1.txt | curl -T - $B/api/mynote/raw    # PUT 覆盖正文
curl -T 1.txt $B/mynote                    # PUT 覆盖（路径别名）

echo '新日志' | curl -X POST --data-binary @- $B/api/mynote/raw            # POST 追加到末尾
curl -X POST --data-binary @- "$B/api/mynote/raw?op=insert&line=3"         # 插到第 3 行前
curl -X POST --data-binary @- "$B/api/mynote/raw?op=replace&line=3"        # 替换第 3 行
curl -X POST "$B/api/mynote/raw?op=delete&line=3"                          # 删除第 3 行
curl $B/api/mynote/raw                     # 读取正文
curl -I $B/api/mynote/raw                  # 仅查看元信息

# 启用密码时先登录获取 Cookie
curl -s -c ck -d '{"password":"你的密码"}' $B/api/login
curl -b ck -T 1.txt $B/api/mynote/raw
```

路径中的 `mynote` 可替换为任意 6 至 64 位字母、数字、连字符或下划线。`PUT` 整篇覆盖（原有语义不变），`POST` 在现有正文上追加或按行编辑，两者均可用路径别名 `/{slug}`。

`POST` 的写入模式由 `op` 与 `line` 决定，行号从 1 起：

| 参数 | 含义 |
|---|---|
| 省略 `op` | 追加到正文末尾 |
| `op=insert&line=N` | 在第 N 行之前插入请求体作为新行；N 超过总行数则追加到末尾 |
| `op=replace&line=N` | 用请求体替换第 N 行 |
| `op=delete&line=N` | 删除第 N 行（忽略请求体） |

请求体按原样拼接，不自动补换行：需要换行请在请求体中自行带上。行按 `\n` 切分，行内行尾的 `\r` 保留，CRLF 文本整行编辑不会拆散。`replace` / `delete` 的行号越界、`line` 非正整数或 `op` 非法均返回 400 且不改动正文。加密笔记会先解密再编辑、最后重新加密落盘；追加后正文超过 `storage.max_note_mb` 返回 413。

写入时可附加查询参数 `?ttl=168`（7 天）与 `?plain=true`（纯文本）。多人编辑同一条笔记时，先通过 `curl -I ...raw` 读取响应头 `X-Note-Rev`，写入时携带 `?rev=N`：版本不符则服务端返回 409 且不改动正文；确认需要覆盖时追加 `force=1`，被覆盖的旧正文自动进入历史，可通过 `GET /api/mynote/history` 找回。

### 3.4 HTTP API

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | /api/health | 健康检查，返回是否启用密码及各上限 |
| POST | /api/login · /api/logout | 登录、退出 |
| GET | /api/session | 会话探测 |
| GET | /api/{slug} | 读取笔记（正文、附件、ttl、rev 等）；加密笔记需 `X-Note-Password` 请求头 |
| PUT | /api/{slug} | 保存笔记，请求体含 content / ttl_hours / plain / rev / force |
| GET | /api/{slug}/raw | 以纯文本读取正文，兼容 `curl` |
| PUT | /api/{slug}/raw | 整篇覆盖正文，可选参数 `?ttl=` 与 `?plain=` |
| POST | /api/{slug}/raw | 追加或行级编辑：`?op=insert\|replace\|delete&line=N`，省略 `op` 即追加到末尾 |
| POST | /api/{slug}/upload | 上传附件（multipart，字段名 file） |
| DELETE | /api/{slug}/file/{name} | 删除附件 |
| POST | /api/{slug}/password | 设置、修改或移除笔记密码 |
| GET | /api/{slug}/ntok | 签发有效期 15 分钟的附件令牌 |
| GET | /api/{slug}/export | 导出 zip 压缩包 |
| GET | /api/{slug}/history | 列出历史快照；`/{rev}` 读取指定版本 |
| GET | /f/{slug}/{name} | 访问附件 |
| POST | /api/transfer/init | 创建或续接互传会话 |
| PUT | /api/transfer/{code}/chunk?offset=N | 追加数据块，支持断点续传 |
| POST | /api/transfer/{code}/complete | 完成发送 |
| GET | /api/transfer/list · /api/transfer/info · /api/transfer/download | 列出、查询与下载 |
| DELETE | /api/transfer/{code} | 撤回互传文件 |

除 `health` 与 `login` 外，启用密码后所有接口均需携带登录 Cookie。`default_ttl_hours` 仅接受 24 / 72 / 120 / 168。

### 3.5 数据存储

每条笔记对应 `data/notes/<地址>/` 下的一个独立目录：

```
data/notes/<地址>/
├── note.md      正文
├── meta.json    元数据：ttl、plain、rev、created_at（到期基准）
├── files/       附件
└── history/     被强制覆盖时保留的旧正文，最多 10 份
```

互传文件位于 `data/transfers/`。到期后整目录删除，正文、附件与历史快照一并清除。正文与 meta 采用带事务标记的写盘机制：正常路径写入完成后清除标记；若进程在两次 rename 之间崩溃，启动时依据标记回滚或补写，以保证两者一致。

到期口径默认为硬到期：笔记首次写入时在 `meta.json` 记录 `created_at`，到期时间由此加上有效期得出；打开笔记、下载附件与导出压缩包都不会改变该时间。到期判定在请求入口即时执行，后台清理任务每 5 分钟再兜底扫描一次；到期笔记一经访问即删除并返回空内容或 404。历史数据缺少 `created_at` 时以正文文件的修改时间为准，下一次写入后转为硬到期。将 `policy.renew_by_access` 设为 `true` 可恢复旧行为：以最后使用时间计算到期，持续访问则无限期保留。该模式存在数据长期不删除的风险，仅在确有需要时启用。

日志单独存放，不纳入笔记目录，不受 TTL 清理影响：

```
logs/
├── system.log   启动、配置加载、异常与清理任务
├── audit.log    操作日志，JSON Lines 格式，带 HMAC 哈希链
└── .audit.key   链校验密钥（权限 0600，不可删除或外泄）
```

操作日志仅记录状态变更与鉴权事件，不记录密码、Cookie、正文内容以及 URL 的 query 部分。执行 `./sznote -verify-audit [目录]` 可离线校验日志是否被删改，退出码 0 表示完整、1 表示校验失败。日志磁盘占用设有上限（默认约 44MB），按大小自动轮转。`logging` 段为可选项，配置中省略时采用默认值。

### 3.6 开发

```bash
make vet      # 执行 go vet
make build    # 构建当前平台二进制
make cross    # 交叉编译 6 个平台至 dist/
make docker   # 构建本地镜像 sznote:local
make clean
```

目录结构：

```
main.go / logging.go / update.go   后端
static/                前端（HTML/CSS/JS，内嵌 marked、DOMPurify）
config.json            实际生效的配置
config.default.json    发布默认配置，打包时改名为 config.json
config.example.json    带注释的配置模板
Dockerfile / docker-compose.yml / Makefile
.github/workflows/build.yml
```

向 main 分支推送或推送 `v*` 标签时触发 GitHub Actions：执行 vet 与冒烟测试、交叉编译各平台、构建并推送 `ghcr.io/zsgm-bit/sznote` 镜像；推送标签时另行创建 Release，并附各平台压缩包与校验和文件。

### 3.7 版本更新

程序内置版本检查与一键自更新。当前版本由构建时注入，执行 `./sznote -version` 可查看。

- 版本检查：`GET /api/version` 为公开接口，返回当前版本、最新发布版本、发布说明链接及是否支持自更新；结果缓存 30 分钟，`?force=1` 可强制刷新。网络不可达时返回 `error` 字段，不影响笔记功能。
- 更新提示：首页底部与编辑器顶栏的更新入口在有新版本时显示提示点。点击可查看发布说明、打开发布页，或执行一键更新。
- 一键更新：`POST /api/update` 需登录且同源。流程为下载对应平台的发布包、用发布包内 `checksums.txt` 校验 SHA-256、解压并试运行新二进制（版本不匹配即取消）、替换可执行文件，最后由独立守护脚本等待旧进程退出并拉起新进程。页面会轮询健康检查，服务恢复后自动刷新。
- 容器部署：容器内替换二进制无法持久化，接口返回明确的 `docker compose pull && docker compose up -d` 指引，前端展示为升级命令，不执行进程内替换。
- 私有镜像：可将 `SZN_UPDATE_API` 指向自建的 releases 接口，其余检查逻辑不变。

版本升级不会写入或覆盖 `config.json` 与 `data/`。发布包内二进制均已注入对应版本号；源码直接构建（未注入）显示 `dev`，此时只报告最新版本，不提示升级。

### 3.8 故障排查

- 启动提示「拒绝启动：无访问密码」：配置 `password` 或 `password_hash`；内网环境可将 `allow_anonymous` 设为 `true`。
- 修改 `config.json` 未生效：重启进程；`logging` 段仅在重启时生效。
- 日志文本导致 Markdown 排版异常：在顶栏将编辑模式切换为纯文本。
- 上传被拒并提示类型不允许：html、svg 等主动内容格式被禁止，网页代码应以正文形式提交或打包为 zip。
- 预览中外部图片不显示：CSP 仅允许本站附件与 `data:` 图片，需先将图片以附件形式上传。
- 互传提示缺少 PK 文件头：白名单仅放行 zip 且校验 zip 文件头，修改扩展名无效。
- 互传速率未达预期：`up_kbps` 与 `down_kbps` 为全局共享限速，多用户并发时带宽分摊；内网环境可设为 0 取消限速。
- 遗忘站点密码：重新生成哈希并填入 `password_hash` 后重启，该操作会吊销全部已登录会话。
- 公网反代下保存提示「保存失败：已拒绝跨站请求」：这是同源校验把反代改写后的 `Host` 当成了跨站。服务端已优先采用浏览器自带的 `Sec-Fetch-Site` 判断，绝大多数现代浏览器可直接正常保存。若仍被拒，请在反代上透传对外域名：Nginx 追加 `proxy_set_header Host $host;`、`proxy_set_header X-Forwarded-Host $host;` 与 `proxy_set_header X-Forwarded-Proto $scheme;`，并把反代来源 IP 加入配置 `security.trusted_proxies`（默认仅信任 `127.0.0.1`、`::1`）。未走浏览器时（curl/CLI）不带这些头，写入保持兼容。

## 许可

Apache License 2.0，使用时保留版权、许可与 NOTICE 声明（见 [LICENSE](LICENSE) 与 [NOTICE](NOTICE)）。
