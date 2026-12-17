---
issue: 202
---
修复预览代码与表格时行号可被选中的问题，确保正常拖选和全选复制正文内容。

- 代码预览（`sonar.code`）改用 CSS `::before` 渲染行号，并补充 `-webkit-user-select: none`、`user-select: none` 与 `pointer-events: none`，避免 macOS WKWebView 下行号进入选区或影响从行号列起手拖选
- 同步修复表格（`sonar.table`）、Excel（`sonar.excel`）、JSON（`sonar.json`）、归档（`sonar.archive`）与媒体（`sonar.media`）预览中的 WebKit 禁止选中样式及行号列渲染方式
