---
issue: 6
---
支持开箱即用的 Sonar Connect Cloudflare 中转与一次性 URL 配对。

设置页新增默认关闭的 Sonar Connect，内置官方中转地址，打开开关即可生成二维码和单次邀请 URL；桌面端与 CLI 主机无需公网入站端口即可安全连接。自建部署仍可覆盖 Relay 地址。仓库新增可独立部署的 `connectivity/` 中转服务，并支持查看和撤销已配对客户端。
