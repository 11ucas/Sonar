---
issue: 487
---
Markdown 预览、所见即所得与源码编辑全部改用原生渲染：移除 Markdown WebView，统一三态切换、固定格式栏、设备与只读支持，并原生降级公式与 Mermaid。

- 预览改用原生 Markdown 渲染器，保留大纲、任务列表、表格、脚注、可折叠 frontmatter 与代码高亮；公式显示 TeX 源码、Mermaid 显示高亮代码块。
- 所见即所得改用原生富文本编辑与 Sonar 的 Markdown 转换层；公式、Mermaid、frontmatter、脚注、Callout、原始 HTML 等暂无法无损排版的片段，在所见即所得模式内以可直接编辑的源码框保留，其余正文仍为富文本；仅引用式链接、超大文档等整篇级情况在所见即所得模式内改用原生源码编辑并显示原因，不再禁用该模式。
- 源码编辑复用 Code 的原生编辑器（Markdown 高亮、查找、换行、保存与冲突保护）；不再创建 Markdown WebView，也不再有 4 MB 编辑或 512 KB 预览分段限制。
- 覆盖本机、SSH/SFTP、daemon/Connect 与 S3；只读来源仅提供原生预览；相对图片按所在 provider 加载，远程图片不自动联网。
- 清理旧的 TipTap / markdown-it / Mermaid 前端包与资源，以及相关测试和 CI job。
