# 更新日志

## v0.4.12

### [#612](https://github.com/11ucas/Sonar/issues/612)

降低目录条目内存占用：稀有元数据改为按需存放，同时保持 JSON 与远程、存储、CLI 兼容。

`provider.Entry` 现在只保留常用字段，回收站信息、iCloud 云占位状态和 AddedTime 等稀有元数据按需存放在 `EntryExtras` 中，普通目录条目不再为这些字段付费。JSON 字段名与扁平结构保持不变，旧版本数据仍可正常读取。

### [#611](https://github.com/11ucas/Sonar/issues/611)

降低大目录加载后的内存占用：默认收紧 GC 目标，并在空闲时自动归还内存页。

桌面端默认将 GOGC 调整为 75，大目录加载完成后由后台 memtrim 低频观测堆峰值与空闲状态，在空闲窗口、最小可归还内存和频率上限内异步归还空闲页。可通过 `GOGC`、`SONAR_GOGC`、`GOMEMLIMIT`、`SONAR_GOMEMLIMIT` 和 `SONAR_MEMTRIM*` 环境变量覆盖。

### [#609](https://github.com/11ucas/Sonar/issues/609)

降低大目录内存：无过滤时过滤视图复用目录列表，并消除默认排序时的重复排序。

### [#606](https://github.com/11ucas/Sonar/issues/606)

修复每日发版 CI 剩余卡点：缩短 macOS Runner 占用并规避 hdiutil / Windows 偶发失败。

Release Gate 与正式版发布共享 macOS 并发互斥，iOS 按需构建单个切片，macOS E2E 跳过多余的 `.zip`/`.dmg` 打包并对瞬时 `hdiutil` 占用退避重试；修复 Windows 同步测试轮询与历史快照竞态，放宽每日发版等待窗口，并在超时或流水线已被新提交取代时正确提示。

### [#596](https://github.com/11ucas/Sonar/issues/596)

并行解压无路径冲突的 ZIP 压缩包，显著提升包含大量小文件的压缩包解压速度。

加密压缩包、存在路径冲突的压缩包以及 7Z、RAR 等格式继续使用串行解压，安全校验与大小上限保持不变。

### [#597](https://github.com/11ucas/Sonar/issues/597)

并行优化大目录永久删除，提升大量文件清理速度并兼顾只读文件、符号链接与占用重试。

### [#582](https://github.com/11ucas/Sonar/issues/582)

优化 ZIP、7Z、RAR 解压性能：在目标目录同卷暂存后直接重命名发布，目标已存在时按项移动合并，避免逐文件二次复制。

10,000 项 ZIP 解压明显更快；密码错误或解压失败时仍不会污染目标目录。

## v0.4.11

### [#578](https://github.com/11ucas/Sonar/issues/578)

修复每日发版 CI 中 macOS Runner 资源抢占与瞬时失败卡点。

合并 Release Gate 中的 macOS 单测、打包 E2E（含 Spotlight）与 iOS 模拟器测试到同一 macOS Runner，移除 `main` 推送时与 Release Gate 重复争抢的 CI 触发，修复 `build-release.yml` 在 macOS Runner `abandoned` 超时后误执行 `publish` 报错的问题，并为 `release-pr.sh` 与 `release-schedule.sh`（覆盖 Release Gate 与正式发布）补充增量 `gh run rerun --failed` 自动重试。

### [#451](https://github.com/11ucas/Sonar/issues/451)

修复在减弱动态效果（如 Windows 关闭动画效果）下打开下拉选择框或菜单后无法关闭、持续拦截点击并锁定焦点的问题。

修复 Liquid Glass 下拉选择框与菜单在关闭时未尊重减弱动态效果设置导致弹窗与遮罩层无法复位的问题，同时允许下拉面板在展开过程中直接响应选项点击，并补充回归测试。

## v0.4.10

### [#564](https://github.com/11ucas/Sonar/issues/564)

修复 Pre-version 预发包在不可变 Release 仓库中先发布后上传资产导致失败的问题，现在会先以草稿上传全部安装包再发布。

### [#561](https://github.com/11ucas/Sonar/issues/561)

修复 Release Gate 的 Pre-version iOS TestFlight 打包缺少 Go 核心框架，以及仅 iOS 改动时 iOS 单测被误跳过的问题。

### [#559](https://github.com/11ucas/Sonar/issues/559)

修复 Release Gate 的 Pre-version Android APK 打包因缺少 dist 目录失败，并补齐 Release schedule 回写提交状态所需权限。

### [#557](https://github.com/11ucas/Sonar/issues/557)

修复每日发版自动重试 Release Gate 时，`gh workflow run` 输出的运行链接混入 run id 导致 schedule 立即失败的问题。

### [#554](https://github.com/11ucas/Sonar/issues/554)

项目协议由 MIT 切换为 Apache-2.0。

新版本采用 Apache-2.0 许可证并新增 `NOTICE` 说明版权与第三方组件；此前发布的版本仍按 MIT 许可证提供。

### [#551](https://github.com/11ucas/Sonar/issues/551)

修复每日发版在 Release Gate 因 macOS runner 抢占失败后长期卡住的问题：同一提交的瞬时失败会自动重试，并把重试结果同步回 Release PR 状态。

### [#548](https://github.com/11ucas/Sonar/issues/548)

修复 Windows 系统代理下手机扫码配对无法生成二维码的问题：Sonar Connect 中转请求与应用更新现在会跟随系统代理，不再直连超时。

### [#397](https://github.com/11ucas/Sonar/issues/397)

v1 集成分支工具链适配：PR 目标分支、changeset/CI 基线与 Alpha 说明可通过仓库变量 RELEASE_BASE 指向集成分支。

默认仍为 main。设置 RELEASE_BASE=release/v1.0 后，功能分支会开向集成分支、diff 基线随目标分支计算，PR 正文使用 Refs #N 而不提前关闭 Issue。

### [#427](https://github.com/11ucas/Sonar/issues/427)

新增 v1.0 开发路线图与集成分支发布约定。

文档说明 v1.0.0 的主线、里程碑、Issue 依赖与发布流程，供后续迭代按图推进。

### [#382](https://github.com/11ucas/Sonar/issues/382)

Markdown 预览与所见即所得编辑支持 Mermaid 图表。

### [#395](https://github.com/11ucas/Sonar/issues/395)

PR 按改动范围执行 CI；Alpha 构建改为在 PR 评论 `/alpha <平台>` 按需触发，只打包请求的平台，macOS 打包才占用 macOS runner。

### [#393](https://github.com/11ucas/Sonar/issues/393)

撤销未达到预期的 mainwin 内部拆分重构，恢复原有源码结构，避免继续扩大拆分带来的维护与回归风险。

### [#383](https://github.com/11ucas/Sonar/issues/383)

按改动路径跳过无关的 macOS / iOS / Android 等重型 CI 任务，同一 PR 连续推送时立即取消过期运行，PR 等待时间大幅缩短。

纯桌面 UI、桌面入口、文档、官网与连通性服务的改动不再占用 macOS runner，也不再触发 iOS 模拟器与 Android 构建；只要改动真正影响对应平台，仍会照常执行。主分支与每日发版的回归范围不变，每天仍会跑三端全量单测与重型 E2E。

### [#221](https://github.com/11ucas/Sonar/issues/221)

修复 Windows 下索引路径分隔符与文件权限测试，并将 Windows 单元测试恢复为全量 `go test ./...`。

### [#374](https://github.com/11ucas/Sonar/issues/374)

SSH 连接新增 known_hosts 校验、首次信任确认与指纹变更告警。

首次连接会展示主机地址、密钥类型与 SHA256 指纹，确认后才写入 known_hosts 并继续连接；如果服务器指纹发生变化，Sonar 会以高危告警阻止连接，默认取消，只有明确确认后才会替换旧指纹并重连。

### [#375](https://github.com/11ucas/Sonar/issues/375)

修复 Linux 本机全局搜索与 Linux/NAS Daemon 联邦搜索，新增轻量路径索引回退。

在缺少系统索引（Spotlight / Windows Search）的 Linux 桌面端与无头 Linux/NAS `sonar daemon` 上启用仅路径元数据的轻量索引（不提取文件正文），恢复 `Cmd/Ctrl+K` 全局文件名/目录/媒体搜索与 `@host` / `@all` 联邦检索；支持扫描条目上限保护、`config.toml` 的 `search_index_mode`（`auto` / `off`）、Linux 设置页开关，以及 `sonar daemon --index` / `--index-root` 参数。

### [#371](https://github.com/11ucas/Sonar/issues/371)

优化应用内更新下载稳定性，支持断点续传、自动重试与空闲超时，并修复 macOS 系统代理失效问题。

更新包下载遇到建连超时、连接中断或卡死时会自动重试并通过 HTTP Range 断点续传（服务端不支持 Range 时自动回退重下），下载总上限放宽至 60 分钟并引入 45 秒空闲读超时；同时修复 macOS 系统代理（含 HTTP/HTTPS/SOCKS 与 PAC 自动配置）此前因 CoreFoundation 符号名和键名偏差未生效的问题。

### [#360](https://github.com/11ucas/Sonar/issues/360)

暂存空间新增 macOS 刘海/灵动岛拖入动效（仅刘海屏，移除常驻待处理胶囊）

- 在带物理刘海的 Mac 上，拖起 Finder / 桌面或 Sonar 内部及远程文件时，顶部刘海会弹性展开并显示「放入暂存区」；拖入释放后会有轻微回弹与打勾动画（重复文件提示「已在暂存区」），右键菜单或侧边栏加入暂存区也会复用该轻确认反馈。无操作时完全隐藏，不再显示常驻的「待处理」胶囊；无刘海 Mac 及其他平台不启用此效果。
- **设置 → 通用** 新增「刘海暂存动效」开关（仅 macOS 显示，默认开启，支持实时启停并持久化）。
- 使用纯无边框 `MyGoFlyout` 并清除 `mygo` 根节点主题背景，确保深浅模式下刘海两侧凹圆角外围完全透明。
- 优化设置页布局：将圆形 `<` 返回按钮移至左侧边栏顶部右对齐位置。

### [#370](https://github.com/11ucas/Sonar/issues/370)

修复手机重开 App 后不恢复共享、电脑点击已配对设备无法自动重连的问题。

Android 现在会记住「共享中」状态：重新打开 App、进程被系统回收或手机重启后自动恢复共享，只有点「停止共享」才会关闭。恢复后已配对电脑无需重新扫码即可继续访问手机共享目录。

桌面端在手机离线时会说明「手机已停止共享」，选中当前已经打开的离线设备也会立刻重新连接，手机恢复共享后目录自动回来。

### [#368](https://github.com/11ucas/Sonar/issues/368)

iOS 版支持 TestFlight 内测分发，并修复 App Store 上传失败与每次填写出口合规的问题。

App Icon 改为不含 Alpha 通道的标准图标，Info.plist 声明不使用非豁免加密；新增 iOS 签名与打包上传脚本，正式版与预发布构建会归档、导出并上传 TestFlight。

### [#365](https://github.com/11ucas/Sonar/issues/365)

修复官网「当前系统」卡片下载按钮点不动的问题。

安装区会给当前系统的卡片加一层流光边框，这层装饰此前盖在卡片上方并吞掉了点击。现在它不再拦截鼠标事件，macOS、Windows、Linux 用户可以正常点按自己的下载按钮。

### [#346](https://github.com/11ucas/Sonar/issues/346)

新增原生 iOS App，完整对标移动端 Sonar Connect 共享端交互。

iOS 版提供连接、目录、设置三页：可扫描电脑配对二维码并在确认目录后允许电脑访问，也可展示手机邀请二维码或复制链接；支持内置 Sonar 目录与「文件」中的目录授权、共享开关、重命名校验、已配对电脑详情与连接路径、深浅主题。共享仅在前台活跃期间保持，切到后台会断开并在回到前台时自动重连；适配 iOS 17+ 的 iPhone 与 iPad，并复用现有 Go 核心。

## v0.4.9

### [#359](https://github.com/11ucas/Sonar/issues/359)

大图标视图中的视频文件现在会像图片一样展示首帧缩略图，并在缩略图中心叠加半透明播放按钮；加载中或不可用时自动回退至默认文件图标。

### [#363](https://github.com/11ucas/Sonar/issues/363)

参考 Finder 重新设计 macOS 顶部菜单栏，补齐显示/前往/帮助菜单并修复中英文混排。

补齐 `Sonar`、`文件`、`编辑`、`显示`、`前往`、`窗口`、`帮助` 完整菜单结构，同步调用 `mygo.App.SetLocale` 统一中英文显示，移除原生 UI 下无效的浏览器菜单项（Reload/Zoom/DevTools），并实时同步视图、排序、侧边栏、预览、隐藏文件勾选态及历史/选中/废纸篓可用态。同时对菜单快捷键做输入冲突防护，避免抢占输入框按键或干扰设置中的快捷键录制。

### [#322](https://github.com/11ucas/Sonar/issues/322)

图片编辑器导出滑杆与毛玻璃弹窗操作按钮升级为独立液态玻璃组件，并新增可独立开源的 MyGo 液态玻璃组件模块与组件画廊窗口。

基座模块 `github.com/11ucas/mygo-liquid-glass`（已完整覆盖参考库全部 23 个顶层组件（v0.1 15 个 + v0.2 的 Morph、PageControl、ActionSheet、Callout、SearchField、Notice + v0.3 的 Composer、ColorPicker））不依赖 Sonar 内部代码，提供带真实背景折射的透镜、弹簧动效、菜单/对话框/气泡与画廊演示，可在其他 MyGo 项目中使用。

同时，Sonar 设置页全部分类（通用、外观、设备、传输、Sonar Connect、同步、快捷键、默认应用、应用资源、关于）及相关子弹窗中的开关、分段选择、下拉、搜索框、文本输入框、按钮与行内菜单已替换为独立液态玻璃组件，保留原有布局、键位与无障碍标签；组件库新增通用的 `TextField` 及若干尺寸/禁用/回调选项以支持这次迁移，并将各组件默认尺寸统一为 32 DIP 控件高度（紧凑 28 DIP、Switch 轨道 40×22），使设置页与其他界面保持紧凑一致。

顶部工具栏按钮同步升级为独立液态玻璃组件与共享 GlassScope 材质：侧栏顶部折叠/搜索按钮、新建标签圆钮及底部设备选择胶囊改用/对齐液态玻璃组件，返回/前进组、视图模式分段与更多/搜索组使用库统一玻璃材质与指针高光，并按参考图收紧为 30 DIP 外高、26 DIP 按钮、2 DIP 组内边距及一致的分段/路径胶囊留白。

修复与收口：同步编辑弹窗的路径行与规则行去掉多余方框底色并统一为平面行，选中时效卡改用中性描边；应用选择器与添加设备弹窗底栏去掉异色背景带；Select 在窄列表中隐藏无图标时的空白图标位，修复单位下拉文字被挤没的问题；底部设备选择器保留原有样式不换。

### [#355](https://github.com/11ucas/Sonar/issues/355)

设置入口从居中弹窗改为整窗水平翻页转换

点击左下角「设置」或按 Cmd/Ctrl+, 时，主工作区向左视差退让并由全窗设置页从右侧推入；支持顶部返回按钮、Esc（按子层优先关闭）与 Cmd/Ctrl+[ 返回，并在宽屏下居中限宽排版，同时保留 macOS / Windows / Linux 原生窗口控制体验。

### [#349](https://github.com/11ucas/Sonar/issues/349)

重构产品卖点、官网垂直叙事页面与中英文 README

- 官网更新主定位为「不止 Finder，你的全设备原生文件工作台」，将原 Bento 卡片网格重构为 7 大核心卖点全宽垂直铺放与底部「更多顺手细节」6 宫格；
- 对照 Sonar 真实界面与设计规范，构建多设备下拉与局域网直连/中转切换、Android 扫码配对与移动端黑白灰界面、添加对象存储预设与云桶外链、多 Tab 垂直/水平/拖拽/预览分屏、类 Vite+ 四功能切页预览编辑（Markdown 所见即所得、代码、压缩包多栏、独立图片编辑器）及实时 Quick Jump 等双语双主题交互组件；
- 同步重写 `README.md` 与 `README.zh-CN.md`，对齐最新 7 大核心卖点顺序、实测性能数据与平台能力。

### [#350](https://github.com/11ucas/Sonar/issues/350)

Android 端新增应用内检查更新与安装更新。

正式版、预发版与 Alpha 构建会按各自渠道检查新版本；设置页展示更新卡片与更新说明，下载后校验 SHA-256 与 APK 签名并调起系统安装器完成更新。

### [#348](https://github.com/11ucas/Sonar/issues/348)

为标签页添加与关闭加入胶囊展开折叠动效。

新建标签页时，胶囊从加号旁展开，标题内容淡入，后续标签与加号平滑推开；关闭时胶囊在原位收拢，周边标签连续补位，激活玻璃胶囊柔和交接给相邻标签。批量关闭会错峰收起，连续操作从当前宽度衔接；开启“减少动态效果”时跳过宽度动画。

### [#345](https://github.com/11ucas/Sonar/issues/345)

Android 共享端新增只读媒体，桌面端常用位置可直接浏览手机照片、视频与音频

手机「目录」页可开启照片与视频、音乐与音频的只读共享，通过系统媒体库按相册/目录结构呈现，在电脑侧边栏「常用位置」提供照片、视频、音频入口。所有已配对电脑只读可见，不能修改或删除；文档、下载和应用数据仍通过授权目录共享。

### [#343](https://github.com/11ucas/Sonar/issues/343)

新版本发布后官网自动同步最新版本号与下载链接，不再因 GitHub API 限流而显示旧版本。

### [#341](https://github.com/11ucas/Sonar/issues/341)

修复 Markdown 所见即所得编辑中任务清单复选框与文字错行、选中文字后格式工具条竖排的问题。

### [#339](https://github.com/11ucas/Sonar/issues/339)

升级 SONAR 极简眨眼小狐狸品牌 Logo 与全端 Icon，统一视觉符号并提升小尺寸辨识度。

保留现有「声呐蓝 + 暖橙眨眼小狐狸」视觉基因，移除旧版 App Icon 中冗余的卡片、爪子、三点条与杂色细节，并将 macOS/Windows/Linux 应用图标、横版 SONAR 品牌 Logo（深浅双主题）、Sonar Connect 锁标、官网导航与 Favicon、单色托盘图标及 Android 启动与通知图标全部统一为同一极简眨眼小狐狸标识，同时微调 SONAR 几何字标字重与字距。

### [#332](https://github.com/11ucas/Sonar/issues/332)

Sonar Connect 同一局域网内优先直连，界面展示「局域网直连 / 经中转」状态与原因。

已配对设备会自动探测并切换到局域网 mTLS 直连，文件与搜索流量不再经过中转；无法直连、直连中断或 Relay 不可用时会自动回落，并在客户端与主机（含 Android）界面显示当前连接路径及中转原因。

远程设备退出或离线时展示优雅兜底页，支持重试、返回本机、设备设置与自动恢复，不再向用户暴露底层中转 URL 或 HTTP 错误。

### [#334](https://github.com/11ucas/Sonar/issues/334)

macOS 正式版、预发布版与 Alpha 包启用 Apple Developer ID 签名与公证，浏览器下载首次打开不再被 Gatekeeper 拦截，系统权限在更新后保持稳定。

macOS 的 `.dmg` / `.zip` 现使用 Developer ID Application 证书签名并开启 Hardened Runtime，已提交 Apple 公证并装订票据。从旧 ad-hoc 版本首次升级到本版本时，由于应用身份变更，完全磁盘访问等系统权限需要最后重新授权一次，之后更新会沿用授权。

### [#336](https://github.com/11ucas/Sonar/issues/336)

Markdown 预览支持所见即所得编辑，可直接在排版好的文档里写作，也能随时切回源码。

编辑 Markdown 时默认进入所见即所得界面：标题、列表、任务清单、引用、提示框、表格、代码块、公式和图片都能直接看到最终效果；工具栏可一键切回源码编辑，保存、冲突检测与编码/换行保留保持不变。含 frontmatter、MDX、脚注、引用式链接、行内 HTML 或体积较大的文档会自动使用源码编辑并提示原因。

### [#330](https://github.com/11ucas/Sonar/issues/330)

修复 Android 目录重命名弹窗打开即误报校验错误的问题，并让全屏扫码页隐藏底层界面的无障碍语义、拦截穿透点击。

### [#328](https://github.com/11ucas/Sonar/issues/328)

移动端全新黑白灰界面并支持扫码连接电脑：在桌面端添加设备时展示二维码，手机扫码确认目录后电脑即可访问手机文件。

Android 端重做为「连接 / 目录 / 设置」三页，新增相机扫码、手电筒、相册选码、连接确认面板、目录重命名与已配对电脑管理；桌面端「添加设备 → Sonar Connect」新增「用手机扫码」，手机出示二维码/链接的备选流程仍然保留。

### [#325](https://github.com/11ucas/Sonar/issues/325)

优化「最近使用」中「最近添加」「最近修改」的加载速度，切换子标签更快并减少重复查询。

- macOS Spotlight 查询改为只搜索允许的顶层目录，并提前停止扫描，避免对 `~/Library` 等忽略路径做全量排序。
- 为「最近添加」「最近修改」增加短时缓存，窗口重新聚焦与来回切换子标签时复用结果；手动刷新仍会强制重新查询。
- 保留 Spotlight 无结果或不可用时的遍历兜底，并缓存结果避免重复遍历。

### [#323](https://github.com/11ucas/Sonar/issues/323)

同步目标设备离线时自动重新连接并继续同步。

应用重启后或目标设备短暂离线恢复后，Sonar Sync 会自动尝试连接已保存的目标设备（S3、SSH、Sonar Connect），无需先手动打开目标设备；在新建或编辑同步时选择离线目标设备也会自动发起连接。

### [#310](https://github.com/11ucas/Sonar/issues/310)

Git Project 升级为 Dev Mode：右侧固定开发侧栏整合工作树、分支、Changes diff 与 Pull Request，支持 Code / JSON / Markdown 默认编辑和双击文件夹预览。

- 进入本地 Git 仓库自动进入 Dev Mode：文件目录默认收窄到最小宽度，预览区占满剩余空间，窗口最右侧新增 220px 固定 Dev 侧栏（工作树、分支、Changes、Pull Requests），右上角移除工作树/分支胶囊并新增「在 Zed / VS Code 打开」按钮
- Changes 汇总相对 HEAD 的已暂存、未暂存和未跟踪文件，点击在预览区打开可复用的只读 diff Tab：文件卡片堆叠、红绿行内差异、灰色折叠未变更区域、支持文件操作与实时刷新
- Pull Requests 通过本机 gh CLI 显示当前分支的 GitHub PR 状态（Draft、检查、评审、冲突、就绪等），不可用时给出提示，不执行合并
- Dev Mode 下 Code / JSON / Markdown 默认进入编辑模式（沿用现有保存与冲突处理），首次修改才固定 Tab；双击文件夹在预览区打开或聚焦文件夹预览 Tab 而不进入目录

### [#320](https://github.com/11ucas/Sonar/issues/320)

构建产物改回 GitHub 托管：停止上传 Cloudflare R2，稳定版与 Pre-version 直接从 GitHub Releases 检查更新和下载，Alpha 下载链接改由 GitHub `alpha-builds` 分支提供。

### [#318](https://github.com/11ucas/Sonar/issues/318)

修复 Pages 发布 Alpha 页面写入路径错误导致 /alpha/ 页面 404 的问题。

### [#316](https://github.com/11ucas/Sonar/issues/316)

修复 Pages 部署打包全部 Alpha 历史产物导致体积过大失败的问题，Alpha 页面只发布索引和清单。

### [#296](https://github.com/11ucas/Sonar/issues/296)

「位置」新增「应用资源」微信入口：在设置「应用资源」中开启后，可只读浏览、筛选和导出微信下载的文件、图片与视频，自动解密 .dat 图片；WXGF 原图按需还原满分辨率（macOS 系统解码或本机 ffmpeg），无解码能力时使用高清图或缩略图预览。

### [#314](https://github.com/11ucas/Sonar/issues/314)

官网静态媒体改为由 R2 自定义域名直连 Cloudflare CDN 并使用内容哈希文件名，移除多余的 Worker 代理层。

### [#312](https://github.com/11ucas/Sonar/issues/312)

官网静态媒体改由 Cloudflare R2 与 static.mysonar.app CDN 加速加载，大幅提升访问速度。

### [#306](https://github.com/11ucas/Sonar/issues/306)

优化图片编辑窗口顶栏：红绿灯与左右控件统一垂直居中，撤销/重做、保存与另存为下拉按钮改用与主窗口一致的液态玻璃风格。

### [#298](https://github.com/11ucas/Sonar/issues/298)

预览框升级为文件内容框：支持 Code、JSON、Markdown 编辑与保存。

- 三类文本文件顶部工具栏提供「预览 / 编辑」切换，编辑态内置离线 CodeMirror 6（支持语法高亮、查找、自动缩进与撤销重做），懒加载不增加预览开销
- 工具栏保存按钮或 Cmd/Ctrl+S 显式保存；未保存标签显示圆点，关闭标签、目录标签或窗口前确认是否放弃
- 保存保留原文件 BOM 与换行风格，仅允许编辑 UTF-8 / UTF-8 BOM 文件；二进制、超过 4 MiB、非 UTF-8 与只读来源保持只读并提示原因
- 外部修改导致保存冲突时提供重新加载、覆盖保存或取消；JSON 在编辑态校验语法并在非法时阻止保存，格式化/压缩直接作用于编辑内容
- 切回预览时渲染当前未保存内容，再次进入编辑保留缓冲与撤销历史；JSON 树/原文视图和 Markdown 渲染、目录大纲继续可用

### [#303](https://github.com/11ucas/Sonar/issues/303)

图片预览新增「编辑」入口：打开独立图片编辑窗口，支持旋转、翻转、裁剪、缩放、格式转换与压缩，并可撤销重做、覆盖原图或另存为新图片，保留 EXIF/ICC 元数据。

### [#299](https://github.com/11ucas/Sonar/issues/299)

新增 Word 文档预览：支持 DOCX 等 OOXML 文档的样式段落、列表、表格、图片与链接，提供纸张视图、大纲导航、缩放和文档内查找。

支持 `.docx` / `.docm` / `.dotx` / `.dotm`，覆盖本地、远程主机与对象存储文件；旧版 `.doc` 仍可从系统默认应用打开。

### [#300](https://github.com/11ucas/Sonar/issues/300)

官网首屏主标题字号缩小并改为单行展示。

### [#294](https://github.com/11ucas/Sonar/issues/294)

对象存储支持配置外链基础 URL，并在单个文件右键菜单中复制访问链接或 1 小时临时签名链接。

每个对象存储连接可配置可选的外链基础 URL（留空则不显示复制访问链接）；右键菜单同时提供复制临时链接，编辑连接时可修改或清空外链配置，兼容已有连接。

### [#288](https://github.com/11ucas/Sonar/issues/288)

官网落地页采用 Linkify 模板全新重构。

改用 Next.js 静态导出与 Tailwind CSS，带来新的 Hero、特性 Bento、三步上手、平台下载与开源社区布局，同时保留中英文切换、浅色 / 深色主题、默认稳定版平台下载、终端安装命令、媒体灯箱与 ⌘K Quick Jump。

### [#289](https://github.com/11ucas/Sonar/issues/289)

同步状态与设置页同步图标改为上下箭头，避免与刷新操作混淆。

## v0.4.8

### [#274](https://github.com/11ucas/Sonar/issues/274)

回收站/废纸篓支持应用内浏览、放回原处与清空。

- **Windows 回收站**：在 Sonar 内直接查看 `$I/$R` 回收站条目（原位置、删除时间、大小），支持单个/批量放回原处、全部还原和清空，原目录不存在时自动重建，同名目标不会静默覆盖。
- **macOS 废纸篓**：删除时持久化记录原位置与删除时间，右键可“放回原处”或全部还原；通过系统/外部删除的条目会明确提示原位置未知，重名冲突自动生成不冲突副本。
- **Linux FreeDesktop Trash**：解析 `info/*.trashinfo` 元数据并支持放回原处、清空与永久删除；跨卷删除到回收站不可用时给出明确提示。
- **撤销与持久化**：删除记录存入本地 SQLite，与文件操作撤销栈联动，撤销删除后自动清理还原记录与元数据。
- **多语言与反馈**：新增操作的中英文界面文案，在回收站视图底部展示成功/失败反馈。

### [#273](https://github.com/11ucas/Sonar/issues/273)

支持与 Finder / Windows 资源管理器互相复制、剪切、粘贴本地文件。

- 在 Sonar 中复制或剪切本地文件、文件夹后，可直接粘贴到 Finder 或 Windows 资源管理器，并保留复制/剪切语义。
- 在 Finder / Windows 资源管理器复制或剪切文件后，可在 Sonar 当前本地目录粘贴；远程主机或对象存储视图会提示仅支持粘贴到本地目录。
- 保留 Sonar 内部、跨窗口与跨主机的文件剪贴板；远程与对象存储条目不会写入系统剪贴板。
- 监听系统剪贴板变化并在窗口重新聚焦时同步，粘贴菜单的可用状态随系统剪贴板刷新。

### [#275](https://github.com/11ucas/Sonar/issues/275)

升级本地文件操作：重命名不再静默覆盖同名文件，跨卷移动自动复制校验后删除源，复制保真保留时间/权限/符号链接/Finder 标签与扩展属性，本地复制和移动改为异步任务并支持进度、暂停与取消，粘贴、外部拖入和拖拽移动统一使用冲突处理对话框。

### [#276](https://github.com/11ucas/Sonar/issues/276)

Windows 资源管理器集成：右键菜单、打开方式注册与任务栏 Jump List。

- 在资源管理器的文件夹、文件和目录空白处右键即可“在 Sonar 中打开”或“发送到 Sonar”，菜单带 Sonar 图标并随系统语言显示中英文名称；已运行的 Sonar 会直接在新标签中打开目标（支持多选、带空格/中文/UNC 路径）。
- 注册逐用户的 ProgID、OpenWithProgids、Applications\sonar.exe 与 App Paths 入口，使“打开方式”可以启动 Sonar；任务栏 Jump List 提供“新建窗口 / 打开 Sonar”常用任务并记录最近文件。
- 在「设置 → 传输」的系统集成卡片中可随时启用或关闭资源管理器右键菜单与跳转列表入口；安装器提供“资源管理器右键菜单”组件并保留应用内关闭偏好，卸载时自动清理相关注册表项。

### [#278](https://github.com/11ucas/Sonar/issues/278)

支持从系统默认打开方式、Finder、资源管理器或其他应用打开 Sonar 并路由到现有实例。

从系统“打开方式”、命令行或文件关联打开文件夹或文件时，会在已有窗口中新建标签并定位、预览目标，不再丢失路径参数或重复启动实例；设置页新增系统默认文件夹打开方式的查看与切换入口。

### [#277](https://github.com/11ucas/Sonar/issues/277)

新增网络位置与驱动器管理：macOS 支持连接 SMB/AFP/NFS/WebDAV 服务器并安全保存凭据，Windows 支持映射/断开网络驱动器与打开 UNC 路径；位置与驱动器条目会显示容量和剩余空间，Windows 可移动磁盘支持安全弹出。

### [#266](https://github.com/11ucas/Sonar/issues/266)

重构 Sonar Connect：官方中转切换到 connect.mysonar.app，重做设置页的开启与「连接 / 已配对」体验。

未开启时展示像素极客风开启页与二次确认；开启后自动生成持续有效的二维码和链接，可重新生成、关闭服务，并在「已配对」中按设备平台与配对时间管理连接。高级配置不再显示在界面中，Worker 变更会自动部署。远端应用现在也会显示宿主机的实际 App 图标，不再只有通用占位图标。

### [#271](https://github.com/11ucas/Sonar/issues/271)

新增 Sonar Sync：支持将本机文件夹单向同步到其他设备。

在「设置 → 同步」中可以创建文件夹同步配置，将本机文件夹单向同步到 Sonar 对端、SSH 或可写 S3 目标。支持实时监听与每日定时同步、glob/后缀/大小匹配与忽略规则、失败退避重试与 30 天同步记录，并在设置按钮、同步目录与文件列表上展示同步中或失败状态，文件元信息面板会显示各配置的最近同步结果。

### [#272](https://github.com/11ucas/Sonar/issues/272)

为 Windows 可执行文件补充图标与版本资源，并接入可开关的 SignPath 代码签名发布流程。

Windows 的 `sonar.exe`、`sonar-cli.exe` 现在带应用图标、DPI 感知清单和完整版本信息；Windows 打包脚本支持复用预构建二进制，避免签名产物被重新编译覆盖。正式版发布流水线在配置 SignPath 凭据后会自动先签二进制、再打安装包并签安装包，未配置时继续发布未签名产物。

### [#269](https://github.com/11ucas/Sonar/issues/269)

补充 SignPath 代码签名政策、隐私说明，并在下载安装说明中声明 Windows 版本通过 SignPath Foundation 签名。

### [#261](https://github.com/11ucas/Sonar/issues/261)

Windows 改为传统安装包流程，并去掉启动时的命令行窗口。

新增 `Sonar-<版本>-windows-<架构>-setup.exe` 安装向导：默认按用户安装、创建开始菜单和可选桌面快捷方式、检测 WebView2 Runtime，并在「设置 → 应用」注册卸载入口；仍保留便携版 `.zip`。Windows 的 `sonar.exe` 改为 GUI 子系统，双击启动不再弹出黑色命令行窗口，命令行功能由附带的 `sonar-cli.exe` 提供。

### [#264](https://github.com/11ucas/Sonar/issues/264)

空目录与筛选无结果时改为显示带图标、主文案和操作提示的兜底页。

- 空文件夹显示文件夹图标，并提示可拖入文件或右键新建
- 搜索或筛选无匹配时切换为搜索图标，并提示更换关键词或清除筛选
- 最近使用、暂存空间、Finder 标签与画廊空预览按场景展示对应图标和说明

### [#259](https://github.com/11ucas/Sonar/issues/259)

SSH 与对象存储支持添加文件夹到常用位置

SSH 和 S3 等对象存储主机的侧边栏常用位置现在可以像本机一样添加、移除、排序和恢复默认文件夹，支持目录右键、当前目录菜单及拖拽到「常用位置」标题。SSH 首次连接会异步探测远端系统实际存在的默认文件夹，S3 默认保留桶/前缀根目录且不发起探测。

### [#260](https://github.com/11ucas/Sonar/issues/260)

多栏预览时标签地址同步显示当前选中项所在目录。

在列表视图展开多栏浏览后，顶部标签的标题、悬停路径提示、展开后的面包屑地址以及路径编辑框都会跟随当前选中文件或文件夹所在的目录；逐列收起或关闭多栏时自动恢复到对应层级与根目录。浏览压缩包内容时保持显示压缩包所在目录。

### [#253](https://github.com/11ucas/Sonar/issues/253)

官网动态演示升级为 30fps 视频，播放更流畅并支持减弱动态效果。

中英文官网的首页与特性区动态演示由约 5–7fps 的 GIF 升级为 30fps 真实界面录屏视频（MP4 + 静态海报图）；自动静音循环播放，点击可放大播放，系统开启「减弱动态效果」时仅显示静态海报图。README 继续保留 GIF 展示以兼容 GitHub Markdown。

### [#255](https://github.com/11ucas/Sonar/issues/255)

新增画廊模式：上方预览文件内容，下方用大图标横向浏览，右侧查看文件元信息。

- 顶部分段控件在树形后增加画廊图标，支持可配置的 `Cmd/Ctrl+4`，并记住首选视图。
- 文件条不显示名称，支持方向键切换、横向滚动、多选和现有文件操作；右侧复用 Inspector，多选时显示数量与合计大小。
- 仅单个普通目录窗格可用；虚拟集合、Git Project 和分屏目录会回退到最近一次非画廊视图，退出画廊时恢复原预览栏状态。
- 画廊和网格的「更多」菜单新增共享排序子菜单，支持按名称、大小、修改时间和添加时间升降序排列。

### [#254](https://github.com/11ucas/Sonar/issues/254)

检查更新与安装包下载改走 Cloudflare R2 CDN（r2.mysonar.app），构建产物同步上传，CF 不可用时自动回退 GitHub。

### [#251](https://github.com/11ucas/Sonar/issues/251)

降低内存占用：收紧 SQLite 页缓存，自动计算文件夹大小默认关闭并增加开启确认，缩略图改用系统下采样与字节预算缓存。

自动计算文件夹大小现在默认关闭；在设置「通用」中开启前会提示会增加内存和电量消耗，确认后才会启用。图片缩略图在 macOS 上按目标尺寸直接下采样，并限制并行解码与缓存内存上限。

### [#247](https://github.com/11ucas/Sonar/issues/247)

优化官网安装区块：自动识别当前系统并提供最新版下载按钮，底部平铺最新版/稳定版及其他平台架构下载入口。

## v0.4.7

### [#244](https://github.com/11ucas/Sonar/issues/244)

同步官网内容到最新 README：按 8 大特色重写中英文页面并替换实拍素材，同时绑定自定义域名 mysonar.app。

- 清理过时的 v0.3.0、18–20 MB、仅 macOS/Linux、6 插件/轻量编辑等文案，补全 Windows 与 Android 共享端说明
- 官网改用 docs/readme/{zh,en} 新实拍动图/截图，并新增 custom domain CNAME（mysonar.app）

### [#240](https://github.com/11ucas/Sonar/issues/240)

优化 README 特色功能介绍：按 8 个亮点重写中英文特性区，并用真实实拍动图/截图替换旧合成快照。

- 新增 docs/readme/en 与 docs/readme/zh 两套深色主题实拍动图/截图，覆盖三端界面、全局搜索、多格式预览、远程设备与对象存储、Git Project 模式、暂存空间和 Finder 原生标签
- 补充基于 MyGo 的实测性能与内存数据：冷启动、空闲内存、20 万路径模糊搜索延迟与单文件体积

### [#241](https://github.com/11ucas/Sonar/issues/241)

多栏预览默认平分可用宽度，并保留当前列宽作为最小宽度。

展开多列时不再让每栏停留在最小宽度、右侧留下大片空白：各列默认平分文件区可用宽度，窗口或预览区宽度变化时自动重新平分；列数过多时保持 220px 最小宽度并横向滚动。拖拽分隔线可手动调宽，双击恢复默认平分。

### [#234](https://github.com/11ucas/Sonar/issues/234)

纯文档 PR 自动跳过构建、单测与 Alpha 打包流程。

- 在 `ci.yml` 增加前置 `changes` 路径检测：当 `feat/**` / `fix/**` 分支相对 `origin/main` 仅变更 `*.md`、`docs/**`、`.changesets/**`、`.agents/**`、`.cursor/**` 或 `LICENSE` 时，自动跳过多端构建、单测、轻量 E2E 与 Alpha 打包；
- `pr-gate` 在纯文档 PR 下允许跳过的构建/测试项并继续校验 `changeset-check`，`main` 与 `Release Gate` 仍固定全量执行。

### [#236](https://github.com/11ucas/Sonar/issues/236)

重写 README，默认英文并提供简体中文版，补充 MIT 许可证。

远程设备、对象存储、快捷键、macOS 签名构建和发布流程拆到 docs/ 下。

### [#238](https://github.com/11ucas/Sonar/issues/238)

精简文件与文件夹右键菜单，将打开位置与低频操作收进「打开到」「更多」子菜单。

- 文件和文件夹右键一级菜单只保留高频操作，目录空白处右键仍提供新建文件夹、新建文件和粘贴。
- 打开位置、预览与终端归入「打开到」，暂存区、Finder 标签、常用位置、复制完整路径与 iCloud 操作归入「更多」，压缩包解压归入「解压」。
- 列视图、对象存储与 Android 视图同步使用精简后的菜单结构。

### [#222](https://github.com/11ucas/Sonar/issues/222)

新增 Sonar Space 暂存空间：跨主机收集文件引用并按 5 分钟分组，支持批量复制、剪切、移动、发送、压缩和移出，macOS 刘海展示待处理提醒。

### [#230](https://github.com/11ucas/Sonar/issues/230)

降低本地多端验证成本：PR CI 复用三端轻量 E2E，取消每 PR 强制开 VMPal。

- `ci.yml` 在已有的 Linux / macOS / Windows 单测 Runner 中顺手执行 `tests/e2e` 核心套件，零额外排队且自动完成三端基础 E2E 回归；
- 更新 `AGENTS.md`、`docs/multi-platform-testing.md` 与 `packaging/changesets.sh`，日常 PR 免开 VMPal 且不再强制提交截图进 Git，仅涉及 OS 原生特性时按需下载 Alpha / Pre-version 成品包在 VMPal 验证。

### [#224](https://github.com/11ucas/Sonar/issues/224)

Alpha 测试版改为发布到 GitHub Pages 下载页，GitHub Releases 只保留正式版。

功能分支每次推送仍会构建并发布测试版，但现在可以在官网的「Alpha 构建」页面查看和下载 macOS、Linux 与 Android 包。应用「关于」页也会从该页面读取各功能分支的最新构建。测试版不再创建 Release 或 tag。

### [#223](https://github.com/11ucas/Sonar/issues/223)

左侧栏、顶部目录标签页和文件目录右键菜单支持在新窗口打开。

收藏、常用位置、磁盘卷、废纸篓、最近使用和 Finder 标签都可以在新窗口中打开；顶部目录标签页和文件区的单个文件夹或目录空白处也提供相同入口。新窗口只复制位置或视图，不会移动、关闭或改动原窗口的标签、分屏与预览。

### [#218](https://github.com/11ucas/Sonar/issues/218)

升级研发流程与 CI/CD 多端测试准出体系，并补齐 Windows 与 Android 正式版发版产物。

- 开发 PR 触发全量多端单元测试回归（Linux / macOS / Windows / Android / Connectivity / Website），全部通过后才自动构建并发布 Alpha 包；
- 新增跨平台核心 E2E 回归套件（`tests/e2e`）与多系统 E2E 工作流（`e2e.yml`），在每日发版阶段自动维护发版 Issue 与 `release/next` PR，完成全量单测 + 多系统核心 E2E + Pre-version 预发包全部通过后，于 18:00 自动合入并发布正式版；
- 新增 Windows 打包脚本，Alpha、Pre-version 与正式版均统一包含 macOS、Windows、Linux 与 Android 签名 APK。

## v0.4.6

### [#217](https://github.com/11ucas/Sonar/issues/217)

在 AGENTS.md 中约定对象存储测试与添加设备必须从 1Password 读取凭据。

阿里云 OSS、腾讯云 COS、火山引擎 TOS、七牛云 Kodo 的专用测试桶与设备信息保存在 1Password 的 `Sonar` 保险库中；后续测试不得把密钥写入仓库或文件。

### [#212](https://github.com/11ucas/Sonar/issues/212)

对象存储新增阿里云 OSS、腾讯云 COS、七牛云 Kodo 与火山引擎 TOS 原生接入预设。

- 在「添加设备」弹窗中将顶层入口更名为「对象存储」，并通过下拉菜单选择服务商（AWS S3、Cloudflare R2、阿里云 OSS、腾讯云 COS、七牛云 Kodo、火山引擎 TOS、自定义）。
- 四家国内云存储支持填写地域 ID 自动推导标准 S3 兼容端点（含阿里云 `oss-` 前缀自动归一化），并在「高级设置」中支持自定义内网/加速/CNAME 端点、路径式寻址与条件写入开关。
- 优化国内云存储认证表单与填写引导（隐藏 AWS Profile、适配厂商密钥术语与腾讯云 `-AppID` 桶名提示、按需勾选临时 STS 凭证）。
- 放宽非条件写入模式，支持在四家国内云存储与自定义端点上使用原名新建文件/空文件夹、上传与确认替换（通过预检防止误覆盖）。
- 设备选择器、设置设备列表与编辑弹窗按具体服务商展示徽章（`AWS S3` / `R2` / `OSS` / `COS` / `Kodo` / `TOS` / `S3`）。

### [#215](https://github.com/11ucas/Sonar/issues/215)

研发流程新增桌面多端改动的三系统验证与测试报告规范。

- 涉及 Windows、Ubuntu、macOS 中至少两个平台的改动，需要在 VMPal 虚拟机和本机 macOS 上完成验证，并提交逐条用例结果、截图和日志证据。
- 测试报告统一保存在 `docs/test-reports/issue-<编号>/`，PR 自动展示结论与链接，Issue 评论会附上包含用例结果和证据的完整报告。
- 开发环境没有 VMPal 或缺少所需虚拟机时可以跳过，但必须注明「未经过多系统测试」及原因。

### [#211](https://github.com/11ucas/Sonar/issues/211)

优化文件夹与压缩包预览：List 视图支持多栏展开预览，Open in New Preview Tab 展示纯元信息面板

- List 视图（含普通目录与 Recent / Finder Tags）单击文件夹或压缩包时，在主目录区展开 Finder 风格的多栏预览（支持无限层级横向滚动、每栏拖拽调宽、方向键导航、子栏完整右键菜单及压缩包右键解压与密码解压），点击内部具体文件后才展开最右侧的文件预览框。
- 文件夹与压缩包右键均支持「在新预览标签中打开」「向右分屏预览」及拖入预览区，统一以纯元信息面板展示（General、Finder Tags、Permissions，无顶部工具栏与底部悬浮按钮）。

### [#205](https://github.com/11ucas/Sonar/issues/205)

原生文件详情与目录预览改用底部悬浮玻璃按钮组，移除顶部工具栏以统一预览布局。

- 为 `.dmg` 等未匹配插件的文件详情及目录预览移除顶部 `viewPreviewUnifiedToolbar`，仅保留顶部预览标签栏。
- 底部居中悬浮原生 Liquid Glass 按钮组，提供「用默认应用打开」主按钮与「更多」菜单（在终端中打开、向右/向下分屏）。
- 完善底部留白与错误/占位状态下的悬浮组隐藏逻辑。

### [#204](https://github.com/11ucas/Sonar/issues/204)

文件右键菜单新增「压缩至」二级菜单，支持一键打包为常用压缩格式

- 在文件、文件夹及多选右键菜单中新增「压缩至」子菜单，支持 `ZIP (.zip)`、`TAR (.tar)`、`TAR.GZ (.tar.gz)`、`TAR.XZ (.tar.xz)` 与 `TAR.ZST (.tar.zst)` 格式
- 后台异步打包到目标条目所在目录，自动处理同名冲突（如 `name (1).zip`）并支持 `⌘Z` 撤销删除新建压缩包

### [#206](https://github.com/11ucas/Sonar/issues/206)

在位置不足下一排时自动调整 Grid 视图 item 水平间距以占满可用水平空间

当目录或最近使用 Grid 视图当前宽度无法再容纳下一列时，按可用宽度动态计算列间水平间距使整行均匀铺满，同时保留固定图标宽度、非满行左对齐以及面板展开/收起时的平滑无抖动动效。

### [#202](https://github.com/11ucas/Sonar/issues/202)

修复预览代码与表格时行号可被选中的问题，确保正常拖选和全选复制正文内容。

- 代码预览（`sonar.code`）改用 CSS `::before` 渲染行号，并补充 `-webkit-user-select: none`、`user-select: none` 与 `pointer-events: none`，避免 macOS WKWebView 下行号进入选区或影响从行号列起手拖选
- 同步修复表格（`sonar.table`）、Excel（`sonar.excel`）、JSON（`sonar.json`）、归档（`sonar.archive`）与媒体（`sonar.media`）预览中的 WebKit 禁止选中样式及行号列渲染方式

## v0.4.5

### [#196](https://github.com/11ucas/Sonar/issues/196)

将「最近使用」三个子面板切换移至右上角下拉胶囊按钮。

在最近使用视图中移除内容区顶部的分段栏，改为在右上角工具栏以图标加文案的可下拉胶囊按钮展示与切换「最近打开」「最近添加」「最近修改」。

### [#195](https://github.com/11ucas/Sonar/issues/195)

全局搜索框隐藏后自动清空内容并恢复到初始状态。

### [#194](https://github.com/11ucas/Sonar/issues/194)

移除侧边栏 Locations 下的主目录项，并在 Favorites 的 Home 旁以浅色科技蓝胶囊展示主目录名称

### [#192](https://github.com/11ucas/Sonar/issues/192)

新增「Git Project」展示模式，增强本地 Git 仓库的目录浏览与分支/工作树操作体验。

打开本地包含 `.git` 的项目根目录时，自动锁定为树形视图、开启预览面板并显示隐藏文件（离开后恢复原有状态）；右上角工具栏提供工作树切换/新建胶囊、按工作区状态着色的分支切换/创建/删除胶囊，以及新建文件、新建文件夹、搜索与更多操作按钮组。

### [#183](https://github.com/11ucas/Sonar/issues/183)

支持侧边栏 Favorites 与顶部标签栏拖拽调整顺序、弹簧占位动效，以及拖拽文件夹到顶部标签栏新建 Tab。

- 侧边栏本地 Favorites 支持上下拖拽重排，拖拽时被拖拽项抬起随指针移动，其余项通过弹簧动画平滑让出和占领位置，松手后平滑落位并保存顺序。
- 顶部标签栏支持同窗格内左右拖拽重排与实时占位动画，同时保留跨窗格拖放分栏与移动标签的能力。
- 文件目录中的文件夹可直接拖拽至顶部标签栏空白区域或标签条上打开为新 Tab。

### [#190](https://github.com/11ucas/Sonar/issues/190)

优化预览 Tab 胶囊圆角与悬停悬浮关闭按钮，默认隐藏关闭按钮以保留完整标题空间。

### [#186](https://github.com/11ucas/Sonar/issues/186)

修复 Grid 视图下点击预览展开时 item 抖动的问题

将 Grid 视图切换为基于当前帧精确可用宽度计算列数的固定宽度单元格布局，保留预览面板平滑推挤动效的同时，避免动画过程中所有 item 逐帧缩窄、滞后一帧压扁和突然弹宽的抖动。

## v0.4.4

### [#184](https://github.com/11ucas/Sonar/issues/184)

优化侧边栏背景对比度、分割线细节与内边距对齐，使侧边栏视觉过渡更自然。

### [#180](https://github.com/11ucas/Sonar/issues/180)

移除文件浏览器中的 Vim 导航模式及其菜单开关、配置项和快捷键速查条目。

### [#179](https://github.com/11ucas/Sonar/issues/179)

侧边栏「位置」分组新增 Windows 与 Linux 平台适配。

在 Windows 下展示本地磁盘、可移动磁盘、光驱、网络驱动器与 OneDrive，点击「回收站」将直接打开系统回收站窗口；在 Linux 下展示根目录、过滤后的用户挂载卷与 XDG 废纸篓目录。

### [#175](https://github.com/11ucas/Sonar/issues/175)

Finder 标签页面的搜索改为与普通文件夹一致的顶栏右上角点击向左展开样式。

- 移除 Finder 标签页面顶栏下方的独立长条搜索框。
- 在 Finder 标签页面顶栏右上角提供搜索按钮，支持点击或按 `Cmd+F` 原地向左弹簧展开搜索胶囊，实时过滤当前标签下的文件，并支持 `Esc`、关闭按钮及空词点击外部自动收起。

### [#172](https://github.com/11ucas/Sonar/issues/172)

左侧栏新增「位置」分类，整合 iCloud 云盘并支持 Mac 主机的光驱、磁盘、主目录与废纸篓。

- 左侧栏将原独立的「iCloud」分组整合至「位置」（`Locations`）分类中，未启用 iCloud 云盘时显示状态提示图标。
- 在 Mac 主机下于「位置」分类中展示主目录、内置与外接/映像磁盘、已挂载光驱及废纸篓。
- 支持外接磁盘与光驱的一键推出及右键菜单推出，推出后自动跳转离开该卷的标签页并刷新列表。
- 支持拖拽文件移入废纸篓、主目录与磁盘；支持清倒废纸篓确认弹窗与废纸篓内文件立即删除。

### [#171](https://github.com/11ucas/Sonar/issues/171)

图片预览统一使用纯 WebView 渲染，移除原生与 WebView 切换。

打开图片后直接由内置 `sonar.media` WebView 渲染并响应缩放、平移与旋转操作，不再在原生预览和 WebView 之间来回切换；列表与网格画廊缩略图以及「元信息」详情面板仍保持原生渲染。

### [#158](https://github.com/11ucas/Sonar/issues/158)

弹窗统一取消液态玻璃模糊背景，改用不透明面板样式，消除选择应用、Finder 标签等弹窗底部操作栏与主体透底割裂的问题。

### [#162](https://github.com/11ucas/Sonar/issues/162)

为所有预览组件底部预留悬浮按钮组安全间距，避免滚动到底部时内容被遮挡。

### [#161](https://github.com/11ucas/Sonar/issues/161)

最近使用页面的搜索改为与普通文件夹一致的顶栏右上角点击向左展开样式。

- 移除最近使用页面顶栏下方的独立长条搜索框。
- 在最近使用页面顶栏右上角提供搜索按钮，支持点击或按 `Cmd+F` 原地向左弹簧展开搜索胶囊，实时过滤最近使用文件与时间分组，并支持 `Esc`、关闭按钮及空词点击外部自动收起。

### [#165](https://github.com/11ucas/Sonar/issues/165)

修复 Sonar Connect 并发启动时的身份锁竞态与重复错误提示。

串行化 Sonar Connect 主机启停生命周期以避免内部并发加锁冲突；当已有其他 Sonar 进程占用同一身份锁时，设置页现在会显示清晰的中英文提示，并避免重复渲染同一段错误文本。

### [#167](https://github.com/11ucas/Sonar/issues/167)

修复右键菜单等玻璃弹层跨越 WebView 预览区时出现暗色断层的问题。

当右侧预览区正在显示 Markdown、代码等 WebView 内容时，右键菜单、下拉菜单、ToolTip 与 Quick-Jump 浮层会自动切换为稳定的半透明表面填充，避免跨原生文件区与 WebView 区域时出现暗色竖条断层与快捷键文字难以辨认的问题；无 WebView 可见时仍保留原有液态玻璃折射效果。

### [#157](https://github.com/11ucas/Sonar/issues/157)

更新客户端「关于」页 Slogan 为「更聪明、多端随行的 Finder」。

### [#151](https://github.com/11ucas/Sonar/issues/151)

预览面板宽度现可根据预览内容类型与当前可用空间自适应调节。

- **按内容分档自适应**：元信息视图、目录摘要及占位提示采用更紧凑的窄栏（28%，260–360px）；图片、音视频与压缩包采用中等宽度（40%，340–560px）；代码、文本、Markdown、PDF、CSV 与 Excel 采用更宽的阅读宽度（52%，460–820px），并始终为文件列表保留最小可用宽度。
- **实时联动与平滑过渡**：在同文件切换「预览 ↔ 元信息」、多窗格分栏预览或调整窗口与侧栏大小时自动联动；内容与模式切换带平滑过渡动画，窗口与分隔条拖拽保持实时跟手。
- **手动宽度锁定与重置**：手动拖拽或方向键调整分隔条后会保留当前标签页的手动宽度，双击分隔条即可恢复自适应。

### [#150](https://github.com/11ucas/Sonar/issues/150)

优化目录更多操作菜单文案并移除勾选图标。

- 将「关闭预览」调整为「关闭预览功能」，「隐藏隐藏文件」调整为「不显示隐藏文件」
- 移除菜单项的勾选图标与左侧留空列，并将「Vim」改为「开启 Vim / 关闭 Vim」动态文案

## v0.4.3

### [#148](https://github.com/11ucas/Sonar/issues/148)

目录顶栏右侧搜索按钮支持原地向左弹簧展开，并优化标签栏左右滚动箭头与边界防抖动。

- **右侧原地展开搜索胶囊**：点击右侧搜索图标（或按 `Cmd+F`）时，搜索按钮以右侧为锚点向左平滑弹簧展开（带 Apple 风格弹性过冲与速度连续打断），占据右侧视图切换与更多操作按钮所在区域，并淡隐其左侧按钮，不挤压或占用中间标签栏空间。
- **收拢下方目录搜索能力**：移除常规目录浏览下弹出的独立搜索栏，将实时过滤、预览同步、S3 续搜、快捷键聚焦、`Esc`/关闭按钮与空词点击外部自动收起整合进顶栏搜索胶囊，列表与网格保持通栏滚动于渐进模糊顶栏之后；并修复预览分割悬停竖线在通栏布局下的顶部对齐。
- **标签栏纯图标滚动箭头与零跳变滚动**：移除标签栏左右翻页按钮的液态玻璃背景、边框与阴影，仅保留轻盈的纯 `<` / `>` 图标；改为浮层叠加于水平滚动容器的真透明渐隐边缘蒙版之上，彻底消除滚动到最左端或最右端时标签栏宽度与 `+` 按钮位置的突变。

### [#144](https://github.com/11ucas/Sonar/issues/144)

优化目录功能栏标签页伸展/折叠弹簧动效与顶栏渐进模糊透明背景。

- **左右满区伸展与折叠回弹动画**：展开当前选中标签页时，胶囊从原位向左右两侧同步伸展至占满导航组与右侧控件之间的整段区域，展开末端带有柔和不碰边的弹性过冲；收起时（点击外部或切换标签页）平滑弹簧回弹回原标签位置与尺寸，中途反向操作保持速度连续；展开与收起期间锁定标签栏滚动并平滑淡隐底层标签，避免重叠或偏移。
- **macOS Finder 风格渐进模糊顶栏**：移除顶栏下方硬裁切留白，常规浏览下的网格、列表与树状视图内容可平滑滚动至顶栏后方，顶栏改为最大 `6` DIP 半径的渐进变量高斯模糊与轻透渐隐底色幕，在深浅主题下均呈现柔和通透的视觉层次。
- **无障碍与完整测试**：完整支持系统 `ReduceMotion` 与 `ReduceTransparency` 降级，并补充多标签溢出锁定滚动、弹簧轨迹与渐进模糊像素验证测试。

### [#146](https://github.com/11ucas/Sonar/issues/146)

hover 预览区分割锚点时显示两端渐变的拖拽提示线。

### [#133](https://github.com/11ucas/Sonar/issues/133)

重构全局搜索为三段式分类展示与 Liquid Glass 视觉。

- 全局搜索浮窗升级为 `720×560px` MyGo 真实折射 Liquid Glass 面板，支持背景模糊、动态镜面高光、半透明悬停/选中胶囊与 `Reduce Transparency` 无障碍降级。
- 全局搜索结果按「图片与视频（单行水平 Grid）」「应用（单行水平 Grid）」「文件与目录（纵向列表）」三类独立分桶召回与去重，无结果的分类自动隐藏；水平行支持渐隐边缘与悬停玻璃翻页微按钮。
- 新增跨平台本机已安装应用索引（macOS / Windows / Linux，支持本地化应用名匹配），并在 `/`、`?`、`@` 与 `Tab` 子目录模式下严格隔离作用域。
- 图片展示异步缩略图，macOS 视频支持原生 QuickLook 首帧缩略图异步提取与播放角标（其他平台平滑回退至视频图标卡片）。
- 支持直接二维键盘导航（`↑/↓` 跨分区与列表行，`←/→` 水平切换卡片），应用回车/单击直接启动，图片/视频回车/单击定位并自动打开预览，底部快捷键提示随选中分类动态切换，并补充完整路径 Tooltip 与轻量液态玻璃右键菜单。

### [#140](https://github.com/11ucas/Sonar/issues/140)

红绿灯、展开折叠侧栏和搜索按钮与右侧 feature 栏垂直居中对齐。

### [#141](https://github.com/11ucas/Sonar/issues/141)

修复新版图片预览点击顶部控件和触控板双指捏合缩放无效的问题

### [#135](https://github.com/11ucas/Sonar/issues/135)

视频预览新增前进后退、倍速、进度条与全屏控制。

音视频预览改为自研底部控制条：后退/前进 10 秒、可拖进度条（已缓冲进度与目标时间提示）、0.5x–2x 倍速菜单、音量与静音、元素全屏，并增加空格、方向键、F、M 与数字键 1–6 快捷键。音频同步支持倍速与跳步（无全屏按钮）；不可播文件会提示并可重试。本期不做转码、循环、画中画与播放进度记忆。

## v0.4.2

### [#131](https://github.com/11ucas/Sonar/issues/131)

桌面端核心控件升级为真实折射 Liquid Glass 与弹簧动效。

- 目录顶栏与功能栏的导航组、标签页胶囊、新建/溢出按钮、视图分段壳与操作组升级为 MyGo GPU 真实折射玻璃，支持悬停动态边缘高光与按压微胀；顶栏叠合渐进模糊与柔和滚动边缘。
- 视图分段器、通用分段控件、预览模式切换与预览底部悬浮组的选中指示器升级为带弹簧位移动效的透明折射玻璃透镜。
- 开关旋钮在按压与滑过轨道时微幅膨胀并呈现透明折射玻璃透镜质感。
- 预览悬浮操作组在原生内容上启用真实玻璃折射、在 WebView 上叠加顶部镜面高光，并统一半透明悬停与流动指示器交互；确认框与输入对话框按钮升级为圆角 Liquid Glass 胶囊按钮。
- 完整支持深色/浅色主题与 Reduce Transparency、High Contrast、Reduce Motion 无障碍降级。

### [#119](https://github.com/11ucas/Sonar/issues/119)

代码、Markdown、JSON、CSV、Excel、解压包与图片预览改为底部悬浮玻璃按钮组，图片新增顶部图标组，悬浮组颜色不再随预览内容变化。

顶部工具栏和数据展示类编辑能力已移除，改为在预览框底部水平居中、距底部 20px 放置悬浮玻璃按钮组，内容底部预留空间避免遮挡。数据类可在预览与元数据间切换，更多菜单可默认应用打开或在终端打开；解压包按钮为解压到、元信息、更多（默认应用打开）；图片按钮为预览、元信息、更多（默认应用打开），并在顶部居中、距顶部边界 20px 放置缩小、放大、旋转 90°、视图四个图标按钮，间隔 5px。图片默认使用原生预览，在元信息与预览之间切换不再进入 WebView，悬浮组改用固定填充色，颜色不会再随底下内容变深或变浅。

文件目录顶部的 feature 栏左右边距已与文件列表对齐在同一条线上，顶部边距与左右相同，底部边距缩小三分之一。

### [#127](https://github.com/11ucas/Sonar/issues/127)

设置按钮改为左对齐并去掉顶部分割线。

侧边栏底部的「设置」按钮现在与收藏等行一样左对齐，icon 和文案靠左排列，上方不再显示分割线。

### [#125](https://github.com/11ucas/Sonar/issues/125)

去掉主窗口底部状态栏。

窗口底部不再显示目录项数、选中项大小、VIM 状态、快捷键速查和快速跳转提示，文件区直接延伸到窗口底部。传输任务仍可在设置页的传输分类中查看和管理，快捷键速查仍可通过 `Cmd/Ctrl+/` 打开。

### [#123](https://github.com/11ucas/Sonar/issues/123)

快速跳转与添加设备弹窗改用不透明背景。

这两个弹窗不再透出底层内容，改用实色表面、边框与投影，与设置弹窗一致；其他弹窗的外观保持不变。

### [#121](https://github.com/11ucas/Sonar/issues/121)

应用内检查更新现在会走系统代理，不再直连超时失败。

如果系统开了网络代理（如科学上网工具），更新检查和下载会跟随系统代理访问 GitHub，拉取校验文件失败时也会自动重试一次再判定失败。

### [#112](https://github.com/11ucas/Sonar/issues/112)

目录顶栏合并为单行玻璃功能栏，预览面板改为等边距玻璃卡片。

前进/后退、标签、新建、视图切换、更多与搜索集中在同一行；除搜索外的原有操作收入“更多”菜单。选中标签单击会展开并显示面包屑，双击则直接编辑路径；展开时后续标签与新建按钮会被推开。前进/后退之间加入分隔线，功能栏四周使用统一内边距，背景自底向上由完全透明渐变为半透明；文件列表表头吸顶并与功能栏共用连续的透明玻璃背景。

右侧预览区整体改为一张玻璃材质圆角卡片，与目录背景之间不再显示分割竖线；拆分视图时在卡片内部用分割线划分，工具栏与标签栏使用半透明背景透出卡片材质。

## v0.4.1

### [#113](https://github.com/11ucas/Sonar/issues/113)

Grid 视图改为 Finder 式裸图标布局，并显示文件大小与本地文件夹项目数。

目录 Grid 和最近使用 Grid 不再用卡片包裹图标，名称最多两行；选中时使用蓝色文件名高亮，悬停只高亮图标区域。

### [#110](https://github.com/11ucas/Sonar/issues/110)

修复 macOS 目录授权按钮：点击后会请求系统目录权限，并在系统拒绝后提供设置页二次入口。

同时补齐桌面、文稿、下载、网络宗卷和可移除宗卷的权限用途说明，避免 macOS 静默拒绝。

### [#104](https://github.com/11ucas/Sonar/issues/104)

弹出层与顶栏控件统一为半透明玻璃外观，交互底色保持半透明。

弹出菜单与下拉使用更透明的液态玻璃材质，悬停与选中底色不再遮挡玻璃，并统一四周发丝边。目录顶栏的 Tab、视图分段、Vim、预览、新建与滚动按钮也统一为圆角半透明玻璃控件。

### [#103](https://github.com/11ucas/Sonar/issues/103)

文件列表标签改为文件名内联展示，并为本地文件夹显示后台计算的大小

- 列表、树形、分类与最近使用视图取消独立标签列，Finder 标签紧贴文件名显示
- 普通列表、树形与分类视图移除修改时间列，Recent 仍保留其事件时间列
- 本地文件夹在后台计算递归大小，并同步用于列表、状态栏、预览、Inspector 与按大小排序
- 新增「自动计算文件夹大小」设置，默认开启；过大、受限或远程目录继续显示 --

### [#105](https://github.com/11ucas/Sonar/issues/105)

文件列表时间改为今天/昨天/绝对日期，并适配完整时间列宽。

主文件列表和最近使用视图统一按本地日历日显示时间；最近使用分组标题改为「刚刚 / 24 小时内 / 7 天内」。

## v0.4.0

### [#91](https://github.com/11ucas/Sonar/issues/91)

打开无访问权限目录时展示友好的目录授权提示，并从系统设置授予对应文件夹权限；授权后自动打开，同时收起兜底页上的无关操作按钮。文件夹列表会标记需授权的目录，预览标题旁可直接授权。

### [#99](https://github.com/11ucas/Sonar/issues/99)

新增默认打开应用配置，并为 Git 仓库与文件右键菜单新增快捷打开与「打开方式」支持

- 在设置「默认应用」中支持配置 Git 仓库快捷打开编辑器（默认 VSCode，可选 Zed 或关闭）
- 支持为图片、Word、PPT、Excel、代码文件、音频、视频、网页分别指定默认应用或跟随系统，并提供已安装应用搜索弹窗
- 本地 Git 项目根目录面包屑栏右侧新增对应编辑器快捷打开按钮，默认应用失效时自动回退系统默认并提示
- 文件右键菜单去掉「在新标签页中打开」与「在终端中打开」，在「打开」下方新增「打开方式」二级菜单（系统推荐应用、App Store、其他），并将文件与文件夹右键菜单中的「Finder 标签…」统一改为「设置 Finder 标签」

### [#97](https://github.com/11ucas/Sonar/issues/97)

单击文件或文件夹时延迟 200 毫秒自动展开预览，避免与双击进入文件夹或打开文件冲突。

在预览面板收起且开启自动预览时，鼠标单击条目会立即更新选中高亮，但会等待 200 毫秒后再展开预览区；若在窗口期内双击打开、点击空白处、多选、右键菜单、拖拽或切换目录/标签页/分屏，则会立即取消展开。预览区已展开时单击仍即时切换预览内容，键盘上下键与空格/预览按钮也保持即时响应。

### [#87](https://github.com/11ucas/Sonar/issues/87)

修复进入文件目录后点击文件夹未自动展开预览的问题。

从左侧栏入口或左侧分屏 Tab 进入目录后，在开启自动预览时单击文件或文件夹（含列表、网格与树形视图）均会自动展开预览区，重新开启自动预览时也会立即预览当前已选中的文件或文件夹。

### [#94](https://github.com/11ucas/Sonar/issues/94)

窗口默认大小调整为 1080×760。

### [#92](https://github.com/11ucas/Sonar/issues/92)

最近使用视图改为只读，避免误移动、重命名或删除文件。

### [#88](https://github.com/11ucas/Sonar/issues/88)

将桌面端默认窗口大小调整为 920×650。

### [#82](https://github.com/11ucas/Sonar/issues/82)

移除桌面端设置页各分类标题下方的副标题说明。

精简桌面端设置弹窗（通用、外观、设备、传输、Sonar Connect、快捷键、关于）的头部排版，仅保留分类主标题与右侧关闭按钮并垂直居中对齐，同时清理不再使用的中英文分类副标题文案。

### [#80](https://github.com/11ucas/Sonar/issues/80)

新增抽象菱面灵狐品牌 Logo（ICON + SONAR），同步落地官网、README 与桌面端关于页。

以新版小狐狸 App Icon 为灵感提炼出抽象菱面灵狐与青绿/蔚蓝多源色翼标志，搭配全大写几何字标 SONAR。在 packaging/ 新增浅色与深色双主题纯矢量 SVG 源文件、确定性高清 PNG 导出脚本（render-logo.go）及 1380×336 透明 PNG；同步升级官网顶部导航栏与页脚为深浅主题自适应横版品牌 Logo，在 README 顶部加入深浅自适应 Logo 展示，并在桌面端关于页保留 60×60 彩色 App Icon 的同时升级品牌标识展示。

### [#79](https://github.com/11ucas/Sonar/issues/79)

在常用位置新增「最近使用」视图，按最近打开、最近添加和最近修改分时间段展示一周内文件

- 在侧边栏「常用位置」主目录上方新增固定入口「最近使用」（仅本机），软件启动仍默认定位到主目录。
- 目录面板搜索栏下方提供「最近打开（默认）」「最近添加」「最近修改」三个子标签页，并按「刚刚（5 分钟内）」「今天（24 小时内）」「本周（7×24 小时内）」分区展示，超出一周的文件不展示。
- 列表视图与网格视图均支持按时间分区展示，融合系统最近文件数据与 Sonar 本地主动打开记录，并支持实时过滤、前进/后退历史、窗口回焦自动刷新与手动刷新。

### [#85](https://github.com/11ucas/Sonar/issues/85)

文件目录右上角新增展示隐藏文件/文件夹按钮，并支持在通用设置中配置默认展示。

在文件目录面包屑栏右侧新增专属隐藏文件切换按钮，与快捷键（Cmd/Ctrl+Shift+.）一致按标签页独立切换且不改写全局默认设置；开启后隐藏文件与文件夹在列表、网格、树形视图中弱化显示。同时在「设置 → 通用」中新增「默认展示隐藏文件」开关，修改后跨窗口同步至未手动切换过的已打开标签页，并补齐 Android 共享目录的点文件隐藏判定。

### [#77](https://github.com/11ucas/Sonar/issues/77)

修复顶部栏非 Tab 区域无法拖拽移动窗口的问题。

现在可在顶部 Tab 栏右侧空白区、Tab 上下留白与间距以及侧边栏顶部非按钮区正常拖拽移动或双击缩放窗口，Tab 点击切换与拖拽排序/分屏不受影响。

### [#72](https://github.com/11ucas/Sonar/issues/72)

文件浏览的骨架屏延迟 120 毫秒显示，减少快速加载时的闪屏。

切换目录或筛选条件时会清除上一批结果，加载结束后立即显示新内容。展开目录树或加载更多时，现有文件列表会保留。

### [#74](https://github.com/11ucas/Sonar/issues/74)

Alpha 版本列表改用静态索引，GitHub API 限流时也能正常切换。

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
