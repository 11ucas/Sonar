# Sonar WYSIWYG Markdown vendor bundle

该目录存放内置 Markdown 预览插件使用的预打包脚本与样式，由 `plugins/wysiwyg/` 构建生成并提交到仓库，运行时不依赖 Node：

- `sonar-md.js`：Markdown 解析、消毒、纯净预览渲染与 ProseMirror JSON → Markdown 序列化（`window.SonarMarkdown`）。
- `sonar-wysiwyg.js`：按需加载的所见即所得编辑器（TipTap 2 / ProseMirror 6，`window.SonarWysiwyg`）。
- `sonar-wysiwyg.css`：编辑器与浮层样式，配色使用 Sonar Design Tokens。
- `mermaid/`：按需加载的 Mermaid 运行时入口与图表分块；只在文档包含 Mermaid 围栏时加载。

## 来源与许可

核心转换层与编辑器扩展移植并裁剪自 [Blue Editor](https://github.com/betterblueblue/blue-editor)（MIT License，Copyright (c) 2026 betterblue，见同目录 `LICENSE`），移除了 Tauri 桥接、发布导出、主题皮肤与粘贴图片落盘等应用功能，并适配 Sonar 的 `window.sonar` 预览桥。打包内含 @tiptap/*、ProseMirror（MIT）、markdown-it（MIT）与 Mermaid（MIT，见 `mermaid/LICENSE`）等依赖，KaTeX 与 highlight.js 复用插件已加载的共享 vendor 资源，不重复打包。

## 重新构建与测试

```bash
cd plugins/wysiwyg
npm ci
npm test          # 往返转换、编辑器与仓库文档语料测试
npm run typecheck
npm run build     # 输出到本目录（sonar-md.js / sonar-wysiwyg.js / sonar-wysiwyg.css / mermaid/）
```
