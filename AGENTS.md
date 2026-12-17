# 研发流程

每次改代码都按这个顺序做。不要跳步，也不要直接推 `main`。

1. 从最新的 `origin/main` 确认需求还没有对应的 Issue。没有就先建：

   类型只有两种：问题修复用 `Bug`，功能或优化用 `Feature`。不要留空，也不要选 `Task`。

   ```bash
   gh issue create --repo 11ucas/Sonar --type Feature --title "一句话需求" --body "$(cat <<'EOF'
   ## 需求

   ...

   ## 影响平台

   - [ ] macOS
   - [ ] Windows
   - [ ] Linux
   - [ ] Android
   - [ ] 不涉及用户可见的桌面功能

   ## 验收

   - [ ] ...
   EOF
   )"
   ```

   修复问题时把 `--type Feature` 换成 `--type Bug`。正文写需求或当时的 plan、影响平台和验收标准；不确定影响哪些平台时，把可能受影响的都写上。记下编号。

2. 开分支。`<slug>` 是小写英文 kebab-case，只含 `a-z`、`0-9` 和 `-`。日期用上海时区的当天：

   ```bash
   git fetch origin
   git checkout -b "feat/<slug>-$(TZ=Asia/Shanghai date +%F)" origin/main
   ```

   工作区里如果还有别的未提交改动，不要把它们带进这个分支。

3. 实现需求，并跑相关测试。涉及桌面多端的改动还要完成多系统验证：

   - 改动影响 Windows、Ubuntu、macOS 中至少两个平台的用户可见行为时，开发完成后在这三个系统上按 Issue 的验收标准执行用例；不确定是否涉及多端时按多端处理。纯文档、CI、测试、网站、仅 Android 或仅影响单个桌面平台的改动不触发。
   - Windows、Ubuntu 使用本机 VMPal 虚拟机，macOS 使用本机。环境检查、操作步骤和证据要求见 [docs/multi-platform-testing.md](docs/multi-platform-testing.md)。
   - 在 `docs/test-reports/issue-<编号>/report.md` 写测试报告，逐条列出用例、三个平台的结果，并附对应平台的截图或日志证据。修复后重跑受影响用例，更新被测提交、结果和证据。
   - 开发环境没有 `vmpal` 命令或缺少所需虚拟机时可以跳过，但报告结论和 PR 必须明确写「未经过多系统测试」，并说明原因和未执行的系统。测试失败不算跳过。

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

   检查失败时，按日志补 Issue、分支名或 changeset，再推一次。PR 已经存在时，后续推送不会覆盖 PR 正文。changeset 或测试报告有改动的话，用 `gh pr edit` 更新正文，并保留 `Closes #<编号>` 单独成行。确认 PR 的「多系统验证」小节已展示报告结论和链接，Issue 评论已附完整报告或写明「不涉及桌面多端」；跳过验证时必须能看到「未经过多系统测试」及原因。报告或结论更新后，用 `gh pr edit` 更新 PR 正文，并在 Issue 下补充最新报告评论。

7. PR 合并进 `main` 后，GitHub 会关闭 Issue。不要手动关。Squash merge 时保留 commit 正文里的 `Co-authored-by` 行。这次合并不会打正式版。

8. 正式版攒一批再发。`main` 上有上次正式版之后的 changeset 时，Actions 会开或更新 `release/next` 这个 PR，正文是将要发布的更新日志。后面再有变更合进来，这个 PR 会自动更新。上海时间每天 18:00，有待发布的变更就会合并这个 PR 并发布；没有变更就不发布。不要自己合并，也不要自己推 `release/next`。升中版本或大版本时，先改根目录 `VERSION`。

## 对象存储测试凭据

阿里云 OSS、腾讯云 COS、火山引擎 TOS、七牛云 Kodo 的专用测试桶与设备连接信息保存在 1Password 的 `Sonar` 保险库中。需要添加测试设备或运行 `TestLiveS3` 实网测试时，必须通过 `op` CLI 从 1Password 读取对应条目，不要把密钥写入仓库、脚本、环境文件或测试报告。若 1Password 未解锁或 CLI 授权超时，请让用户先解锁并授权，不要改用明文凭据。每个条目是 API Credential：`username` 字段为访问密钥（AccessKey / SecretId），`credential` 字段为密钥（SecretKey），`provider`、`bucket`、`region`、`endpoint`、`path_style`、`conditional_writes` 字段为对应的设备连接信息；可用 `op item list --vault Sonar` 和 `op item get "Sonar 测试 - 阿里云 OSS" --vault Sonar --format json --reveal` 读取。
