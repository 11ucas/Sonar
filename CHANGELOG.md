# 更新日志

## v0.4.0

### [#65](https://github.com/11ucas/Sonar/issues/65)

支持文件目录多视图拆分与顶部 Tab 栏拖拽排序、溢出滚动

- 左侧栏入口（收藏夹、iCloud Drive、原生 Finder 标签）、顶部/分屏 Tab 以及文件区文件夹右键菜单新增带图标示意的「垂直拆分视图」（左 | 右）与「水平拆分视图」（上 / 下），支持最多 4 个递归嵌套分屏。
- 拆分后的每个视图保持原有顶部 Tab 栏样式，预览区跟随各 Tab 独立维护，右上角视图模式、Vim 与预览开关跟随拆分区域独立控制。
- 打开文件夹默认不选中文件且预览区折叠，点击文件自动展开预览，点击目录空白处或关闭最后一个预览 Tab 自动折叠；右上角预览按钮支持「自动开启预览 / 关闭预览」切换并区分正常与闭眼图标。
- 支持将左侧栏入口、顶部/分屏 Tab 与窗口内单个文件夹拖拽至目录区上下左右边缘热区提示并拆分视图（文件夹需边缘悬停 300ms 以避免误触移动）。
- 拆分状态下单个 Tab 的视图亦可直接关闭并自动由剩余视图占满；点击左侧栏入口跟随当前焦点分屏替换，并支持多视图独立排序与实时目录刷新。
- 顶部与分屏 Tab 栏支持左右拖拽排序、最小宽度保护、隐藏滚动条横向滚动，以及溢出时的左右半透明渐变与可点击滚动箭头。

### [#53](https://github.com/11ucas/Sonar/issues/53)

新增远程设备统一上传与下载管理通道（SSH / Connect / S3）

支持远程单文件、多文件、单文件夹及多文件夹的异步上传与下载，包含断点续传（SQLite 持久化状态、SSH SFTP 偏移写、Connect Daemon 分片续传端点与 S3 Multipart 断点恢复）、超过 50 个文件自动打包 `.tar.gz` 合并传输并自动解压清理临时包；交互上新增远程右键「下载到本机」、拖出窗口下载（支持 Sonar 跨窗口与 macOS `NSFilePromiseProvider`）、本机文件拖入精准投递到文件夹/面包屑/Tab、本机右键「发送到 Sonar」二级主机菜单与远程目录选择弹窗（含单实例 `sonar send` 及 macOS/Linux 系统右键集成），并在设置弹窗新增「传输」分类与底部状态胶囊统一管理进度、暂停、取消与历史记录。

### [#70](https://github.com/11ucas/Sonar/issues/70)

在研发流程中约定 Agent 提交附带官方 Bot 的 Co-authored-by。

后续由 AI Agent 参与修改的提交会自动附上对应官方 Bot 的 Co-authored-by 信息，以便在提交记录与仓库贡献者中体现 Agent 参与。

### [#68](https://github.com/11ucas/Sonar/issues/68)

精简 Quick Jump 搜索界面，并支持按 Tab 切换全局与子目录搜索。

### [#64](https://github.com/11ucas/Sonar/issues/64)

Android 改为只作为 Sonar Connect 共享端，移除连接其他设备与本地文件浏览。

Android 现在只在单页 Sonar Connect 中授权目录、显式开启共享、生成邀请并管理已配对电脑。升级时会清理旧出站配对和凭据，保留手机身份、共享房间与已配对电脑；桌面端仍可连接并读写手机共享目录。

### [#60](https://github.com/11ucas/Sonar/issues/60)

下线 AI 分类与整理，保留 Finder 原生标签与 # 标签检索。

## v0.3.39

### [#58](https://github.com/11ucas/Sonar/issues/58)

每天下午 6 点，有变更才发正式版。

上海时间每天 18:00，如果还有没发布的更新，会自动合并并发布。当天没有待发布的变更，就不会发新版本。

### [#54](https://github.com/11ucas/Sonar/issues/54)

窗口变窄时优先保留文件名，并按大小、修改时间、添加时间依次收起其他列。

### [#52](https://github.com/11ucas/Sonar/issues/52)

重新设计「添加设备」弹窗，使用图标卡片、可选标注与悬停提示清晰呈现连接配置。

设备类型（Sonar Connect / S3 / SSH）、S3 服务商和认证方式改为带图标的单选卡片并区分视觉层级；表单采用标签置顶与关联字段双列排版，非必填项直接标注「可选」，SSH 密码改用密文输入并支持通过文件选择器导入私钥。S3 的只读、路径式寻址、条件写入与临时凭证选项改为复选框并附带悬停说明，Cloudflare R2 高级设置改为折叠展开，去除零散提示框，保持黑白灰极简观感。

### [#44](https://github.com/11ucas/Sonar/issues/44)

iCloud 云盘改为按需授权启用，并支持在设置页随时关闭。

打开 Sonar 时默认不再访问 iCloud 云盘目录，也不会触发 macOS 权限申请弹窗。点击侧边栏「iCloud 云盘」后将弹出开启确认弹窗，用户确认开启后才申请系统授权并启用浏览、搜索与索引联动；权限被拒或未登录时会在弹窗内直接提供系统设置跳转与重试引导。在「设置 → 通用」中可随时关闭或重新开启 iCloud 云盘，关闭后会立即停止监听并清理本地索引中的 iCloud 记录。

### [#50](https://github.com/11ucas/Sonar/issues/50)

修复 macOS Spotlight CI 在独立测试卷上的索引稳定性。

将 `macos-spotlight` 工作流改为挂载独立空 APFS 卷运行 Spotlight 索引验证，避免整盘冷索引争抢导致超时，并在测试等待期间定期重试 `mdimport`。

### [#46](https://github.com/11ucas/Sonar/issues/46)

Alpha 版本可以在关于页切换各功能分支的最新构建。

关于页仍会检查最新正式版。Alpha 包里还可以看到每个功能目前最新的一条构建，点一下就换过去，也可以装回当前正式版。

### [#48](https://github.com/11ucas/Sonar/issues/48)

为从常用位置打开 Git 仓库补上自动树形视图测试。

点开包含 .git 的常用位置时，会自动使用树形视图。worktree 的 .git 文件同样适用。上层目录本身不是仓库时保持列表，进入里面的仓库后再切换。

### [#42](https://github.com/11ucas/Sonar/issues/42)

复用系统索引，并支持在指定目录现场搜索文件和正文。

macOS 快搜使用 Spotlight，Windows 搜索后端使用 Windows Search。也可按需搜索当前目录及子目录，支持 SSH 和 S3。Sonar 停止在后台建立全量搜索索引，并保留已有分类、标签和访问记录。

### [#40](https://github.com/11ucas/Sonar/issues/40)

升级为探头多源小狐狸新 Logo，并统一桌面端、官网与 Android 图标。

以现代 macOS 蓝白文件窗口为基础，换上扒着卡片探头眨眼的调皮小狐狸主角，背后扇形露出象征多类型与多数据源的青绿、靛紫卡片，前景配三点互联指示条。桌面端关于页升级为 60×60 完整彩色 Logo 展示，同步更新 App 图标（macOS/Linux）、配套单色小狐狸托盘图标与官网品牌图，并将 Android 拆分为彩色启动图标与单色剪影通知小图标。

### [#38](https://github.com/11ucas/Sonar/issues/38)

远程连接 macOS、Linux 或 Windows 设备时，左侧常用位置菜单与对端设备保持一致。

通过 Sonar Connect 或 Daemon 连接另一台桌面设备时，侧边栏现在会同步展示对端设备实际的常用位置（含对端自定义目录与排序，未自定义时按对端系统默认目录展示），并按对端操作系统术语配合本机界面语言显示。同步结果会持久化缓存以支持离线查看，切换设备或刷新时自动更新，同时补齐跨平台访问 Windows 远端路径时的导航与高亮兼容。

### [#36](https://github.com/11ucas/Sonar/issues/36)

目录搜索框右侧留出与路径栏相同的边距。

### [#33](https://github.com/11ucas/Sonar/issues/33)

推出 Sonar Android 首期，支持与电脑双向访问文件。

Android 13 及以上可通过 Sonar Connect 扫码连接电脑，也可以把单独授权的手机目录共享给电脑。手机支持网格和列表浏览、当前目录筛选及单文件传输。

## v0.3.38

### [#31](https://github.com/11ucas/Sonar/issues/31)

为 Sonar 新增基于 GitHub Pages 的产品介绍页。

新增 `website/` 静态站点（Vite + TypeScript），采用极简黑白灰网格布局，提供中英文双语与深浅色切换、多平台一键安装命令复制、核心功能交互预览、真机界面展示以及站内 `⌘K` Quick Jump 面板，并配置 GitHub Actions 自动构建与 GitHub Pages 部署工作流。

### [#29](https://github.com/11ucas/Sonar/issues/29)

修复全局搜索输入后立即按回车或改回先前关键词时无法显示匹配结果的问题。

### [#27](https://github.com/11ucas/Sonar/issues/27)

Release PR 的检查计入 main 的保护规则。

release/next 上补跑的 CI 会把 test-and-build、connectivity 和 macos-native-tags 的结果写到提交上，合并时保护规则认这三项。

### [#25](https://github.com/11ucas/Sonar/issues/25)

Release PR 补跑 CI 时有权限发起检查。

更新 release/next 之后，Actions 会用自己的 token 触发 test-and-build、connectivity 和 macos-native-tags。

### [#23](https://github.com/11ucas/Sonar/issues/23)

Release PR 会跑 main 要求的 CI。

release/next 由 Actions 推送，推送本身不会触发检查。更新这个分支后会补跑 test-and-build、connectivity 和 macos-native-tags。

### [#16](https://github.com/11ucas/Sonar/issues/16)

新建 Issue 时要标明 Bug 或 Feature。

问题修复用 Bug，功能和优化用 Feature。没有类型时，分支检查不会通过。

### [#21](https://github.com/11ucas/Sonar/issues/21)

修复框选文件和文件夹时拖到顶部或底部无法继续滚动的问题。

在列表、树形和网格视图中，按住鼠标拖到视图边缘即可持续滚动并选中屏幕外的项目。

### [#18](https://github.com/11ucas/Sonar/issues/18)

正式版改为攒一批再发。

功能合并进主干后不再立刻发布。未发布的变更会汇总到一个 Release PR，合并它才打正式版。
