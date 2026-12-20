# 远程设备与对象存储

## 设备管理

打开 **设置 → 设备** 可集中管理本机与通过 Sonar Connect 连接的远程主机（以及可编辑、可移除的历史直连 Daemon 记录）。设备页只负责管理，不负责切换；切换设备仍从左上角设备选择器完成。本机行只读，远程行会显示在线状态、类型、位置以及离线或仅会话状态。「添加设备」直接进入 Sonar Connect URL 表单，不再显示类型卡片。

新设备通过 **Sonar Connect URL** 接入：粘贴另一台设备生成的邀请 URL，连接成功后自动采用对端设备名，重名时追加短 Host ID。Sonar Connect 设备的中转 URL 固定，只能改名；移除后重新配对才能换主机。旧直连 Daemon 记录仍可加载并编辑地址，但新 UI 不再创建普通 Daemon。

SSH/SFTP 与对象存储连接作为「位置」管理：侧边栏「位置」标题旁的 **+** 打开「添加位置」弹窗，支持当前平台已有的网络位置入口（macOS 连接服务器；Windows 映射网络驱动器、打开 UNC 路径）以及对象存储、SSH / SFTP。已添加的 SSH/S3 会常驻显示在本机系统位置之后、废纸篓之前，并显示离线、缺少凭据或仅会话状态。位置行可右键打开、编辑位置或移除位置，悬停也提供编辑与移除按钮；点击位置或在「添加位置」中连接成功后，会在当前窗口当前标签打开（不遵循 Sonar Connect 设备切换的新窗口策略）。编辑 SSH 可修改连接与 Root 信息，已保存密码不会回显，留空保持并可显式清除；编辑 S3 可修改 Bucket、Prefix、区域、端点、认证方式与写入选项，手动凭据留空保持，填写则整体替换。名称修改可离线保存；地址、Root、Bucket、认证方式或凭据发生变化时会先验证连接。移除位置会删除离线快照与已保存凭据，且不可撤销。

删除前会显示原生破坏性确认。确认后会清除该主机的离线索引快照与已保存凭据，所有位于该主机的窗口和标签页会回到本机目录；设置页保持打开。此操作不可撤销。

## 对象存储（S3 兼容）

在侧边栏「位置」点击 **+**，选择「对象存储」，内置以下服务商预设：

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

在 **设置 → Sonar Connect** 点击 **开启** 并确认即可使用内置官方中转（`https://connect.mysonar.app`），无需填写地址；自建服务可通过 `config.toml`、环境变量或 CLI 覆盖中转地址，界面不再显示高级配置。开启后「连接」页签会自动展示二维码和链接，在重新生成前持续有效且可供多台设备配对；点击 **重新生成** 会立即使旧链接失效，已配对设备不受影响。**已配对** 页签展示设备名称、平台与配对时间，悬停设备项可断开匹配（需确认）。**关闭 Connect** 会立即停止服务并断开访问，但保留配对关系，重新开启后已配对设备仍可访问。另一台桌面端在 **添加远程主机 → Sonar Connect** 粘贴该 URL 即可连接。Android 仅作为共享端：授权手机目录并由电脑连接访问，不提供从手机连接其他设备或浏览手机本地文件的入口，界面也不再提供中转高级设置；Android 13 及以上可安装 GitHub Alpha APK。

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
