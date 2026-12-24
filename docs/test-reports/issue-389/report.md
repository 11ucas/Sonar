# Issue 389：mainwin Step 2 拆分验证

## 多系统验证

- 结论：不涉及桌面多端 / 本机 macOS 单测、像素快照与 E2E 通过，三端由 PR CI 覆盖

## 验证命令

- `go build ./...`
- `CGO_ENABLED=0 go test -count=1 ./internal/ui/mainwin`
- `SF_SNAPSHOT_DIR=/tmp/sonar-snapshots-step2 CGO_ENABLED=0 go test -count=1 -run '^TestRenderSnapshots$' ./internal/ui/mainwin`
- `CGO_ENABLED=0 go test -count=1 ./...`
- `make e2e`

## 结果

全部通过。改动为同包纯结构搬移，新增文件只承接原有函数与定义，调用点未变；逐文件内容审计为 0 缺失。

## 拆分结果

| 原文件 | 拆分后 |
| --- | --- |
| `views.go` 2,122 行 | `views.go` 277、`chrome_views.go` 400、`file_pane_views.go` 419、`file_views.go` 459、`grid_views.go` 366、`tree_views.go` 253 |
| `image_editor.go` 1,531 行 | `image_editor.go` 815、`image_editor_views.go` 730 |
| `preview_state.go` 2,403 行 | `preview_state.go` 1,362、`preview_model.go` 767、`preview_webview.go` 293、`preview_fab_views.go` 534 |
| `multicolumn.go` 1,412 行 | `multicolumn_model.go` 226、`multicolumn_columns.go` 640、`multicolumn_archive.go` 569 |
| `dir_split_state.go` 1,374 行 | `dir_split_state.go` 437、`dir_split_tabs.go` 676、`dir_split_drop.go` 275 |
| `dir_split_views.go` 1,282 行 | `dir_split_views.go` 438、`dir_split_tabstrip.go` 853 |
| `preview_toolbar_views.go` 1,200 行 | `preview_toolbar_views.go` 140、`preview_toolbar_actions.go` 1,067 |
| `preview_views.go` 1,127 行 | `preview_views.go` 605 |
| `remote_views.go` 1,366 行 | `remote_views.go` 342、`remote_host_form.go` 1,033 |
| `quick_jump.go` 1,322 行 | `quick_jump.go` 439、`quick_jump_view.go` 894 |
| `tree.go` 1,289 行 | `tree.go` 474、`tree_model.go` 825 |
| `favorites.go` 1,240 行 | `favorites.go` 1,129、`favorites_view.go` 118 |
| `icloud.go` 1,113 行 | `icloud.go` 448、`icloud_views.go` 676 |
| `appresources.go` 1,110 行 | `appresources.go` 652、`appresources_views.go` 467 |

窗口 chrome（macOS traffic lights、Windows/Linux 窗口控件、侧栏顶栏与折叠控制）已从 `views.go` 独立到 `chrome_views.go`；图片编辑器窗口状态与视图已从预览集成代码中分离到 `image_editor_views.go`。
