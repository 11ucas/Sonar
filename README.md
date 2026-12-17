<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="packaging/logo-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset="packaging/logo-light.svg" />
    <img alt="SONAR" src="packaging/logo-light.svg" height="52" />
  </picture>
</h1>

Sonar 是面向 macOS、Linux 和 Android 的跨平台文件管理器。桌面界面基于 Go 和 [MyGo](https://mygo.run/zh)，Android 界面基于 Kotlin 和 Jetpack Compose，两端共用 Go 核心。

## 核心特性（v0.1 – v0.3）

- **原生 GPU 三栏界面 + 按需内嵌 WebView**：侧边栏（低饱和点缀色图标）、多标签/双栏文件列表、真实 GPU 缩略图网格画廊、可点击编辑的面包屑地址栏（`⌘L`）与全局快搜浮窗均由 MyGo GPU 原生 UI 绘制；右侧预览区为图片提供秒开原生检视器（含可交互 `General` / `Permissions` `chmod` 矩阵），并对富媒体格式按需挂载内嵌 `ui.WebView`。
- **系统快搜与目录搜索**：macOS 复用 Spotlight，Windows 搜索后端复用 Windows Search。使用 `/` 只搜目录、`#` 搜 Finder 原生标签、`?` 搜正文、`@` 搜在线且支持系统索引的已配对设备。Linux、SSH 与 S3 可以在快搜中按 Tab 切换当前目录及子目录搜索。
- **类 VSCode 插件化多格式预览**：内置代码（支持显式开关轻量编辑与 `mtime` 冲突检测）、Markdown、图片/音视频（滚轮缩放/拖拽平移/旋转/棋盘格 + HTTP Range 流式播放）、PDF、CSV/JSON 表格、Zip/Tar 压缩包目录树 6 个插件，同时支持 `~/.config/sonar/plugins/` 第三方插件与 `config.toml` CLI 适配器。
- **Finder 原生标签**：在 macOS 上直接读取和编辑文件现有的 Finder 标签，按标签聚合浏览文件集合，支持标签分页、排序、过滤与拖拽编辑。目标主机不支持 Finder 标签时，界面会隐藏标签列并提示标签不会随跨主机操作复制。
- **去中心化远程主机互联与移动端核心（v0.3）**：支持无头 mTLS `sonar daemon`（6 位一次性配对码 + Ed25519 证书指纹钉扎）、Cloudflare Sonar Connect 一次性 URL/二维码接入与零部署 `SSH / SFTP`；支持 `@host` / `@all` 实时跨机联邦搜索、离线元数据快照缓存、跨主机流式传输拷贝，并提供 Android `gomobile` 导出层（`cmd/mobile`）。
- **纯 Go 零 CGO 构建**：默认 `CGO_ENABLED=0`，单二进制 18–20 MB 跨平台编译分发。

## 文档

- 架构设计：[docs/architecture.md](docs/architecture.md)
- UI 设计规范与概念图：[docs/ui-design.md](docs/ui-design.md)

## 设备管理

打开 **设置 → 设备** 可集中管理本机、已持久化的远程 Daemon、SSH 与 S3 主机，以及仅当前会话有效的 S3 连接。设备页只负责管理，不负责切换；切换设备仍从左上角设备选择器完成。本机行只读，远程行会显示在线状态、类型、位置以及离线、缺少凭据或仅会话状态。

添加与编辑共用同一个弹窗。新设备通过 **Sonar Connect URL** 接入：粘贴另一台设备生成的一次性邀请 URL，连接成功后自动采用对端设备名，重名时追加短 Host ID。Sonar Connect 设备的中转 URL 固定，只能改名；移除后重新配对才能换主机。旧直连 Daemon 记录仍可加载并编辑地址，但新 UI 不再创建普通 Daemon。SSH 可修改连接与 Root 信息，已保存密码不会回显，留空保持并可显式清除；S3 可修改 Bucket、Prefix、区域、端点、认证方式与写入选项，手动凭据留空保持，填写则整体替换。名称修改可离线保存；地址、Root、Bucket、认证方式或凭据发生变化时会先验证连接。

删除前会显示原生破坏性确认。确认后会清除该主机的离线索引快照与已保存凭据，所有位于该主机的窗口和标签页会回到本机目录；设置页保持打开。此操作不可撤销。

## 对象存储（S3 兼容）

从设备菜单打开「添加设备」，选择「对象存储」，内置以下服务商预设：

- **AWS S3**（支持本地 AWS Profile 与静态/临时密钥，默认开启原子条件写入）
- **Cloudflare R2**（填写账户 S3 API Endpoint，默认开启原子条件写入）
- **阿里云 OSS**（填写地域 ID 自动推导 `https://s3.oss-<region>.aliyuncs.com`，支持 `oss-` 前缀归一化）
- **腾讯云 COS**（填写地域 ID 自动推导 `https://cos.<region>.myqcloud.com`，存储桶需含 `-<AppID>` 后缀）
- **七牛云 Kodo**（填写区域 ID 自动推导 `https://s3.<region>.qiniucs.com`）
- **火山引擎 TOS**（填写地域 ID 自动推导 `https://tos-s3-<region>.volces.com`）
- **自定义**（支持 MinIO、Ceph 等任意 S3 兼容端点）

四家国内云存储默认使用 Virtual-Hosted 寻址与密钥认证，并可在「高级设置」中覆盖自定义端点（内网 VPC / 传输加速 / CNAME）、切换路径式寻址或开启条件写入。每个连接指向一个已知桶，可限定起始前缀，也可选用只读模式；凭据（含可选 STS Session Token）由系统凭据库保存，凭据库不可用时仅在当前会话有效。

桶按前缀分页浏览，文件名过滤覆盖已加载的项目，支持预览、下载、新建文件/空文件夹、上传、替换及删除。开启条件写入的端点使用原子 `If-None-Match` / `If-Match` 校验；关闭条件写入的端点通过 `HeadObject` / `ListObjects` 预检冲突并在用户确认后安全覆盖。删除空文件夹只移除目录标记。对象存储连接不建立索引，也不提供应用内删除撤销。

真实桶验收使用临时前缀写入并清理测试对象。仅对专用测试桶运行：

```bash
go test -v ./internal/provider/s3 -run '^TestLiveS3$'
```

支持通过以下前缀环境变量开启对应云厂商的实网测试（未设置 `BUCKET` 的用例会自动跳过）：
- `SONAR_S3_TEST_AWS_`（`BUCKET`、`REGION`，可选 `PROFILE` / `ACCESS_KEY` / `SECRET_KEY` / `SESSION_TOKEN`）
- `SONAR_S3_TEST_R2_`（`BUCKET`、`ENDPOINT`，及同前缀密钥环境变量）
- `SONAR_S3_TEST_ALIYUN_OSS_`、`SONAR_S3_TEST_TENCENT_COS_`、`SONAR_S3_TEST_QINIU_KODO_`、`SONAR_S3_TEST_VOLCENGINE_TOS_`（`BUCKET`、`REGION`、`ACCESS_KEY`、`SECRET_KEY`，可选 `ENDPOINT` / `SESSION_TOKEN` / `PATH_STYLE` / `CONDITIONAL`）

### 通过 1Password 读取测试桶与设备信息

四家国内云存储的专用测试桶与连接信息保存在 1Password 的 **Sonar** 保险库中，每家服务商对应一个 API Credential 条目：

- `Sonar 测试 - 阿里云 OSS`
- `Sonar 测试 - 腾讯云 COS`
- `Sonar 测试 - 火山引擎 TOS`
- `Sonar 测试 - 七牛云 Kodo`

需要手动在 Sonar 中添加测试设备，或在本地运行 `TestLiveS3` 时，通过 1Password CLI（`op`）读取对应条目，不要把密钥写入仓库或保存到文件：

```bash
# 查看 Sonar 保险库中的测试条目
op item list --vault "Sonar"

# 读取某个条目的全部字段（--reveal 显示密钥）
op item get "Sonar 测试 - 阿里云 OSS" --vault "Sonar" --format json --reveal

# 只读取不含密钥的设备连接字段
op item get "Sonar 测试 - 阿里云 OSS" --vault "Sonar" \
  --fields label=provider,label=bucket,label=region,label=endpoint,label=path_style,label=conditional_writes
```

条目字段与 Sonar「添加设备 → 对象存储」表单的对应关系：

| 1Password 字段 | Sonar 表单 / 设备配置 |
| --- | --- |
| `provider` | 服务商预设（`aliyun-oss`、`tencent-cos`、`volcengine-tos`、`qiniu-kodo`） |
| `bucket` | 存储桶（Bucket） |
| `region` | 地域 ID（Region） |
| `endpoint` | 端点（Endpoint）；对应服务商可按 Region 自动推导，也可填入「高级设置 → 自定义 Endpoint」 |
| `username` | 访问密钥（阿里云 AccessKey ID / 腾讯云 SecretId / 七牛云 AK / 火山引擎 Access Key ID） |
| `credential` | 密钥（AccessKey Secret / SecretKey） |
| `path_style` | 高级设置 → 路径式寻址（测试桶为 `false`） |
| `conditional_writes` | 高级设置 → 条件写入（测试桶为 `false`） |

运行实网测试时同样从 1Password 临时加载环境变量，例如：

```bash
ITEM_ID="$(op item get "Sonar 测试 - 阿里云 OSS" --vault "Sonar" --format json | jq -r .id)"
export SONAR_S3_TEST_ALIYUN_OSS_BUCKET="$(op read "op://Sonar/$ITEM_ID/bucket")"
export SONAR_S3_TEST_ALIYUN_OSS_REGION="$(op read "op://Sonar/$ITEM_ID/region")"
export SONAR_S3_TEST_ALIYUN_OSS_ACCESS_KEY="$(op read "op://Sonar/$ITEM_ID/username")"
export SONAR_S3_TEST_ALIYUN_OSS_SECRET_KEY="$(op read "op://Sonar/$ITEM_ID/credential")"
go test -v ./internal/provider/s3 -run '^TestLiveS3$'
```

其余三家使用各自的条目标题和环境变量前缀。1Password 条目是测试凭据的唯一来源，提交代码或测试报告时不要包含密钥。

## Sonar Connect 中转

- [Android 构建与安装](android/README.md)

在 **设置 → Sonar Connect** 直接打开开关即可使用内置中转，无需填写地址；如需自建服务，可在高级设置中覆盖中转地址。上线后点击 **添加设备** 会生成 10 分钟有效、单次使用的 URL 与二维码；另一台桌面端在 **添加远程主机 → Sonar Connect** 粘贴该 URL 即可连接。Android 仅作为共享端：授权手机目录并由电脑连接访问，不提供从手机连接其他设备或浏览手机本地文件的入口。Android 13 及以上可安装 GitHub Alpha APK。

CLI 主机使用同一套能力：

```bash
./bin/sonar daemon --connect
# 自建中转时覆盖默认地址：
./bin/sonar daemon --connect --relay https://connect.example.com
# 主机停止后管理客户端：
./bin/sonar connect clients list
./bin/sonar connect clients revoke <fingerprint>|--all
```

中转 Relay URL 的优先级为 `--relay` > `SONAR_CONNECT_BASE_URL` > `config.toml` 的 `[connect] relay_url` > 内置官方地址。部署口令为 `--host-secret-file` > `SONAR_CONNECT_HOST_SECRET` > 系统钥匙串；仅当中转部署时设置了 `CONNECT_HOST_SECRET` 才需要填写，它不参与端到端文件访问认证。除本地 Wrangler 开发可用的 `http://127.0.0.1:<port>` 外，只接受 HTTPS。

中转服务位于 `connectivity/`，部署、测试、API 与安全说明见 [connectivity/README.md](connectivity/README.md)。

## 开发与运行

```bash
# 运行全部单元测试（含无头 MyGo UI 测试、预览桥接与模糊搜索测试）
CGO_ENABLED=0 go test ./...

# 编译单二进制（纯 Go 无 CGO）
CGO_ENABLED=0 go build -o bin/sonar ./cmd/sonar

# 启动桌面端
./bin/sonar

# CLI 搜索与远程无头守护进程
./bin/sonar search --in ~/Documents "报告"
./bin/sonar search "snr/int/pv"
./bin/sonar daemon --listen 0.0.0.0:9842 --name linux-nas --pair
./bin/sonar daemon --connect
```

## 快捷键自定义

打开 **设置 → 快捷键** 即可搜索、录制、清空或恢复单个命令的快捷键。修改会立即生效并写入 `config.toml`；全局 Quick Jump 热键注册失败时会保留原绑定并在设置页显示错误。`Cmd/Ctrl+/` 速查面板保持只读，但会实时显示当前绑定，并可跳转到快捷键设置。

配置中的 `[shortcuts]` 表按动作 ID 保存别名槽位，数组下标对应现有槽位；空字符串表示清空该槽位，缺少的槽位会回退到默认绑定：

```toml
[shortcuts]
quick_jump = ["CmdOrCtrl+K", "CmdOrCtrl+Shift+F"]
quick_jump_global = ["CmdOrCtrl+Shift+Space"]
view_grid = ["CmdOrCtrl+2"]
rename = ["F2", ""]
```

`CmdOrCtrl` 在 macOS 上表示 `Command`，在 Linux/Windows 上表示 `Control`；也可以显式使用 `Cmd`、`Ctrl`、`Alt`、`Shift`、F1–F12 及常用特殊键。旧配置中的顶层 `global_shortcut` 仍受支持；若 `[shortcuts]` 中存在 `quick_jump_global`，则以新配置为准。系统编辑键、方向键、Enter/Esc、Vim 导航和鼠标手势保持固定，不在可编辑范围内。

## 安装

### macOS（推荐一键安装，自动识别 Apple Silicon / Intel 且无浏览器 Gatekeeper 隔离）

```bash
curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash
```

也可以在 [GitHub Releases](https://github.com/11ucas/Sonar/releases) 下载对应架构的 `.dmg`（拖拽 `Sonar.app` 到 `Applications`）或 `.zip`。若通过浏览器下载后首次打开被 macOS Gatekeeper 拦截（当前为 ad-hoc 签名），执行一次：

```bash
xattr -cr /Applications/Sonar.app
```

> 公开 Release 目前仍是 ad-hoc 签名，macOS 无法用它长期识别同一个应用，因此隐私权限可能在更新或重新构建后丢失。需要稳定保留权限时，请使用下面的本机构建流程。

#### 本机构建：固定签名与完全磁盘访问权限

从源码构建前，先为当前 macOS 登录账号创建一次固定的本机代码签名身份。证书与私钥只保存在登录钥匙串中，不会进入仓库；后续重构建必须继续使用同一身份：

```bash
./packaging/macos/setup-local-signing.sh
./packaging/macos/build-app.sh arm64 0.3.0
```

将 `dist/macos-arm64/Sonar.app` 放入 `Applications` 后启动。系统快搜使用 Spotlight 已索引的文件。浏览或直接扫描受保护的目录时，macOS 会按该位置的权限规则处理。

本机签名构建会禁用应用内自动更新，避免公开的 ad-hoc 包覆盖稳定签名身份。需要升级时，用同一证书重新执行构建并手动替换应用。构建脚本支持 `SONAR_CODESIGN_IDENTITY` 指定其他稳定身份；只有明确接受权限不稳定的临时构建才应设置 `SONAR_ALLOW_ADHOC=1`。

如果安装过旧的 ad-hoc 版本并已产生混乱的权限记录，先退出 Sonar，再重置一次该 Bundle ID 的 TCC 记录：

```bash
tccutil reset All com.11ucas.sonar
```

随后用同一本机身份重新构建、替换 `Applications/Sonar.app` 并启动，只需授予一次完全磁盘访问权限。之后连续退出重启，或用同一证书重新构建替换应用，都不应再次出现文件夹权限弹窗。重新生成或更换证书会改变应用身份，届时需要重新授权。

### Linux

从 [GitHub Releases](https://github.com/11ucas/Sonar/releases) 下载 `sonar-<ver>-linux-<arch>.tar.gz`，解压后执行 `./install.sh`（可选 `--with-daemon` 启用 `systemd --user` 守护进程）。

### Linux 运行时依赖
- GTK 3 与 WebKitGTK 4.1（Debian/Ubuntu：`sudo apt install libgtk-3-0 libwebkit2gtk-4.1-0`）

## 研发流程

开发按 `AGENTS.md` 里的顺序走：先建 Issue，问题修复选 Bug，功能或优化选 Feature。再从最新的 `main` 开 `feat/<功能>-YYYY-MM-DD` 分支，做完并测试后新增 `.changesets/<功能>.md`。涉及桌面多端的改动还需要按 `docs/multi-platform-testing.md` 完成 Windows、Ubuntu、macOS 验证并提交测试报告与证据，报告结论和链接会同步到 PR 与 Issue。推送到远端后，Actions 自动开 PR（正文含 `Closes #<issue>`）、跑 CI，并给这个分支打 Alpha 包。PR 合并后 Issue 自动关闭。

## 自动构建与发布流程（GitHub Actions）

- **`feat/<功能>-YYYY-MM-DD` 分支**：每次推送跑全量测试，并在原生 `macos-latest` 上构建 macOS（`arm64`/`amd64` `.dmg` + `.zip` + `.icns` + ad-hoc `codesign`）与 Linux（`amd64`/`arm64` `.tar.gz`）产物，发布 `v<next>-alpha.<功能>.<sha>` **Alpha Prerelease**，并在 PR 下自动评论直达下载链接。版本号里的分支标识不含日期。
- **合并到 `main` 分支**：不打正式版。有未发布的 changeset 时，Actions 会开或更新 `release/next` PR，正文是这一批的更新日志。
- **每天下午 6 点（上海时间）**：`release/next` 里还有待发布的变更时，Actions 会合并这个 PR 并发布。没有变更就不发布。版本按 `VERSION` 与最新稳定标签递增（如 `v0.3.0` → `v0.3.1`），构建全平台产物 + `SHA256SUMS.txt`，作为正式 **Latest Release**。更新日志收录上一个稳定标签之后新增的 `.changesets/` 说明。升大版本或中版本时，更新根目录 `VERSION`。
