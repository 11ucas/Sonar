---
issue: 368
---
iOS 版支持 TestFlight 内测分发，并修复 App Store 上传失败与每次填写出口合规的问题。

App Icon 改为不含 Alpha 通道的标准图标，Info.plist 声明不使用非豁免加密；新增 iOS 签名与打包上传脚本，正式版与预发布构建会归档、导出并上传 TestFlight。
