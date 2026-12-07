# 研发流程

每次改代码都按这个顺序做。不要跳步，也不要直接推 `main`。

1. 从最新的 `origin/main` 确认需求还没有对应的 Issue。没有就先建：

   类型只有两种：问题修复用 `Bug`，功能或优化用 `Feature`。不要留空，也不要选 `Task`。

   ```bash
   gh issue create --repo 11ucas/Sonar --type Feature --title "一句话需求" --body "$(cat <<'EOF'
   ## 需求

   ...

   ## 验收

   - [ ] ...
   EOF
   )"
   ```

   修复问题时把 `--type Feature` 换成 `--type Bug`。正文写需求或当时的 plan，并写上验收标准。记下编号。

2. 开分支。`<slug>` 是小写英文 kebab-case，只含 `a-z`、`0-9` 和 `-`。日期用上海时区的当天：

   ```bash
   git fetch origin
   git checkout -b "feat/<slug>-$(TZ=Asia/Shanghai date +%F)" origin/main
   ```

   工作区里如果还有别的未提交改动，不要把它们带进这个分支。

3. 实现需求，并跑相关测试。

4. 在第一次推送前新增 `.changesets/<slug>.md`：

   ```markdown
   ---
   issue: 123
   ---
   一句话摘要。这一行会成为 PR 标题。

   需要时再写给用户看的补充。整段会进入 GitHub Release。
   ```

   摘要写用户能看懂的变化。`issue` 必须是第 1 步那个仍然打开的 Issue。

5. 提交并推送。由 AI Agent 参与改动的提交，必须在 commit message 末尾附上对应官方 Bot 的 `Co-authored-by`：

   - Gemini / Antigravity：`Co-authored-by: gemini-code-assist[bot] <176961590+gemini-code-assist[bot]@users.noreply.github.com>`
   - Claude Code：`Co-authored-by: Claude <noreply@anthropic.com>`
   - OpenAI Codex：`Co-authored-by: Codex <267193182+codex@users.noreply.github.com>`
   - Cursor：`Co-authored-by: Cursor <cursoragent@cursor.com>`
   - GitHub Copilot：`Co-authored-by: Copilot <198982749+Copilot@users.noreply.github.com>`

   ```bash
   git commit -m "提交说明" --trailer "Co-authored-by: gemini-code-assist[bot] <176961590+gemini-code-assist[bot]@users.noreply.github.com>"
   git push -u origin HEAD
   ```

   不要自己执行 `gh pr create`。推送后 `Open PR` workflow 会开向 `main` 的 PR，正文包含单独一行的 `Closes #<编号>`，并在 Issue 下评论 PR 链接。同一次推送会跑 CI、changeset 检查，并构建 Alpha 包。

6. 看结果：

   ```bash
   gh run list --repo 11ucas/Sonar --branch "$(git branch --show-current)" --limit 5
   gh pr list --repo 11ucas/Sonar --head "$(git branch --show-current)" --state open
   ```

   检查失败时，按日志补 Issue、分支名或 changeset，再推一次。PR 已经存在时，后续推送不会覆盖 PR 正文。changeset 有改动的话，用 `gh pr edit` 更新正文，并保留 `Closes #<编号>` 单独成行。

7. PR 合并进 `main` 后，GitHub 会关闭 Issue。不要手动关。Squash merge 时保留 commit 正文里的 `Co-authored-by` 行。这次合并不会打正式版。

8. 正式版攒一批再发。`main` 上有上次正式版之后的 changeset 时，Actions 会开或更新 `release/next` 这个 PR，正文是将要发布的更新日志。后面再有变更合进来，这个 PR 会自动更新。上海时间每天 18:00，有待发布的变更就会合并这个 PR 并发布；没有变更就不发布。不要自己合并，也不要自己推 `release/next`。升中版本或大版本时，先改根目录 `VERSION`。
