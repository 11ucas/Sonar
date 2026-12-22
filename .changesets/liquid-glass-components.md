---
issue: 322
---
图片编辑器导出滑杆与毛玻璃弹窗操作按钮升级为独立液态玻璃组件，并新增可独立开源的 MyGo 液态玻璃组件模块与组件画廊窗口。

基座模块 `github.com/11ucas/mygo-liquid-glass`（已完整覆盖参考库全部 23 个顶层组件（v0.1 15 个 + v0.2 的 Morph、PageControl、ActionSheet、Callout、SearchField、Notice + v0.3 的 Composer、ColorPicker））不依赖 Sonar 内部代码，提供带真实背景折射的透镜、弹簧动效、菜单/对话框/气泡与画廊演示，可在其他 MyGo 项目中使用。

同时，Sonar 设置页全部分类（通用、外观、设备、传输、Sonar Connect、同步、快捷键、默认应用、应用资源、关于）及相关子弹窗中的开关、分段选择、下拉、搜索框、文本输入框、按钮与行内菜单已替换为独立液态玻璃组件，保留原有布局、键位与无障碍标签；组件库新增通用的 `TextField` 及若干尺寸/禁用/回调选项以支持这次迁移，并将各组件默认尺寸统一为 32 DIP 控件高度（紧凑 28 DIP、Switch 轨道 40×22），使设置页与其他界面保持紧凑一致。
