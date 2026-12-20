---
issue: 310
---
Git Project 升级为 Dev Mode：右侧固定开发侧栏整合工作树、分支、Changes diff 与 Pull Request，支持 Code / JSON / Markdown 默认编辑和双击文件夹预览。

- 进入本地 Git 仓库自动进入 Dev Mode：文件目录默认收窄到最小宽度，预览区占满剩余空间，窗口最右侧新增 220px 固定 Dev 侧栏（工作树、分支、Changes、Pull Requests），右上角移除工作树/分支胶囊并新增「在 Zed / VS Code 打开」按钮
- Changes 汇总相对 HEAD 的已暂存、未暂存和未跟踪文件，点击在预览区打开可复用的只读 diff Tab：文件卡片堆叠、红绿行内差异、灰色折叠未变更区域、支持文件操作与实时刷新
- Pull Requests 通过本机 gh CLI 显示当前分支的 GitHub PR 状态（Draft、检查、评审、冲突、就绪等），不可用时给出提示，不执行合并
- Dev Mode 下 Code / JSON / Markdown 默认进入编辑模式（沿用现有保存与冲突处理），首次修改才固定 Tab；双击文件夹在预览区打开或聚焦文件夹预览 Tab 而不进入目录
