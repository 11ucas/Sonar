# Issue 379：mainwin Step 1 拆分验证

## 多系统验证

- 结论：不涉及桌面多端 / 本机 macOS 单测、像素快照与 E2E 通过，三端由 PR CI 覆盖

## 验证命令

- `CGO_ENABLED=0 go test -count=1 ./internal/ui/mainwin`
- `SF_SNAPSHOT_DIR=/tmp/sonar-snapshots-step1 CGO_ENABLED=0 go test -count=1 -run '^TestRenderSnapshots$' ./internal/ui/mainwin`
- `CGO_ENABLED=0 go test -count=1 ./...`
- `make e2e`

## 结果

全部通过。改动为同包纯结构搬移与 `Tab` 领域状态分组，调用点通过嵌入字段保持兼容。
