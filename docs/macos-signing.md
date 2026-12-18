# macOS 本机签名构建

从源码构建前，先为当前 macOS 登录账号创建一次固定的本机代码签名身份。证书与私钥只保存在登录钥匙串中，不会进入仓库；后续重构建必须继续使用同一身份：

```bash
./packaging/macos/setup-local-signing.sh
./packaging/macos/build-app.sh arm64 <版本号>
```

将 `dist/macos-arm64/Sonar.app` 放入 `Applications` 后启动。系统快搜使用 Spotlight 已索引的文件。浏览或直接扫描受保护的目录时，macOS 会按该位置的权限规则处理。

本机签名构建会禁用应用内自动更新，避免公开的 ad-hoc 包覆盖稳定签名身份。需要升级时，用同一证书重新执行构建并手动替换应用。构建脚本支持 `SONAR_CODESIGN_IDENTITY` 指定其他稳定身份；只有明确接受权限不稳定的临时构建才应设置 `SONAR_ALLOW_ADHOC=1`。

如果安装过旧的 ad-hoc 版本并已产生混乱的权限记录，先退出 Sonar，再重置一次该 Bundle ID 的 TCC 记录：

```bash
tccutil reset All com.11ucas.sonar
```

随后用同一本机身份重新构建、替换 `Applications/Sonar.app` 并启动，只需授予一次完全磁盘访问权限。之后连续退出重启，或用同一证书重新构建替换应用，都不应再次出现文件夹权限弹窗。重新生成或更换证书会改变应用身份，届时需要重新授权。
