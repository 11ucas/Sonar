# Issue Agent 提示词

你正在由 GitHub Actions 的 `/agent` 触发，处理本仓库的一个 issue。附带的 issue 文件包含它的编号（N）、标题、正文、类型（Bug / Feature）、label 与全部评论。

先阅读仓库根目录的 `AGENTS.md` 并严格遵守其中的研发流程，然后按下面要求完成这次任务：

1. 从附带 issue 文件确认编号 `N`、标题、类型和验收标准。
2. 如果 issue 没有类型、类型不是 `Bug` / `Feature`，或需求不明确、无法在不猜测的前提下完成：不要修改或提交任何文件，直接输出一段简短中文说明，指出缺少什么信息或需要谁确认什么。
3. 从最新的 `origin/main` 创建分支：
   - `Bug` 用 `fix/<slug>-YYYY-MM-DD`，`Feature` 用 `feat/<slug>-YYYY-MM-DD`；
   - `<slug>` 是小写英文 kebab-case（只含 `a-z`、`0-9`、`-`），由 issue 标题概括；
   - 日期用 `TZ=Asia/Shanghai date +%F`；
   - 如果分支已存在，在 `<slug>` 后追加 `-2`、`-3` 直到不冲突。
4. 按 issue 与 `AGENTS.md` 实现改动，并运行相关的本地单元测试（先跑受影响包，时间允许再跑 `go test ./...`；涉及 `packaging/` 或 `connectivity/` 等脚本时运行对应测试）。不要运行需要 macOS / Windows / Android 模拟器的测试，不要生成或提交截图。
5. 在 `.changesets/<slug>.md` 写 changeset（文件名必须和分支里的 `<slug>` 完全一致）：
   ```markdown
   ---
   issue: <N>
   ---
   一句中文摘要，写用户能看懂的变化，会成为 PR 标题。
   ```
6. `git add` 需要的文件并提交。commit message 末尾必须带：
   `Co-authored-by: opencode-agent[bot] <219766164+opencode-agent[bot]@users.noreply.github.com>`
7. 不要 `git push`，不要创建 PR，不要合并，不要修改 `.github/workflows/**`（除非 issue 明确要求）。
8. 最后输出一段简短中文摘要：改动文件、运行的测试与结果、遗留问题或需要用户确认的事项。