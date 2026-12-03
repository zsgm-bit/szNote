# szNote

[![build](https://github.com/zsgm-bit/szNote/actions/workflows/build.yml/badge.svg)](https://github.com/zsgm-bit/szNote/actions/workflows/build.yml)
[![license](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

![szNote 适用场景](docs/scenarios.png)

类 [note.ms](https://note.ms) 的自托管网页笔记服务：Go 前后端一体、单二进制、零第三方依赖。
打开 `http://your-host:9720/任意地址` 就能写 Markdown、贴图、传文件，到期自动删除。

## 特性

- **短链 / 自定义地址**：`http://<host>:9720/39gj29` 或 `/自定义名`（字母数字、`-`、`_`，最短 6 位、最长 64 位）
- **站点密码保护**：设置密码后，阅读 / 编辑 / 上传统一登录；密码支持明文或 PBKDF2 哈希（`sznote -hash` 生成，推荐）；会话存服务端（退出登录 / 重启即吊销），**空闲超时自动登出**（默认 30 分钟无操作即吊销，页面主动提示重新登录），Cookie 带 `HttpOnly + SameSite=Strict`，HTTPS 下自动加 `Secure`；连续失败 5 次锁 IP 10 分钟
- **单笔记密码**：顶栏「锁定」给单条笔记单独加锁——正文以 AES-256-GCM **加密落盘**（PBKDF2 派生密钥 + 认证标签防篡改，磁盘上不存明文），密码经 `X-Note-Password` 头随读 / 写 / 导出请求发送，密码错时计入登录失败锁定；密码在本标签页 sessionStorage 临时保存；**附件访问（下载 / 上传 / 删除）同样需要密码**——预览图片与下载链接改用 15 分钟有效的短时令牌（`?ntok=`，改密即作废，令牌与当前密码哈希绑定）——注意 `?ntok=` 会出现在反向代理 access log 里，属可接受的小暴露面；附件本体不加密；公网部署密码明文过网，请配 HTTPS
- **Markdown 工具栏**：加粗 / 斜体 / 标题循环（无→h1→…→h6→无）/ 链接 / 图片一键插入，`Ctrl+B` / `Ctrl+I` / `Ctrl+K` 快捷键同效；工具栏**只允许待在编辑卡标题栏内、紧贴「Markdown」胶囊右侧并垂直居中**，宽度不足时整排自动隐藏（宁可少一排按钮，也不会被挤到卡片外），纯文本模式与全屏预览下同样隐藏
- **可停靠附件面板**：顶栏「附件」开关；钉住后常驻（可拖宽），取消钉住变为临时浮层（点面板外自动收起），收起后留右侧窄边条一键展开；**≤900px 一律变右侧抽屉并带半透明遮罩**（点遮罩即收起，遮罩下的正文不可误触，钉住按钮在这种形态下隐藏）；面板偏好（钉住 / 开合）存本机浏览器。附件按类型着色（图片 / PDF / 压缩包 / 其他），悬停显示「下载 / 删除」
- **顶栏自动隐藏 / 钉住**：顶栏 56px 常占一行影响阅读，默认**往下滚正文时自动收起**（编辑区与预览区的滚动各自判定，向上滚、鼠标顶到窗口上沿、焦点回到顶栏或按 `Esc` 立即回来）；点顶栏最左侧的**图钉**可钉住常驻，状态存本机浏览器；收起时正文自动上提，不留空白条。顶栏不再显示笔记地址（地址看浏览器 URL 即可），手机上隐藏图钉与装饰分隔线以留出间距
- **Markdown + 三态视图**：顶栏中间胶囊**点文字=循环切换**（编辑 → 分屏 → 预览 → 编辑），**点右侧小箭头=下拉菜单**直接选，当前项高亮；纯文本模式下没有「预览」，循环与菜单都只剩编辑 / 分屏两态；切换动效与 `Ctrl+P` 循环切换保持不变
- **状态栏**：保存状态圆点（已保存绿 / 有改动橙 / 传输中蓝 / 失败红）+ 正文字数与行数
- **纯文本模式**：点编辑卡标题栏的「Markdown」胶囊一键切纯文本（每个笔记独立记忆），不解析 Markdown，日志里的 `#`、`*`、`_` 原样保留；模式只由胶囊文案体现，不再额外占一条提示栏
- **正文编码 / 回到顶部**：编辑卡标题栏右侧的「编码」下拉可选 `UTF-8`（默认）/ `UTF-8 BOM` / `UTF-16LE`，选择存本机浏览器；**编辑框右下角**有一个悬浮的**回到顶部**圆形按钮（Markdown / 纯文本共用，图标取自用户提供的 SVG），滚过一段才出现、回顶后自动隐藏；预览卡没有单独的回到顶部按钮
- **图片粘贴 / 拖拽**：`Ctrl+V` 贴截图自动上传并插入引用；拖到编辑区插引用，拖到右侧附件栏只存不插
- **代码友好**：代码块不折行、`tab-size: 4`，右上角一键「复制」，复制内容保留原始缩进与换行，粘到 Linux `bash` 或 Windows `cmd`/PowerShell 均可直接执行
- **命令行读写**：`cat 1.txt | curl -T - http://host:9720/api/mynote/raw` 写入，`curl http://host:9720/api/mynote/raw` 取回正文，便于脚本与运维集成
- **文本附件在线预览**：`.log` `.txt` `.conf` `.yml` `.sh` `.ps1` 等直接按 UTF-8 纯文本打开（≤ 512KB 内嵌，更大改下载），无需先落地再看
- **正文上限 5MB**：长日志、长输出可直接整段贴进正文（超过返回 413 并提示具体上限），更大内容走附件
- **有效期 1 / 3 / 5 / 7 天**：按笔记选择，以最后一次查看 / 保存 / 上传为记账起点，到期整文件夹删除（服务端白名单校验）
- **整包导出 zip**：正文 + 全部附件一键打包
- **多人并发软锁**：保存携带 `rev` 版本号（乐观锁），笔记被他人修改后保存返回 409，前端弹冲突窗口让用户显式选择「以我的版本覆盖 / 加载服务器版本」，杜绝静默覆盖；被强制覆盖的旧正文自动快照进 `history/`（保留最近 10 份，受保护笔记同样加密且随改密重加密），可通过 history 接口找回
- **日志与审计**：系统日志（运行状态 / 异常）与操作日志（登录、保存、改密、附件、导出、互传）**分开落盘**；操作日志是结构化 JSONL + HMAC 哈希链，`sznote -verify-audit` 可离线校验是否被删改；异步批量写入不阻塞请求、按大小轮转，默认磁盘占用上限约 44MB，见「日志与审计」
- **附件管理**：缩略图、悬停看完整文件名、一键下载、同名文件自动加序号（单附件默认 10MB）
- **文件互传**：顶栏「互传」打开面板，点选或把文件拖入即上传，完成后直接出现在文件列表（每 5 秒自动刷新），对方可下载或撤回；服务器纯中转（不解包、不运行内容），分块上传 + 断点续传，全局上行 / 下行限速独立可配，进度条 + 实时速度；默认仅 `.zip`（白名单可配）、单文件 50MB、完成后保留 24 小时自动清理
- **下载限速**：默认每连接 100 KB/s，兼容 Range 断点续传；另有每 IP 全局请求限速防扫描
- **内容安全**：全站 CSP（禁外链脚本 / 禁被 iframe 嵌套 / 禁表单外发）、DOMPurify 渲染净化防同源钓鱼、禁止上传 html/svg 等主动内容格式并做内容嗅探、附件带 `CSP: sandbox` 强制隔离
- **配置独立成文件**：全部参数集中在 `config.json`，改完重启即生效，不用改 compose
- **零依赖**：纯 Go 标准库；前端 marked / DOMPurify 本地内嵌，构建不联网拉模块
- **持久化**：数据落在 `./data`，容器重建不丢

> 安全提示：知道地址（及密码）的人即可查看和编辑，请勿存放敏感信息。
> 公网 / 穿透部署：① `./sznote -hash 你的密码` 生成哈希填入 `server.password_hash`，并确认 `security.allow_anonymous` 为 `false`；
> ② 前置 Nginx / Caddy 做 HTTPS（服务本身不提供 TLS，Cookie 的 `Secure` 属性依赖反代传入 `X-Forwarded-Proto: https`）。
> 配置里填真实密码时勿提交到公开仓库，推荐 `password_hash` 或 `SZN_PASSWORD` 环境变量注入。

## 快速开始

### 方式一：Docker（推荐）

> ⚠️ **公网部署必做**：仓库内的 `config.json` 是 `allow_anonymous: true` 的开发配置，
> `docker-compose.yml` 默认只映射 `127.0.0.1:9720`，防止一键部署后互联网任何人可无密码读写。
> 对外提供服务前必须：① 用 `./sznote -hash '密码'` 生成哈希填入 `server.password_hash`；
> ② 设 `security.allow_anonymous: false`；③ 确认需要后再把 compose 端口改为 `0.0.0.0:9720:9720`
> 并前置 HTTPS 反代（反代须透传 `Host` 头，否则同源校验会拒绝写操作）。

```bash
# 1. 先按需修改 config.json（密码 / 上限 / 限速 / 有效期）
#    不确定各字段含义？对照 config.example.json（带逐项注释）
# 2. 启动（默认仅本机可访问）
docker compose up -d --build
```

访问 `http://localhost:9720`。日志写在宿主机 `./logs/`（`system.log` 与 `audit.log` 分开），
该目录随 compose 一起挂载，容器重建不丢；详见「日志与审计」。

### 方式二：单二进制

从 [Releases](https://github.com/zsgm-bit/szNote/releases) 下载对应平台的压缩包，**包内已含**
二进制 + `config.json`（默认配置）+ `config.example.json`（注释模板）+ `README.md` + `LICENSE`，
解压后：

```bash
# 1. 生成密码哈希（推荐；也可直接在 config.json 里填明文 server.password）
./sznote -hash 'your-password'      # 输出 pbkdf2$... 整行填到 config.json 的 server.password_hash

# 2. 启动（Linux / macOS）
chmod +x sznote_linux_amd64 && ./sznote_linux_amd64

# Windows
sznote_windows_amd64.exe
```

二进制读取**当前工作目录下的 `config.json`**，所以配置文件要和二进制放在同一目录；
也可以用 `SZN_CONFIG=/path/to/config.json` 指定任意路径。
日志默认写到 `./data/logs/`，想独立存放就设 `SZN_LOG_DIR=/var/log/sznote`（目录需可写）。

> 只想在本机或完全可信的内网免密试跑：把 `config.json` 里 `security.allow_anonymous` 改成 `true`。
> 否则未设密码时服务会**拒绝启动**（安全默认，防止默认开放实例被公网扫到）。

### 方式三：源码构建

```bash
git clone https://github.com/zsgm-bit/szNote.git
cd szNote
cp config.example.json config.json   # 首次运行需要一份有效配置
make build                           # 产出 ./sznote
make run                             # 构建并运行
```

或不用 make：`CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o sznote .`

## 配置

仓库里有**三个配置文件**，含义不同：

| 文件 | 作用 | 是否被程序读取 |
|---|---|---|
| `config.json` | 实际生效的配置（本仓库这份是作者内网免密模式，供 `docker compose` 直接使用） | ✅ 是 |
| `config.default.json` | **发布默认配置**：打进 Release 压缩包时改名为 `config.json`，`allow_anonymous: false`（未设密码拒绝启动） | ❌ 否（打包用） |
| `config.example.json` | 配置模板：字段含义、可选值、推荐值都写在里面 | ❌ 否（仅作参照/复制源） |

> Release 包内的 `config.json` 由 `config.default.json` 生成，是**安全默认**（无密码则拒绝启动）；
> 想内网免密使用，把它里面的 `security.allow_anonymous` 改为 `true` 即可。

升级或重新部署时，先 `cp config.example.json config.json` 再改，避免漏掉新版本新增的字段。
所有参数集中在 `config.json` 里。**支持热加载**：保存后约 3 秒内生效（日志会输出 `config reloaded`）；
`port`、`data_dir` 与整个 `logging` 段不支持热加载（文件句柄不重开），改后需重启。
Docker 部署时该文件以只读方式挂载进容器（`./config.json:/app/config.json`），**改配置不用重新构建镜像**。

```json
{
  "server":   { "port": 9720, "password": "", "password_hash": "", "session_days": 7, "session_idle_minutes": 30 },
  "storage":  { "data_dir": "./data", "max_note_mb": 5, "max_file_mb": 10, "inline_preview_kb": 512, "max_note_total_mb": 200 },
  "transfer": { "enabled": true, "max_file_mb": 50, "up_kbps": 100, "down_kbps": 100, "expire_hours": 24, "max_storage_mb": 500, "ext_whitelist": [".zip"] },
  "policy":   { "default_ttl_hours": 24, "rate_kbps": 100 },
  "security": { "max_login_attempts": 5, "lock_minutes": 10, "trusted_proxies": ["127.0.0.1", "::1"], "rate_rps": 50, "allow_anonymous": false },
  "logging":  { "enabled": true, "dir": "", "system_max_mb": 4, "system_keep": 3, "audit_max_mb": 8, "audit_keep": 4, "audit_reads": false, "flush_ms": 500 }
}
```

| 配置项 | 默认 | 说明 |
|---|---|---|
| `server.port` | `9720` | 监听端口（Docker 下对外端口请改 `docker-compose.yml` 的 `ports` 左侧） |
| `server.password` | 空 | 站点访问密码（明文），阅读 / 编辑 / 上传统一使用 |
| `server.password_hash` | 空 | 站点密码的 PBKDF2 哈希（推荐，见下方「密码哈希」），优先于明文 |
| `server.session_days` | `7` | 登录会话最长有效天数（会话存服务端，退出即吊销） |
| `server.session_idle_minutes` | `30` | 空闲超时（分钟）：超过该时长没有任何需登录的操作，会话自动吊销，页面提示「登录已超时，请重新登录」；`0` = 不启用 |
| `storage.data_dir` | `./data` | 数据目录（容器内为 `/app/data`） |
| `storage.max_note_mb` | `5` | 单条笔记正文上限 (MB) |
| `storage.max_file_mb` | `10` | **单个附件大小上限 (MB)** |
| `storage.inline_preview_kb` | `512` | 文本附件在线预览上限 (KB)，超过则改为下载 |
| `storage.max_note_total_mb` | `200` | 单笔记（正文+附件）总大小上限 (MB)，`0` = 不限制 |
| `transfer.enabled` | `true` | 文件互传（中转）总开关，关闭后顶栏「互传」入口隐藏 |
| `transfer.max_file_mb` | `50` | 单个中转文件上限 (MB) |
| `transfer.up_kbps` | `100` | 全局上行限速 (KB/s)：所有上传共享，`0` = 不限速 |
| `transfer.down_kbps` | `100` | 全局下行限速 (KB/s)：所有下载共享，`0` = 不限速 |
| `transfer.expire_hours` | `24` | 中转文件完成后保留时长（小时），到期自动清理 |
| `transfer.max_storage_mb` | `500` | 中转目录总配额 (MB)，占满后拒绝新会话 |
| `transfer.ext_whitelist` | `[".zip"]` | 允许中转的扩展名白名单（服务器不解析内容，仅识别扩展名 + PK 魔数） |
| `policy.default_ttl_hours` | `24` | 新笔记默认有效期，只能填 24 / 72 / 120 / 168（1/3/5/7 天） |
| `policy.rate_kbps` | `100` | 每连接下载限速 (KB/s)，`0` = 不限速（内网建议 0） |
| `security.max_login_attempts` | `5` | 同一 IP 连续登录失败多少次锁定 |
| `security.lock_minutes` | `10` | 锁定时长（分钟） |
| `security.trusted_proxies` | `["127.0.0.1","::1"]` | 可信反向代理 IP/CIDR：命中才解析 `X-Forwarded-For`（取真实客户端 IP 计数限速） |
| `security.rate_rps` | `50` | 每 IP 全局请求速率上限 (req/s)，防扫描与资源耗尽 |
| `security.allow_anonymous` | `false` | **显式接受"无密码匿名访问"风险**；不设密码又不开启此项时服务拒绝启动 |
| `logging.enabled` | `true` | 文件日志总开关；`false` 时只保留 stderr，零文件写入 |
| `logging.dir` | 空 | 日志目录；空 = `<data_dir>/logs`，compose 部署默认由 `SZN_LOG_DIR` 指向独立的 `/app/logs` |
| `logging.system_max_mb` / `system_keep` | `4` / `3` | 系统日志单文件大小与保留份数 |
| `logging.audit_max_mb` / `audit_keep` | `8` / `4` | 操作日志单文件大小与保留份数；两者相乘即磁盘硬上限 |
| `logging.audit_reads` | `false` | 是否记录正文 / 附件 / 页面**读取**；合规要求访问留痕时置 `true`（日志量上升） |
| `logging.flush_ms` | `500` | 操作日志后台批量落盘周期（毫秒），越大数据越省 I/O、退出时最多丢一个周期 |

> **安全默认值**：不设置密码（`password` / `password_hash` 均为空）且未显式声明
> `allow_anonymous: true` 时，服务**拒绝启动**。本仓库自带的 `config.json` 已为内网共用场景
> 打开了 `allow_anonymous`，**公网 / 穿透部署务必设置密码并把它改回 `false`**。

**密码哈希（推荐）**：用内置命令生成哈希后填入 `password_hash`，避免密码明文落盘：

```bash
./sznote -hash 你的密码
# 输出形如 pbkdf2$210000$<salt>$<hash>，整行复制到 server.password_hash 即可
```

环境变量仅用于临时覆盖（`SZN_` 前缀，旧版 `QN_` 前缀仍兼容；未列出的参数请改 `config.json`）：

| 变量 | 对应配置项 |
|---|---|
| `SZN_CONFIG` | 配置文件路径（默认工作目录下 `config.json`） |
| `SZN_PORT` | `server.port` |
| `SZN_PASSWORD` | `server.password` |
| `SZN_DATA` | `storage.data_dir` |
| `SZN_LOG_DIR` | `logging.dir`（compose 默认设为 `/app/logs`，日志独立于 data） |
| `SZN_LOG_ENABLED` | `logging.enabled`（`0`/`1`） |
| `SZN_AUDIT_READS` | `logging.audit_reads`（`0`/`1`） |

## 存储结构

每条笔记是 `data/notes/<地址>/` 下的一个独立文件夹，无内存缓存层，读写直达磁盘；
过期清理以 `note.md` 的修改时间为准，整文件夹删除。文件互传的中转数据放在 `data/transfers/`（`<code>.bin` + `.json` 元数据），到期 / 僵尸会话自动清理：

```
data/notes/<地址>/
├── note.md     # 正文（修改时间 = 最后使用时间）
├── meta.json   # 元数据：{"ttl_hours": 24, "plain": true, "rev": 3}
├── files/      # 附件
│   ├── pic.png
│   └── doc.pdf
└── history/    # 被强制覆盖时的正文快照（index.json + <rev>_<ts>.bin，最多 10 份）
```

`plain` 为该笔记是否处于纯文本模式（缺省 = Markdown）；`rev` 为正文版本号（软锁用，每次成功写入正文或改密 +1）。
正文与 meta 的双写由 `note.md.rvpend` / `note.md.rvbackup` 事务标记保护：正常路径写完即清理；
若进程恰好在两次 rename 之间崩溃，启动时自动按标记回滚或确认提交，保证正文与 `rev` 始终配对。

日志不放在笔记目录内，不会被 TTL 清理波及：

```
logs/                     # docker compose 挂载的 ./logs（SZN_LOG_DIR=/app/logs）；单二进制默认 data/logs/
├── system.log            # 系统日志：启动、配置加载、异常、清理任务
├── system.log.1 … .3     # 轮转归档
├── audit.log             # 操作日志：JSON Lines（每行一条事件，带 HMAC 链）
├── audit.log.1 … .4      # 轮转归档（链跨文件连续）
└── .audit.key            # 链校验密钥（0600，首次启动生成，切勿删除或外泄）
```

目录权限 `0700`、文件 `0600`；`.audit.key` 丢失会导致新链启用新密钥，旧记录将无法校验（校验命令会明确报告密钥轮换点）。

## HTTP API

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/health` | 健康检查（始终开放，返回是否启用密码、正文/附件上限） |
| POST | `/api/login` | 登录，body `{"password":"..."}` |
| POST | `/api/logout` | 退出登录 |
| GET | `/api/session` | 会话探测（需登录；只读校验，不刷新空闲计时，供前端轮询弹回登录页） |
| GET | `/api/{slug}` | 读取笔记 `{slug, exists, content, files[], ttl_hours, plain, pwd, rev}`；受保护笔记要求请求头 `X-Note-Password`，未提供 / 错误返回 401 `{protected:true}` |
| PUT | `/api/{slug}` | 保存，body `{"content":"...","ttl_hours":24,"plain":false,"rev":3,"force":false}`；带 `rev` 且与当前不符 → `409 {"rev":当前版本}`（软锁，正文不会被改动）；带 `rev`+`force:true` 或不带 `rev` = 强制覆盖，旧正文自动存入历史；成功返回 `{"ok":true,"rev":新版本}`；受保护笔记同样要求 `X-Note-Password` |
| GET | `/api/{slug}/raw` | 纯文本读正文（curl 友好；不存在返回 404；响应头带 `X-Note-Ttl-Hours`/`X-Note-Plain`） |
| PUT / POST | `/api/{slug}/raw` | 纯文本写正文：请求体即原文，可选 `?ttl=24\|72\|120\|168&plain=true\|false` |
| PUT | `/{slug}` | 上条纯文本写的路径别名（`curl -T 1.txt http://host:8080/mynote`） |
| POST | `/api/{slug}/upload` | multipart 上传，字段名 `file` |
| POST | `/api/{slug}/password` | 单笔记密码：`{"action":"set","password":"..","current":".."}`（已设密码时 `current` 必填）或 `{"action":"remove","current":".."}`；set 后正文加密落盘，响应带 `{"ok":true,"pwd":..,"rev":新版本}`（正文重写也会递增 rev） |
| DELETE | `/api/{slug}/file/{name}` | 删除附件 |
| GET | `/api/{slug}/ntok` | 签发附件短时令牌（15 分钟有效，受保护笔记的 `<img>` / 下载链接用 `?ntok=` 携带） |
| GET | `/api/{slug}/export` | 整包导出 zip |
| GET | `/api/{slug}/history` | 列出被强制覆盖时保留的历史快照（新→旧，最多 10 份）：`{"items":[{"rev":3,"ts":...,"size":...}]}` |
| GET | `/api/{slug}/history/{rev}` | 读取某条历史快照的明文内容（受保护笔记需 `X-Note-Password`） |
| GET | `/f/{slug}/{name}` | 附件访问（图片 / PDF / 文本内嵌，其余下载）；受保护笔记需 `X-Note-Password` 头或 `?ntok=` 令牌 |
| POST | `/api/transfer/init` | 创建/续接发送会话，body `{"name","size","token"}`，返回 `{code, chunk, offset}` |
| PUT | `/api/transfer/{code}/chunk?offset=N` | 追加一块数据（服务端限速读取；offset 与服务端不一致时返回 409 + 当前进度） |
| POST | `/api/transfer/{code}/complete` | 结束发送：校验字节数后对接收方可见 |
| GET | `/api/transfer` | 待接收文件列表（同站登录用户可见） |
| GET | `/api/transfer/info?code=x` | 查询中转文件信息（文件名 / 大小 / 状态） |
| GET | `/api/transfer/download?code=x` | 下载（`Range` 断点续传，全局下行限速） |
| DELETE | `/api/transfer/{code}` | 撤回中转文件 |

除 `health`、`login` 外，启用密码后所有接口均需登录 Cookie。
`ttl_hours` 仅接受 24 / 72 / 120 / 168；`plain` 与 `ttl_hours` 都可省略，省略 = 不修改。
正文超过 `storage.max_note_mb` 返回 `413`。

### 命令行（curl）读写笔记

```bash
B=http://127.0.0.1:9720
# ---- 未启用密码时 ----
cat 1.txt | curl -T - $B/api/mynote/raw    # 管道写入（cat 1.txt > sznote/mynote）
curl -T 1.txt $B/mynote                    # 文件直传（/api/{slug}/raw 的路径别名）
curl $B/api/mynote/raw                     # 读取正文
curl -I $B/api/mynote/raw                  # 只看元信息（X-Note-Rev / X-Note-Ttl-Hours / X-Note-Plain）
# ---- 启用密码时：先登录拿 Cookie ----
curl -s -c ck -d '{"password":"你的密码"}' $B/api/login
curl -b ck -T 1.txt $B/api/mynote/raw
curl -b ck $B/api/mynote/raw
```

说明：slug 必须是 6~64 位字母数字/连字符/下划线（历史 1~5 位地址仅在笔记已存在时可用）；
写入可选 `?ttl=168`（7 天）、`?plain=true`（纯文本模式）、`?rev=3&force=1`（软锁，见下）；
正文上限同 `storage.max_note_mb`。

### 多人并发：rev 软锁与历史快照

两个人（或两个标签页）同时编辑同一条笔记时，保存带上 `rev`（GET 时返回的版本号）即可避免静默覆盖：

- 带 `rev` 且与服务端一致 → 正常保存，返回 `{"ok":true,"rev":新版本}`
- 带 `rev` 但已过期 → `409 {"error":"笔记已被其他人修改（版本冲突）","rev":当前版本}`，正文不被改动；前端会弹出冲突窗口，可选择「以我的版本覆盖」或「加载服务器版本」（后者会先把你的内容复制到剪贴板留底）
- 不带 `rev`（旧客户端 / 默认 CLI 语义）→ 保持原语义直接覆盖，但旧正文会先存入历史
- `rev` + `force:true` → 冲突弹窗里选「以我的版本覆盖」，旧正文先存入历史再写入
- 脚本软锁：先 `curl -D- -o /dev/null $B/api/mynote/raw` 取 `X-Note-Rev`，写时带
  `?rev=N`（不符即 409，防管道误覆盖他人编辑），确认后才 `?rev=N&force=1`

被覆盖的旧正文保存在笔记目录的 `history/` 子目录（与正文同格式：受保护笔记为密文，且随密码变更自动重加密），最多保留 10 份，随笔记过期一并删除；**正文、`history/` 与全部附件**一并计入 `storage.max_note_total_mb` 单笔记配额。找回方式：

```bash
curl -b ck $B/api/mynote/history          # 列出可找回的版本（新→旧）
curl -b ck $B/api/mynote/history/3        # 取回 rev=3 那份的明文内容
```

## 开发

```bash
make vet            # go vet
make build          # 本平台二进制
make cross          # 交叉编译到 dist/（linux/darwin/windows × amd64/arm64）
make docker         # 本地构建镜像 sznote:local
make clean
```

目录：

```
.
├── main.go                 # 全部后端逻辑（标准库）
├── config.json             # 实际生效的配置（程序读取）
├── config.default.json     # 发布默认配置（打包时改名为 config.json）
├── config.example.json     # 配置模板（带注释，不被读取）
├── static/                 # 前端（HTML/CSS/JS + 内嵌 marked、DOMPurify）
├── Dockerfile              # 两阶段构建，产物 ~15MB
├── docker-compose.yml
├── Makefile
└── .github/workflows/build.yml
```

## 自动化构建（CI/CD）

`.github/workflows/build.yml` 在以下时机自动执行：

| 触发 | 动作 |
|---|---|
| PR / push | `go vet` + 编译 + 冒烟测试（鉴权、读写、上传、导出 zip、非法 TTL 拦截） |
| push `main` | 交叉编译 6 个平台并上传 artifact；构建 `linux/amd64,linux/arm64` 镜像推送 `ghcr.io/zsgm-bit/sznote:latest` |
| push tag `v*` | 额外把各平台二进制打包为 `.tar.gz` / `.zip` + `checksums.txt`，自动创建 GitHub Release |

镜像使用示例（推荐把 `config.json` 一起挂载，密码用哈希）：

```bash
# 1. 生成密码哈希
docker run --rm ghcr.io/zsgm-bit/sznote:latest -hash 'your-password'
# 2. 把输出填入 config.json 的 server.password_hash（allow_anonymous 保持 false）
# 3. 启动
docker run -d --name sznote -p 9720:9720 \
  -v "$PWD/config.json:/app/config.json:ro" \
  -v "$PWD/data:/app/data" \
  ghcr.io/zsgm-bit/sznote:latest
```

快速体验也可以只用环境变量：`-e SZN_PASSWORD='your-password'`（优先级高于 config.json）。

> 生产环境建议前置 Nginx / Caddy 做 HTTPS 并转发 `X-Forwarded-Proto: https`，
> 同时把反代地址加入 `security.trusted_proxies`，这样登录锁定与全局限速才能拿到真实客户端 IP。

## 安全机制

- **鉴权与会话**：站点密码支持明文或 PBKDF2 哈希；会话存服务端，退出登录 / 重启即吊销；空闲超时自动登出（默认 30 分钟，`session_idle_minutes` 可调）；Cookie 带 `HttpOnly + SameSite=Strict`，HTTPS 下自动加 `Secure`
- **启动安全检查**：监听所有网卡但未设密码时拒绝启动，除非显式 `allow_anonymous: true`（仅限可信内网）
- **限速**：每 IP 全局令牌桶（默认 50 req/s）+ 登录失败锁定（经 `trusted_proxies` 反代取真实 IP）；站点登录与单笔记密码的失败计数**相互隔离**，猜某条笔记的密码不会锁死同一 IP 的全站登录
- **CSRF 防护**：所有写操作（POST/PUT/DELETE）校验 `Origin` / `Sec-Fetch-Site`，拒绝跨站发起的状态变更；curl / CLI 不带这些头，保持兼容；反向代理须透传 `Host` 头
- **上传策略**：禁止 html / svg / php 等主动内容格式并做内容嗅探；单笔记总大小配额（`max_note_total_mb`）统计整棵笔记目录（正文 + 附件 + `history/`），仅按精确路径排除双写在途文件，上传 `.tmp` 等后缀的附件同样计入
- **写入一致性**：正文与 meta 双写带 fsync 备份 + 事务标记，同步失败立即回滚、硬崩溃由启动对账统一处理（密码切换走同一路径）
- **响应头**：全站 CSP（禁外链脚本 / 禁被 iframe 嵌套 / 禁表单外发）+ `Referrer-Policy: no-referrer`；副作用是笔记 Markdown 里的外链图片不在预览中显示（仅本站附件与 `data:` 图片可内嵌）
- **渲染净化**：DOMPurify 禁用 `form/input/style` 等标签与 `action/style` 属性，防同源钓鱼
- **附件服务**：`CSP: sandbox` + `nosniff`，SVG 一律强制下载；HTTP 超时配置防 Slowloris
- **文件互传**：服务器不解包、不校验、不运行，只做字节搬运；扩展名白名单 + PK 魔数识别 + 总配额 + 上下行限速，到期与僵尸会话自动清理
- **容器加固**：compose 默认 `read_only + cap_drop ALL + no-new-privileges` + tmpfs `/tmp`

## 日志与审计

两类日志**物理分离、互不混写**，均按大小轮转，磁盘占用有硬上限：

| 文件 | 内容 | 用途 |
|---|---|---|
| `system.log` | 进程启动、配置加载与热加载、加密/解密失败、回滚告警、TTL 清理、崩溃对账 | 运维排障（同时保留 stderr / `docker logs`） |
| `audit.log` | 所有**状态变更**与**鉴权事件**的结构化 JSON Lines，带 HMAC 哈希链 | 审计取证、责任追溯、防篡改校验 |

系统日志只保留运行诊断与异常；登录成功、上传、改密、互传创建等「操作事件」不再写进系统日志，全部由 `audit.log` 结构化记录，避免重复与口径不一致。

### 操作日志字段

每行一条 JSON（UTF-8，时间 UTC `RFC3339Nano`）：

```json
{"actor":"s:9f3c2a1b0e","detail":"dur_ms=3","event":"note.save","hash":"…","ip":"10.0.0.8","kid":"a1b2c3d4","prev":"…","result":"ok","seq":42,"status":200,"target":"mynote","ts":"2026-12-02T04:30:00.123Z","ua":"curl/8.4","v":1}
```

| 字段 | 说明 |
|---|---|
| `ts` / `seq` | UTC 时间戳、单调递增序号（重启后从最后一条续上） |
| `event` / `target` | 事件名、作用对象（slug / 文件名 / 互传码） |
| `status` / `result` | HTTP 状态码与归一化结果：`ok` / `denied` / `conflict` / `throttled` / `too_large` / `error` / `rejected` |
| `ip` / `actor` / `ua` | 来源 IP（经 `trusted_proxies` 解析）、会话**哈希短指纹**（可关联同一人的一串操作、不含原始 token）、User-Agent（截断 120 字） |
| `detail` | 非敏感补充信息（如耗时 `dur_ms`、队列溢出 `dropped`） |
| `prev` / `hash` / `kid` | 上一条哈希、本条 HMAC、密钥指纹，构成校验链 |

**绝不写入**：站点/单笔记密码、`X-Note-Password` 头、Cookie 原文、会话令牌、`?ntok=` 等 URL query、笔记正文与附件内容。只取 `URL.Path`，从设计上杜绝凭据随审计日志外泄。

### 记录范围

- **默认始终记录**：登录 / 退出（成功与失败）、笔记保存（含 409 冲突、413 超限、429 锁定、403 跨站拒绝）、密码设置/移除、附件上传/删除、整包导出、历史版本找回、互传创建/完成/下载/删除；被限流或鉴权拒绝的请求同样留痕。
- **默认跳过**（避免高频噪音）：静态资源、健康检查、会话探测、页面打开与正文读取、附件下载、互传分片上传、附件令牌签发。
- 需要「访问也要留痕」的合规场景，设 `logging.audit_reads=true`（或 `SZN_AUDIT_READS=1`），上述读取类事件一并记录，代价是日志量上升。

### 防篡改校验

每条记录的 `hash = HMAC-SHA256(.audit.key, prevHash + "\n" + canonicalJSON)`，链跨重启、跨轮转文件连续。删行、改行、插入、重排都会导致后续 `prev` / `seq` / `hash` 对不上：

```bash
./sznote -verify-audit                 # 用 config.json 推导日志目录
./sznote -verify-audit ./logs          # 或显式指定目录
# 正常：audit chain OK: 1234 record(s) in 2 file(s), dir=./logs
# 异常：audit verification FAILED: ./logs/audit.log:17 TAMPERED: hash mismatch …
```

退出码 `0` = 链完整，`1` = 校验失败。密钥文件 `.audit.key`（0600）是校验凭据，请与日志一起纳入备份、但**不要和日志放在同一份可写归档里**（否则篡改者可一并重算链）；需要更强的抗抵赖时把日志定期推送到只读/WORM 存储或外部 SIEM。若报告 `key rotation`，说明 `.audit.key` 被更换过，该代次之后的记录用新密钥校验、之前的记录需保留旧密钥单独验证。

### 性能与磁盘

- **请求路径零 I/O**：中间件只做一次非阻塞入队（channel 1024），序列化、HMAC、落盘全部在后台 goroutine 按 `flush_ms`（默认 500ms）或满 64 条批量完成，一次 `Write` 写一批。队列满只累加丢弃计数并写 `audit.overflow` 事件 + 系统日志告警，绝不拖慢或阻塞业务。
- **不做逐条 fsync**，靠批量写 + 定期 flush 换吞吐；`SIGTERM` / Ctrl+C 会先 `Shutdown` 再排空队列，正常退出不丢最后一批（硬崩溃最多丢一个 flush 周期）。
- **磁盘硬上限**：`system_max_mb × system_keep + audit_max_mb × audit_keep`，默认 `4×3 + 8×4 = 44MB`，超出自动滚动删除最旧归档，不会无限增长。`logging.enabled=false` 时零文件写入。
- 目录 `0700`、日志文件 `0600`；compose 把日志挂到独立的 `./logs`，与 `./data` 分离，便于单独设权限、单独备份，也不受笔记 TTL 清理影响。

> 审计落地建议：开启站点密码（否则 `actor` 恒为 `anon`，只能靠 IP 追溯）；反代把真实 IP 加入 `trusted_proxies` 并透传 `Host`；开启 NTP 保证时钟可信；按合规周期把 `audit.log*` 归档到只读存储并留存 `.audit.key` 的副本。

## 故障排查

- **找不到配置文件 / 不知道写哪些字段**：配置模板是 `config.example.json`（仓库根目录，Release 压缩包内也有），
  复制成 `config.json` 再改：`cp config.example.json config.json`。程序只读 `config.json`，模板文件不会被加载。
- **启动报「配置: 未找到 config.json，使用内置默认值」**：正常提示——说明当前目录没有配置文件，
  正在用内置默认值；此时若没设密码会紧接着因安全检查拒绝启动，按上一条处理即可。
- **启动报「拒绝启动：…无访问密码」**：设置 `server.password`（或 `password_hash`），或在可信内网把 `security.allow_anonymous` 设为 `true`。
- **上传提示「不允许上传该类型文件」/「文件内容与类型不符」**：主动内容格式（html/svg 等）被禁止，需分享网页代码请贴正文或打包成 zip。
- **端口占用**：改 `docker-compose.yml` 里 `ports` 的宿主机端口，如 `"8080:9720"`。
- **改了 config.json 不生效**：需要重启进程（`docker compose restart`）；Docker 下确认挂载的是同一个文件。注意 `logging` 段（日志开关 / 目录 / 轮转 / `audit_reads`）**不支持热加载**，改后必须重启。
- **没有生成日志文件**：确认 `logging.enabled=true` 且日志目录可写（compose 为 `./logs`，单二进制为 `<data_dir>/logs`）；目录创建失败时服务仍会启动，只降级为 stderr，启动日志里会有 `logging: cannot create …` 告警。
- **日志里出现 `audit: WARNING queue full`**：短时间突发写操作超过了后台批量落盘能力，部分事件未记录（`audit.overflow` 事件会记下丢失数）。可调大 `flush_ms` 或减少高频读事件（关闭 `audit_reads`）；正常情况下 1024 缓冲 + 500ms 批量足够。
- **`-verify-audit` 报 `key rotation`**：`.audit.key` 被更换或日志目录被清空过，旧文件与新密钥不匹配；保留旧密钥副本单独校验，或从新代次起重新归档。
- **config.json 写错**：启动日志会打印「解析失败，全部改用内置默认值」，按提示修 JSON（常见是多了逗号）。
- **贴日志后标题/斜体乱掉**：日志里的 `#`、`*`、`_` 被当成 Markdown 了 —— 顶栏点「Markdown」切到**纯文本模式**。
- **提示正文超过上限**：调大 `storage.max_note_mb`，或把大日志当附件上传（附件上限 `storage.max_file_mb`，默认 10MB）。
- **提示附件总大小超过上限**：调大 `storage.max_note_total_mb`（默认 200MB），或删掉旧附件。
- **预览里外链图片不显示**：CSP 只允许本站附件与 `data:` 图片内嵌，把图片下载后作为本站附件插入即可。
- **预览大日志很慢**：受 `policy.rate_kbps` 限速影响（默认 100KB/s），内网部署建议设 `0`；超过 `inline_preview_kb` 的文本改为下载。
- **附件点了没反应**：exe、html 等非白名单类型强制下载。
- **互传提示「仅允许中转以下类型」/「缺少 PK 头」**：扩展名不在 `transfer.ext_whitelist` 白名单，或内容不是压缩包（服务器只认 PK 魔数，改扩展名绕不过）；需要传其他类型就往白名单里加。
- **互传速度不到 100KB/s**：`transfer.up_kbps` / `transfer.down_kbps` 是**全局共享**限速，多人同时传输会分摊；内网想跑满带宽就设 `0`（不限速）。
- **数据在哪**：`./data/notes/<地址>/note.md` 是正文，`files/` 是附件；清理以 `note.md` 修改时间为准。
- **忘记密码**：重新生成一个，`./sznote -hash 新密码`，把输出覆盖到 `config.json` 的 `server.password_hash` 后重启（此时会踢掉所有已登录会话）。

## 授权

本项目采用 [MIT License](LICENSE) 发布，使用时请保留版权与许可声明。
