# 更新日志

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

