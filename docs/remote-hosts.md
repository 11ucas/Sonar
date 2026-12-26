# 远程设备与对象存储

## 设备管理

打开 **设置 → 设备** 可集中管理本机、已持久化的远程 Daemon、SSH 与 S3 主机，以及仅当前会话有效的 S3 连接。设备页负责添加、编辑与移除；侧边栏 **位置与设备（Locations & Devices）** 会列出全部本机位置与非本机设备，点击即可像打开本地文件夹一样在当前标签页浏览，右键可重新连接、编辑或移除。区块标题栏的「+」会打开添加位置与设备的整合弹窗，顶层类型卡片为 Sonar Connect、对象存储、网络位置（Sonar Connect 位于首位）；选择网络位置后，可在表单内的「连接方式」中切换 SSH/SFTP、SMB、WebDAV 以及连接服务器/映射驱动器（macOS 连接服务器、Windows 映射驱动器与 UNC 路径），并在同一弹窗内提交。Locations 中的条目支持自由拖拽排序与右键置顶/取消置顶，顺序会持久化；设备行不再直接显示连接徽标，悬停时在右侧显示连接详情卡片（类型、状态、连接方式/地址与主目录）。远程设备的收藏文件夹直接并入顶部 **常用位置**，并以右下角小图标、tooltip 与名称后的主机名标签标明所属远程主机。侧边栏不会随当前目录的主机切换，工作区与远程目录保持同一套全局导航。本机行只读，远程行会显示在线状态、类型、位置以及离线、缺少凭据或仅会话状态。

添加与编辑共用同一个弹窗。新设备通过 **Sonar Connect URL** 接入：粘贴另一台设备生成的邀请 URL，连接成功后自动采用对端设备名，重名时追加短 Host ID。Sonar Connect 设备的中转 URL 固定，只能改名；移除后重新配对才能换主机。旧直连 Daemon 记录仍可加载并编辑地址，但新 UI 不再创建普通 Daemon。SSH 可修改连接与 Root 信息，已保存密码不会回显，留空保持并可显式清除；S3 可修改 Bucket、Prefix、区域、端点、认证方式与写入选项，手动凭据留空保持，填写则整体替换。名称修改可离线保存；地址、Root、Bucket、认证方式或凭据发生变化时会先验证连接。

删除前会显示原生破坏性确认。确认后会清除该主机的离线索引快照与已保存凭据，所有位于该主机的窗口和标签页会回到本机目录；设置页保持打开。此操作不可撤销。

### SSH 主机密钥校验

SSH/SFTP 连接默认校验 OpenSSH `known_hosts`，优先读写 `~/.ssh/known_hosts`；该目录不存在或不可写时改用 `~/.config/sonar/known_hosts`（权限 `0600`）。首次连接会弹窗展示规范化后的主机地址、密钥类型和 `SHA256` 指纹，只有点击「信任并连接」后才写入 `known_hosts` 并继续原来的操作（新建、编辑保存或浏览目录）。

如果服务器返回的指纹与已信任记录不同，Sonar 会以危险语义提示可能存在中间人攻击或服务器重装，并默认聚焦「取消」。只有用户明确点击「更新信任的指纹并连接」后，才会原子替换 `known_hosts` 中的旧条目并重连；包含 `@cert-authority`、`@revoked` 标记或无法识别的行会保持不变。

### 从 `~/.ssh/config` 导入

「添加设备 → SSH」表单顶部的「从 `~/.ssh/config` 导入」会列出配置中的具体 `Host` 别名（跳过 `*`、`?` 通配项，仍会把这些通配段作为默认值合并）。选中别名后自动回填显示名、主机地址、端口、用户名、私钥路径与 `ProxyJump`，保存前仍可逐项微调。

解析器支持 `HostName`、`User`、`Port`、`IdentityFile`（展开 `~` 与 `%d`）、`ProxyJump`，以及一层 `Include`（支持 glob 与相对 `~/.ssh` 的路径，并跳过循环引用）。`Match` 段与嵌套 `Include` 会被忽略，以免把条件化配置误当成固定连接参数。

### ProxyJump 跳板机

SSH 主机可填写 OpenSSH `ProxyJump` 链，支持 `jump`、`user@jump`、`user@jump:2222`、IPv6 `[::1]:2222`、逗号分隔的多跳（`jump1,jump2`），跳板机也可以直接引用 `~/.ssh/config` 中的别名。跳板机默认使用目标主机的用户名，可被 `user@` 或配置别名中的 `User` 覆盖。

每一跳都复用同一套 `known_hosts` 校验与首次信任确认。跳板机首次连接或指纹变化时会返回标明该跳板机地址的结构化告警，确认后从外到内重试整条链路。任一跳失败或连接关闭时，已建立的跳板机连接会级联关闭，不会留下悬挂会话。

### 私钥口令与系统钥匙串

加密私钥会在连接时尝试 `SSH_AUTH_SOCK` 中已解锁的身份，再读取系统钥匙串中保存的口令。仍然缺少口令时弹出 Liquid Glass 口令窗，可选择「仅本次会话」或「保存到系统钥匙串」；口令错误会保留在窗口内提示重试，只有重连成功后才关闭弹窗，并自动继续刚才的新建、编辑或目录浏览操作。口令绝不会写入 SQLite `hosts.config_json`。

SSH 登录密码也存入系统钥匙串（`github.com/zalando/go-keyring`），`hosts.config_json` 只保留非敏感连接字段。旧数据库中的明文 `password` 仍可向下兼容读取：首次连接成功后会静默迁移到钥匙串并从 `config_json` 中清除；删除 SSH 主机时同步删除对应密码条目。钥匙串服务不可用（例如部分无头 Linux 环境）时会优雅降级为仅当前会话内存，并在编辑保存时继续确保明文不落盘。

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

## Sonar Connect

在 **设置 → Sonar Connect** 点击 **开启** 并确认即可使用内置官方中转（`https://connect.mysonar.app`），无需填写地址；自建服务可通过 `config.toml`、环境变量或 CLI 覆盖中转地址，界面不再显示高级配置。开启后「连接」页签会自动展示二维码和链接，在重新生成前持续有效且可供多台设备配对；点击 **重新生成** 会立即使旧链接失效，已配对设备不受影响。**已配对** 页签展示设备名称、平台与配对时间，悬停设备项可断开匹配（需确认）。**关闭 Connect** 会立即停止服务并断开访问，但保留配对关系，重新开启后已配对设备仍可访问。另一台桌面端在 **添加远程主机 → Sonar Connect** 粘贴该 URL 即可连接。

**用手机扫码添加电脑设备**：在桌面端 **添加设备 → Sonar Connect** 点击 **用手机扫码**，弹窗会展示一次性配对二维码（2 分钟有效、单次使用），同时仍可手动粘贴 URL。在 Android App 的「连接」页点击 **扫描电脑二维码**（支持相机扫码、手电筒和相册选码），确认要开放的目录后点击 **允许访问**，手机会把自身邀请 URL 用电脑的临时公钥加密回传中转，电脑解密后自动完成原有 Sonar Connect 配对并在设备列表打开手机目录。中转只保存密文和 claim token 哈希，不接触手机邀请密钥。Android 仅作为共享端：授权手机目录并由电脑连接访问，不提供从手机连接其他设备或浏览手机本地文件的入口；Android 13 及以上可安装 GitHub Alpha APK。

CLI 主机使用同一套能力：

```bash
sonar daemon --connect
# 自建中转时覆盖默认地址：
sonar daemon --connect --relay https://connect.example.com
# 主机停止后管理客户端：
sonar connect clients list
sonar connect clients revoke <fingerprint>|--all
```

Windows 安装包和便携版中使用 `sonar-cli.exe` 执行上述命令（`sonar.exe` 是 GUI 程序，在已有终端里也支持这些子命令）。
中转 Relay URL 的优先级为 `--relay` > `SONAR_CONNECT_BASE_URL` > `config.toml` 的 `[connect] relay_url` > 内置官方地址 `https://connect.mysonar.app`。部署口令为 `--host-secret-file` > `SONAR_CONNECT_HOST_SECRET` > 系统钥匙串；仅当中转部署时设置了 `CONNECT_HOST_SECRET` 才需要填写，它不参与端到端文件访问认证。除本地 Wrangler 开发可用的 `http://127.0.0.1:<port>` 外，只接受 HTTPS。

中转服务位于 `connectivity/`。合入 `main` 的相关变更会由 GitHub Actions 自动测试并部署到 `connect.mysonar.app`（需要仓库配置 `CLOUDFLARE_API_TOKEN` 与 `CLOUDFLARE_ACCOUNT_ID`）；部署、测试、API 与安全说明见 [connectivity/README.md](connectivity/README.md)。
