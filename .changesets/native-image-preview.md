---
issue: 472
---
图片预览改用 MyGo 原生渲染：支持缩放、拖拽、旋转、1:1 查看与两级清晰度加载，移除图片的 WebView 依赖。

PNG、JPEG、静态 WebP、BMP 在本地与远程设备上统一使用原生预览，SVG、ICO、GIF 动图等格式显示原生提示卡片；`sonar.media` 只保留音频与视频。
