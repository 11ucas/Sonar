# mainwin 拆分前行为基线与接缝清单（#399 / V1-03）

> 状态：基线已建立，作为 V1-04（#400）与 V1-05（#401）的设计输入。
> 快照：分支 `feat/mainwin-baseline-2026-12-25`，基线提交 `baded40a`（2026-12-25）。
> 范围：仅建立测试与文档，不改变用户可见行为。`internal/ui/mainwin` 当前约 55,000 行生产代码 + 34,000 行测试（含本次新增基线）。

## 1. 本次新增的自动化基线

所有新增测试都只依赖纯逻辑/内存引擎/可注入测试 hook，不启动真实 GUI 或外部系统服务，可在 `CGO_ENABLED=0 go test` 稳定运行。

| 文件 | 覆盖域 | 关键断言 |
|---|---|---|
| `internal/ui/mainwin/menu_baseline_test.go` | App 菜单状态与勾选态 | `MenuState.Key()` 黄金串与全字段敏感性（反射保证新增字段不遗漏）；空 `App` 安全；选择/多选/目录、Trash、Space、Gallery、Git Project 下的勾选与能力位；`notifyMenuStateIfChanged` 去重；分类页排序命令无操作；Git Project 禁止预览切换；图片编辑器模式拦截菜单动作 |
| `cmd/sonar/app_menu_baseline_test.go` + `cmd/sonar/testdata/mainwin-menu-en.golden` | 原生 macOS 菜单结构 | 固定 EN 菜单树的标签/角色/类型/勾选/禁用完整快照；侧栏/预览动态标签、Gallery 禁用预览、Git Project 禁用视图与预览、无选择禁用打开、Space 标签随状态切换 |
| `internal/osmenu/osmenu_test.go` | OS 原生菜单集成 | Nautilus/Dolphin 路径、shell 引号转义、文件存在判定；`CurrentStatus` 的平台契约（darwin/linux/windows/unsupported）；非 Windows 下 `EnsureInstalled` 无副作用 |
| `internal/ui/mainwin/settings_baseline_test.go` | 设置页分类与子页导航 | 10 个分类 ID 唯一、`normalizeSettingsTab` 合法集合与回退；EN/中文 10 类导航可见并可逐页点击切换标题；打开设置页重置 sync history/语言下拉/sync 选择器；Connect/AppResources 子页重置；Devices/Transfers 初始化；关闭设置页统一清理 app picker、Sync 编辑与文件夹选择器、快捷键录入捕获回调 |
| `internal/ui/mainwin/shortcuts_baseline_test.go` | 快捷键分发 | Plain Space 与 primary+P 切换预览；primary+B 切换侧栏；确认队列打开时拦截所有快捷键；快捷键录入期间挂起分发并触发 `SetShortcutCaptureHandler(true/false)`；设置页打开时拦截工作区快捷键、Escape 关闭；Sync 历史子页第一下 Escape 只退回 Sync 页、第二下关闭设置；快捷键面板拦截工作区快捷键并可由 primary+/ 关闭 |
| `internal/ui/mainwin/sort_filter_baseline_test.go` | 排序/过滤/搜索状态 | Name/Size/Modified/Added 八组升降序黄金顺序（含目录恒置顶、大小写不敏感、同名 tie-break、Added 零值末尾、Added desc 同名仍升序）；隐藏文件、查询覆盖隐藏过滤、NativeTag 过滤、选择索引收缩与空结果清理；`toggleSortForTab` 首次切换默认方向；分类 `folderSortForTab`/`folderSort(true)` 将 Added 归一为 Name；视图模式配置往返与 Gallery 回退；内联搜索谓词与 `resetDirectorySearch` |
| `internal/ui/mainwin/tab_split_baseline_test.go` | Tab/分屏状态迁移 | `DirSplitNode` 插入/折叠/查找/邻接/水平比例与 allTabs 顺序；真实工作区 `splitDirTab` 克隆身份、独立 PreviewRoot、4 窗格上限与本地化提示；新建 Tab、切换、重排（含越界夹取）、跨窗格移动、空源窗格折叠、关闭最后一个 Tab 无效；Preview/Dir 四向与中心落点几何、`dropZoneToSplit` 映射及边界夹取 |
| `internal/ui/mainwin/preview_baseline_test.go` | 预览路由与未保存确认 | Dev Mode 默认可编辑插件集合；`needsWebView` 全部条件；标题/栅格图/媒体/归档判定；`previewTabIsMetadataOnly`；`previewTabWidthTier` 全路由矩阵（Changes、目录错误/权限、Pinned、云文件、不兼容、目录/归档、Inspector、NativeText、CLI、各 WebView 插件、未知插件、Native）；`replaceURLQueryParam` 增改查参数黄金表；`PreviewPane` 查找与索引夹取；多脏预览关闭确认取消/确认文案与单/多标签消息；`applyPreviewSaved` 只清匹配 host/path；运行时状态把自动编辑且变脏的临时标签固定，并因阻塞原因退出编辑模式；未知 token 忽略 |

### 既有测试基础（不得在拆分中删除）

现有 `internal/ui/mainwin` 已有大量特征/E2E 风格回归，本基线补充的是纯模型/黄金与分发优先级路径，不替代既有测试：`app_test.go`（headless 交互、设置页、语言/主题、quick jump）、`dir_split_test.go`/`dir_tab_motion_test.go`、`preview_split_test.go`/`preview_edit_test.go`/`preview_width_test.go`/`preview_toolbar_test.go`、`shortcuts_test.go`、`settings_*_test.go`、`tab_move_test.go`、`tree_test.go`、`hidden_files_test.go`、`gallery_test.go` 等。拆分 PR 必须保持全部测试通过，不能靠删测试或放宽 golden 通过。

## 2. 剩余巨型文件清单（生产代码，按行数降序，>=500 行）

| 行数 | 文件 | 主职责/状态 | 优先归属 |
|---:|---|---|---|
| 5801 | `app.go` | `App`/`Tab` 核心状态、生命周期、主题语言、导航/加载、行点击/选择、剪贴板/废纸篓/压缩、`View` 总壳、`handleShortcuts` | 拆分后期：`app_state.go`、`app_lifecycle.go`、`app_navigation.go`、`app_fileops_actions.go`、`app_shortcuts.go`、`app_view_shell.go`（需先独立模型） |
| 2156 | `preview_state.go` | 预览树模型、WebView 生命周期、脏状态/保存/确认、预览同步、宽度层级入口 | #401：`preview_model.go`、`preview_layout.go`、`preview_edit.go`、`preview_webview.go`、`preview_sync.go` |
| 2122 | `views.go` | 主文件区 List/Grid/Tree 视图与行/头部渲染、右键入口 | #401 后段：按列表/网格/树/行菜单拆视图文件 |
| 1531 | `image_editor.go` | 图片编辑器窗口 UI/状态/导出/冲突弹窗 | 独立 `image_editor_*` 拆分（非 #400/#401 最优先） |
| 1412 | `multicolumn.go` | 多列预览状态与交互模型 | #401：`multicolumn_state.go` / `multicolumn_ops.go`（与视图分离） |
| 1374 | `dir_split_state.go` | `DirPane`/`DirSplitNode` 模型、目录 Tab 拆分/移动/关闭、拖拽状态、落点几何 | #401：`dir_tree_model.go`、`dir_workspace_ops.go`、`dir_drop_ops.go`、`dir_tab_drag.go` |
| 1366 | `remote_views.go` | Add/Edit Remote Host 表单、SSH/S3 字段、连接/删除主机 | #400：`remote_host_state.go`、`remote_host_form.go`、`remote_host_s3_form.go` |
| 1322 | `quick_jump.go` | 全局快搜浮窗视图/键盘/高亮/上下文菜单 | #401 后段：`quick_jump_view.go` / `quick_jump_actions.go` |
| 1289 | `tree.go` | Tree 模式模型、排序 `sortEntries`、隐藏文件状态、树重建与视图 | #401：`file_sort.go`、`tree_model.go`、`tree_views.go` |
| 1282 | `dir_split_views.go` | 目录分屏/Tab 条视图、拖拽、上下文菜单 | #401：`dir_tab_bar_views.go`、`dir_tab_menu.go`、`dir_drop_overlay.go` |
| 1240 | `favorites.go` | 侧栏收藏模型/持久化/远程探测 + 拖拽/视图 | #401：`favorites_model.go`、`favorites_remote.go`、`favorites_views.go`、`favorites_drag.go` |
| 1200 | `preview_toolbar_views.go` | 预览工具栏/更多菜单/搜索/媒体控制渲染 | #401：按 toolbar 主栏、overflow 菜单、搜索拆视图文件 |
| 1127 | `preview_views.go` | 预览窗格/Tab 条/列表/网格/上下文菜单视图 | #401：`preview_pane_views.go`、`preview_tab_menu.go` |
| 1113 | `icloud.go` | iCloud Drive 状态、启用/下载/删除/占位符守卫 | 独立 `icloud_*`，避免与预览/分屏混拆 |
| 1110 | `appresources.go` | 微信资源发现/索引/视图/菜单 | 独立 `appresources_*` |
| 1002 | `dev_mode.go` | Git Project 模式状态/刷新/侧栏/变更卡片/Diff | #401：`dev_mode_state.go`、`dev_mode_refresh.go`、`dev_mode_views.go` |
| 979 | `locations.go` | 侧栏位置、废纸篓/卷/清空、平台位置 | #401：`locations_model.go`、`locations_trash.go`、`locations_views.go` |
| 947 | `settings_modal.go` | 设置壳/分类导航、General/Appearance/About、版本与更新辅助 | #400：`settings_state.go`、`settings_shell_views.go`、`settings_general_page.go`、`settings_about_page.go` |
| 940 | `appnames.go` | App/desktop 名称解析与缓存、筛选匹配 | 独立模型文件，已有测试 |
| 880 | `dir_header_glass.go` | 顶部路径/功能栏/更多菜单/玻璃头部 | #400 或 #401：`dir_header_views.go` / `feature_menu.go` |
| 873 | `space.go` | Space 模型/操作/过滤分组/状态 | 独立 `space_*` |
| 873 | `native_tags.go` | 原生标签侧栏/集合页/选择器状态与视图 | 独立 `native_tags_*` |
| 864 | `sync_edit_ui.go` | Sync 创建/编辑弹窗、规则编辑器、文件夹选择器 | #400 对话框侧：`sync_edit_modal.go`、`sync_rule_editor.go`、`sync_folder_picker.go` |
| 861 | `dialogs.go` | 重命名/新建对话框、冲突、上下文菜单与子菜单 | #400：`file_action_dialog.go`、`context_menus.go`、`rename_conflict.go` |
| 847 | `transfers_ui.go` | 传输冲突/队列/设置页 Transfer 页/OS 菜单卡片 | #401：`transfers_conflict.go`、`transfers_settings_page.go`、`os_menu_status.go` |
| 827 | `dir_permissions.go` | 目录权限分类/提示/授权流程与弹窗 | 独立 |
| 822 | `trash_ui.go` | Trash 视图生命周期/恢复/永久删除/菜单 | 独立 |
| 779 | `tab_move.go` | 拖拽移动计划/冲突队列 + marquee 选择 + 移动冲突弹窗 | #401：`tab_move_plan.go`、`move_conflict*.go`、`marquee_select.go` |
| 779 | `recent.go` | Recent 视图模型/分组/过滤/历史/视图 | 独立 |
| 742 | `locations_network.go` | 网络位置、连接服务器/映射驱动器/UNC 弹窗 | 独立网络位置模块 |
| 735 | `multicolumn_views.go` | 多列预览视图与菜单 | #401 |
| 688 | `motion.go` | 通用动画/弹窗/开关/可折叠分栏组件 | 公共 UI 组件，保持独立 |
| 678 | `s3_views.go` | S3 浏览器视图/菜单/分页 | 独立 |
| 659 | `git_project.go` | Dev Git 项目检查/操作/PR 刷新 | 独立 |
| 657 | `remote_dir_picker.go` | 远程目录选择器模型与视图 | #401 或传输模块 |
| 631 | `sync_ui.go` | Sync 设置页/状态/历史/Inspector | #400 设置页：`settings_sync_page.go`、`sync_history.go`、`sync_badges.go` |
| 583 | `app_menu_actions.go` | `MenuState` 模型与 `SetOnMenuStateChanged`、所有 App 菜单动作 | #400：`menu_state.go` + `menu_actions.go` |
| 563 | `settings_connect_view.go` | Settings Connect 视图 | #400 |
| 544 | `gallery_views.go` | Gallery 视图/滚动 | #401 |
| 532 | `gallery.go` | Gallery 模式模型、排序/预加载/选择 | #401：`gallery_state.go` |
| 500 | `thumbcache.go` | 缩略图缓存/解码 | 独立 |

另：原生 macOS 菜单模板与动作回调在 `cmd/sonar/app_menu.go`（跨包边界，不在 `internal/ui/mainwin`）；`internal/osmenu` 已独立并具备测试，拆分时不要把 OS 菜单安装逻辑再吸回 mainwin。

## 3. 状态归属与接缝

| 域 | 状态/类型 | 当前拥有者 | 主要读取/修改者 | 建议接缝 |
|---|---|---|---|---|
| 窗口壳与偏好 | `App.eng/win/themeMode/palette/uiTheme/tr`、`showSidebar/showPreview/preferredViewMode/lastNonGalleryViewMode`、各种 `Set*`/windowing 回调 | `app.go` | `app.go`、`motion.go`、`settings_modal.go` | 保留 `App` 字段；先拆方法与视图壳，后评估 `shell` 子模型 |
| 设置页 | `settingsOpen/settingsTab/settingsAppResourceTab/settingsLangOpen/settingsDefaultAppOpen/settingsDevices*`、`connectTab/connectStatus/connectPeers*`、Sync 子页与历史 | `app.go` 字段；`settings_modal.go`、`settings_*.go`、`sync_ui.go`、`sync_edit_ui.go` | 菜单动作、快捷键、Connect、Devices、Sync、AppResources | `settings_state.go` 负责打开/关闭/归一化与重置；`settings_shell_views.go` 负责分类与页面宿主；各页保持单文件 |
| 菜单与勾选态 | `MenuState`、`onMenuStateChanged/lastMenuStateKey`；`cmd/sonar` 的 `macMenuActions`、`macMenuKey` | `app_menu_actions.go`；`cmd/sonar/app_menu.go` | 平台菜单刷新、菜单动作、`transfers_ui.go` 的 osmenu 状态卡 | `menu_state.go`（纯快照/Key/通知）；`menu_actions.go`（命令）。Native 模板只消费 `MenuState`，不要反向依赖 GUI |
| 动作对话框/确认 | `dialogOpen/Kind/Target/Dir/Entry/Input/Err`、`confirmQueue` | `dialogs.go`、`confirm_queue.go` | 文件操作、快捷键、各弹窗 | `file_action_dialog.go` + `rename_conflict.go`；`confirm_queue.go` 是全局顺序队列，保持独立 |
| 快捷键 | `keymap`、`shortcutFilter/Recording*/Err*`、`onShortcutCapture/onGlobalShortcutChange` | `app.go` 字段；`shortcuts_runtime.go`、`shortcuts_settings.go`、`shortcuts_modal.go`、`app.go` 的 `handleShortcuts` | 所有视图/设置页 | `shortcuts_dispatch.go` 抽出 `handleShortcuts` 及其优先级；`shortcuts_runtime.go` 只管配置/绑定；配置模型已在 `internal/shortcut` |
| 工作区 Tab/分屏 | `Tab`、`dirRoot/activeDirPaneID/nextDirID`、`DirPane`、`DirSplitNode`、`dirTabDragState`、`marquee` | `app.go` 的 `Tab`/`App` 字段；`dir_split_state.go`、`tab_move.go` | 顶栏、拖拽、打开/关闭、预览宿主 | `dir_tree_model.go`（纯树/窗格）与 `dir_workspace_ops.go`（命令）先分；`Tab` 字段保持原位避免破坏同包测试 |
| 预览 | `Tab.PreviewRoot/ActivePreviewPaneID/PreviewWidth*`、`PreviewTab`、`PreviewPane`、`PreviewSplitNode` | `preview_state.go`、`preview_width.go`、`preview_views.go`、`preview_toolbar_views.go` | 分屏、拖拽、Dev Mode、Gallery、MultiColumn、同步重命名/移除 | 先拆纯树/落点/宽度模型，再拆编辑脏确认，再拆 WebView 生命周期，最后拆视图/工具栏 |
| 排序/过滤/搜索 | `Tab.SortField/SortDesc/FilterText/SearchOpen/ShowHidden*/Entries/Filtered/SelectedIdx/AnchorIdx/SelectedSet` | `app.go` `applyFilterAndSort/toggleSortForTab`、`tree.go` `sortEntries/rebuildTreeRows`、`directory_search.go`、`file_list_columns.go` | 列表/网格/树/Gallery/Recent/Space/AppResources 等各自额外过滤 | 抽出 `file_sort_filter.go`（排序/目录过滤/列宽模型）；虚拟视图过滤器保持各自独立，但共用 metadata/排序入口 |
| 传输/远程选择 | `transferScopeAll/Filter/Expanded/SeenCompleted/Conflict*`、`remotePicker*`、`moveConflict*` | `transfers_ui.go`、`remote_dir_picker.go`、`drag_transfer.go`、`tab_move.go` | Settings Transfers、拖拽、文件操作 | 冲突/队列与视图分离；OS 菜单状态卡独立 |
| Sync | `settingsSyncHistory*`、`syncEdit*`、`syncDraft*`、`syncRulePicker/syncSelectOpen/syncFolderPicker*` | `sync_ui.go`、`sync_edit_ui.go`、`app.go` 字段 | Settings Sync、Inspector、文件行徽标 | Sync 设置页状态可继续归 Settings；编辑弹窗归对话框 |
| 远程主机/S3/Connect | `addHost*`、`s3*`、`pairing*`、`settingsDevices*`、`connect*` | `remote_views.go`、`settings_connect.go`、`settings_devices.go`、`settings_default_apps.go` | Settings、连接状态、文件行 | `remote_host_state.go` 管表单状态机；S3 表单/导入独立；Connect 视图独立 |
| 其他独立域 | Favorites、Dev Mode、Locations、iCloud、AppResources、Native Tags、Space、Trash、Permissions、Gallery、MultiColumn、Quick Jump、Image Editor | 各自同名单文件/视图文件 | 主工作区与侧栏 | 按域拆 `*_model.go` / `*_ops.go` / `*_views.go`，避免一次性搬 App 字段 |

### 已在外部包/文件形成的稳定接缝

- `internal/osmenu`：OS 原生菜单安装/状态，已有平台测试。
- `internal/shortcut`：动作表、Keymap、冲突/保留键解析；mainwin 只消费。
- `internal/preview`：预览路由/编辑器桥；mainwin 的 `PreviewTab.Plan` 是 UI 侧状态。
- `internal/space`、`internal/sync`、`internal/fileops`、`internal/appresources`、`internal/locations`、`internal/recent`、`internal/store`：领域逻辑已在外层，mainwin 仅保留页面/转换逻辑。
- mainwin 内已经拆出的独立文件（不要回并）：`app_menu_actions.go`、`confirm_queue.go`、`shortcuts_runtime.go`/`shortcuts_settings.go`/`shortcuts_modal.go`、`preview_width.go`、`motion.go`、`file_list_columns.go`、`dir_tab_motion.go`、`window_target.go`、各平台后缀文件等。

## 4. 建议拆分顺序

原则：**先纯模型/状态机与测试可达接缝，后视图；先同包机械搬迁，后考虑跨包/子结构；每个 PR 只搬一个域，保持导出 API、字段名、文案、快捷键、布局像素不变。**

### V1-04（#400）设置页 / 对话框 / 菜单

1. **settings 状态与壳**（最低风险，直接依赖新增设置导航基线）
   - `settings_modal.go` 拆出：`settings_state.go`（分类常量、`normalizeSettingsTab`、`OpenSettingsModal/CloseSettingsModal/onSettingsModalClosed`、`LocalPathIndexEnabled`/Set、版本/更新格式化等纯工具）；`settings_shell_views.go`（侧栏分类列表、标题栏、页面宿主与切换动画）；`settings_general_page.go`、`settings_about_page.go`、`settings_appearance_page.go`。
   - `sync_ui.go` 的 Settings 页面部分拆 `settings_sync_page.go` / `sync_history.go`；`sync_edit_ui.go` 的创建/编辑弹窗保留给对话框批次。
   - 保持 `settings_*_test.go` 全部通过；设置分类增删必须同步更新 `settings_baseline_test.go` 的分类表与 EN/中文导航断言。
2. **对话框与菜单动作状态**
   - `dialogs.go` 拆：`file_action_dialog.go`（重命名/新建文件夹/新建文件、提交、重命名成功与冲突）、`context_menus.go`（entry/folder/favorite 子菜单构建）、`rename_conflict.go`（如冲突逻辑继续增长）。
   - `remote_views.go` 拆：`remote_host_state.go`（open/edit/reset/close/submit/complete/remove）与 `remote_host_form.go` / `remote_host_s3_form.go`（字段与控件渲染）；表单字段 helper 可留在表单文件，避免测试直接依赖渲染细节。
   - `app_menu_actions.go` 拆：`menu_state.go`（`MenuState`、`Key`、监听去重、`MenuState()`）与 `menu_actions.go`（导出的 App 菜单命令）。`cmd/sonar/app_menu.go` 的模板/回调不改。
   - 验证：`menu_baseline_test.go`、`cmd/sonar/app_menu_baseline_test.go`、`settings_baseline_test.go`、`app_menu_actions_test.go`、`settings_*_test.go` 全绿；golden 不得无故变化（有意改菜单时用 `UPDATE_MAINWIN_MENU_GOLDEN=1` 并单独审阅 diff）。
3. **菜单/设置周边视图**
   - 视时间拆 `dir_header_glass.go`（feature bar / more menu / 玻璃头部）与 `transfers_ui.go` 的 OS Menu 状态卡；不要顺带改布局/动效。

### V1-05（#401）标签页 / 分屏 / 预览 / 传输

1. **预览模型与状态机**（先纯模型，风险最低）
   - `preview_state.go` 拆：`preview_model.go`（类型、`PreviewTab`/`PreviewPane`/`PreviewSplitNode` 纯查询与标题/媒体判定）、`preview_layout.go`（落点、插入/折叠、拆分/移动/关闭）、`preview_edit.go`（编辑模式、脏状态、保存、确认丢弃、重命名/移入废纸篓同步）、`preview_webview.go`（会话、创建/销毁、LRU 淘汰、加载计时、主题/语言刷新）、`preview_sync.go`（`syncPreview*` 与目录预览同步）。
   - `preview_width.go` 保持模型文件；宽度测试与 preview baseline 必须全过。
2. **目录 Tab / 分屏模型**
   - `dir_split_state.go` 拆：`dir_tree_model.go`（`DirPane`/`DirSplitNode` 纯方法、无 App 依赖）、`dir_workspace_ops.go`（ensure/new/clone/switch/close/reorder/move/split）、`dir_drop_ops.go`（payload 过滤、目标解析、drop zone 几何）、`dir_tab_drag.go`（`dirTabDragState` 与帧动画辅助）；`dir_tab_motion.go` 保持动画邻接。
   - `tab_move.go` 拆：`tab_move_plan.go`（dedupe/filter/moveToTabTargets/uniqueTarget）、`move_conflict.go`（移动冲突状态机与弹窗）、`marquee_select.go`（marquee 状态与更新）。
   - 验证：`dir_split_test.go`、`dir_tab_motion_test.go`、`tab_move_test.go`、`tab_split_baseline_test.go`、`preview_baseline_test.go`。
3. **预览/分栏视图与周边域**
   - `preview_views.go`、`preview_toolbar_views.go`、`multicolumn.go`/`multicolumn_views.go`、`gallery.go`/`gallery_views.go` 按纯状态/主视图/菜单/工具栏拆；先保 key、文案、顺序与动画时长。
   - `transfers_ui.go` 拆冲突、设置页、OS 菜单卡；`remote_dir_picker.go`/`drag_transfer.go` 按队列与渲染分。
   - `favorites.go`、`dev_mode.go`、`locations.go`/`locations_network.go`、`recent.go`、`tree.go`、`quick_jump.go` 按域逐个 PR。
4. **`app.go` 最后拆**
   - 先提取 `handleShortcuts` 到 `shortcuts_dispatch.go`，再拆 `app_navigation.go`（navigate/load/refresh/back-forward/path edit/quick search）、`app_selection.go`（row click/marquee/selection helpers）、`app_fileops_actions.go`（clipboard/trash/compress/drop）、`app_lifecycle.go`（constructors/Attach/Close/deferred init/theme-lang）、`app_view_shell.go`（View 总壳与弹窗叠加）、`app_state.go`（仅类型与字段注释，不移动字段到子结构）。
   - `views.go` 拆为 list/grid/tree 行渲染与头部，最后再考虑跨包深模块。

## 5. 风险与基线钉住的行为

### 拆分风险

1. **历史回滚（#394）**：此前拆分后整体回滚说明跨文件重构容易夹带行为变化。必须每次机械拆分后立即跑本基线 + 既有测试；禁止在移动 PR 中“顺手修 bug/改文案/改快捷键”。
2. **同包共享未导出状态**：测试与实现大量直接访问 `App`/`Tab` 字段（如 `settingsTab`、`PreviewRoot`、`SelectedIdx`、`showSidebar`）。V1-04/V1-05 保持字段名与所在 `App`/`Tab` 不变，只移动方法/视图辅助；否则会同时破坏产品代码与基线测试。
3. **共享测试 helper 与全局 hook**：`newTestAppForPreview`、`newDirSplitTestApp`、`newSettingsDevicesTestApp`、`newDefaultAppsTestApp` 跨文件使用；`onMenuStateChanged`、`onShortcutCapture`、`onGlobalShortcutChange`、`runOnUI/dispatchUI` 的顺序敏感。搬方法时保持回调触发次数/顺序。
4. **UI 文案/布局像素与 golden**：菜单 golden 固定完整树与勾选/禁用标志；设置页测试点分类标签；预览/顶栏已有大量 key 与像素断言。移动代码不应改变 key 或顺序。有意改菜单时显式运行 `UPDATE_MAINWIN_MENU_GOLDEN=1` 并在 PR 说明。
5. **平台构建标签与现有 vet 告警**：`drag_promise_darwin.go`、`image_decode_darwin.go`、`locations_darwin.go`、`dir_permissions_darwin.go` 等有 `//go:build` 分支；搬迁必须带对应标签/保留 other 实现。当前 `go vet ./internal/ui/mainwin` 基线已有 3 条非本 Issue 引入的告警（两处 `unsafe.Pointer` misuse 与 `image_editor_test.go` self-assignment），要求拆分后不新增告警；如清理旧告警应单独提交。
6. **异步/定时器状态**：`preview` WebView LRU/加载计时、`pendingAutoPreview`、`confirmQueue`、`syncEdit` 等有代际计数/定时器；搬动函数时避免改变字段写入顺序与通道/回调语义。
7. **预览不同路径的宽度/焦点耦合**：`PreviewWidth` 自适应依赖目录窗格宽度、分屏轴、Dev Mode 与 Gallery；拆 `preview_state.go` 时不要把宽度计算与树结构混入同一新文件，保留 `preview_width.go` 及 `preview_width_test.go`/`preview_baseline_test.go` 的矩阵断言。
8. **虚拟集合只读规则**：Recent/Trash/Space/AppResources/Gallery 等对编辑/删除/拖拽/预览有独立限制（如 `supportsInlineSearch`、`readOnlyVirtualView`、category sort no-op）。拆 `app.go` 过滤/导航时保留这些分支并由既有虚拟视图测试兜底。

### 基线钉住的现有行为（拆分时勿当作 bug 顺手改）

- `MenuState.CanGoParent` 在 Git Project 模式下仍可能为 true（仅 `CanCreateInDir` 被 `IsGitProject` 关闭）；菜单视图项由 native template 的 `viewEnabled` 单独禁用，但 Sort 项内部只按 `fileWin`（Git Project 下仍可用），不要在企业/模式拆分时改变该可见状态。
- 分类视图下 `SetSortField/SetSortDesc` 经由 `setSortForTab` 的 category 守卫是无操作；`folderSortForTab/folderSort(true)` 会把 `SortAdded` 归一成 `(SortName, asc)`；`toggleSortForTab` 则在 category 下走 `loadCategoryPage`。
- `SortAdded` 中零 `AddedTime` 始终排最后；相同时间按名称升序（即使 `SortDesc=true` 也不反转 tie-break）；`SortSize`/`SortModified` 的 tie-break 随降序反转。
- 非空过滤词可匹配隐藏项（即使 `ShowHidden=false`）；过滤匹配 Name、显示名、NativeTags，不匹配路径（当前基线）。
- `replaceURLQueryParam` 只识别位于 `?`/`&` 边界后的同名参数；无该参数时按是否已有 `?` 追加 `?` 或 `&`。
- 归档条目作为 metadata-only 预览属于 Narrow；真正的 `sonar.archive` 内部条目（非归档文件名）属于 Standard。
- `OpenSettingsModal` 会重置语言下拉、Sync 历史/选择器；Connect/AppResources 子页重置仅对对应 tab 生效；`CloseSettingsModal` 会清理 app picker、Sync 编辑/文件夹选择器并释放快捷键录制捕获。

## 6. 本地验证命令

```bash
# 本次新增核心基线（快速、无 GUI/外部服务）
CGO_ENABLED=0 go test ./internal/ui/mainwin -run 'TestMenuState|TestNormalizeSettingsTab|TestSettingsModal|TestShortcutDispatch|TestSortEntries|TestApplyFilterAndSort|TestFolderSort|TestDirectorySearch|TestDirSplit|TestDirTab|TestDropZone|TestPreviewRouting|TestReplaceURLQueryParam|TestPreviewPane|TestPreviewDirty' -count=1

# OS 菜单与原生菜单结构 golden
CGO_ENABLED=0 go test ./internal/osmenu/... ./cmd/sonar -run 'TestOSMenu|TestCurrentStatus|TestEnsureInstalled|TestBuildMacMenuTemplate' -count=1

# 拆分门槛：mainwin 全量 + 包级 vet（既有测试耗时约 1.5–2 分钟）
CGO_ENABLED=0 go test ./internal/ui/mainwin/... -count=1
go vet ./internal/ui/mainwin
```

全仓回归按仓库约定使用 `CGO_ENABLED=0 go test ./...`（或 `make test`，视本地工具链）。
