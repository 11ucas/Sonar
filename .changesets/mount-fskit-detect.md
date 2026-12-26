---
issue: 511
---
修复 macOS 26+ FSKit 扩展启用检测并补充 provisioning profile 嵌入：新增 sonar-fskit-probe 通过 FSClient 读取启用状态（旧包回退 pluginkit），构建脚本支持 SONAR_FSKIT_PROVISIONING_PROFILE 将描述文件放入 appex，并更新签名/实机验证文档。
