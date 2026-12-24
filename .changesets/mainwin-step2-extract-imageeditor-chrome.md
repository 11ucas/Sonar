---
issue: 389
---
内部重构：继续拆分 mainwin 巨型文件，并将图像编辑器与窗口 chrome 视图独立成职责文件。

无用户可见行为变化；仅调整 `internal/ui/mainwin` 的源码组织，为后续抽离 `imageeditor`/`chrome` 子包与 `VirtualView` 契约打基础。
