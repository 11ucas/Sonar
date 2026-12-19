---
issue: 272
---
为 Windows 可执行文件补充图标与版本资源，并接入可开关的 SignPath 代码签名发布流程。

Windows 的 `sonar.exe`、`sonar-cli.exe` 现在带应用图标、DPI 感知清单和完整版本信息；Windows 打包脚本支持复用预构建二进制，避免签名产物被重新编译覆盖。正式版发布流水线在配置 SignPath 凭据后会自动先签二进制、再打安装包并签安装包，未配置时继续发布未签名产物。
