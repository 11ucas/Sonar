---
issue: 53
---
新增远程设备统一上传与下载管理通道（SSH / Connect / S3）

支持远程单文件、多文件、单文件夹及多文件夹的异步上传与下载，包含断点续传（SQLite 持久化状态、SSH SFTP 偏移写、Connect Daemon 分片续传端点与 S3 Multipart 断点恢复）、超过 50 个文件自动打包 `.tar.gz` 合并传输并自动解压清理临时包；交互上新增远程右键「下载到本机」、拖出窗口下载（支持 Sonar 跨窗口与 macOS `NSFilePromiseProvider`）、本机文件拖入精准投递到文件夹/面包屑/Tab、本机右键「发送到 Sonar」二级主机菜单与远程目录选择弹窗（含单实例 `sonar send` 及 macOS/Linux 系统右键集成），并在设置弹窗新增「传输」分类与底部状态胶囊统一管理进度、暂停、取消与历史记录。
