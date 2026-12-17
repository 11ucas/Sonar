# 研发流程

每次改代码都按这个顺序做。不要跳步，也不要直接推 `main`。

```text
开发 PR：新需求/缺陷 → 创建 Feature/Bug Issue → 开分支开发 → 本地单元测试（新功能/Bugfix 用例）→ 本地多系统 E2E（新功能/Bugfix 用例）→ 推送自动开 PR → GitHub Actions 全量单测回归 → ALL PASS 后自动构建发布 Alpha → ALL PASS 可合入
每日发版：每日发版 Issue + release/next PR → GitHub Actions 全量单测回归 + 多系统核心 E2E 全量回归 + Build Pre-version → ALL PASS → 每日 18:00 自动合入并发布正式版（关闭发版 Issue）
```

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

2. 开分支。功能分支用 `feat/<slug>-YYYY-MM-DD`，缺陷修复分支用 `fix/<slug>-YYYY-MM-DD`（兼容 `feat/`）。`<slug>` 是小写英文 kebab-case，只含 `a-z`、`0-9` 和 `-`。日期用上海时区的当天：

   ```bash
   git fetch origin
   git checkout -b "feat/<slug>-$(TZ=Asia/Shanghai date +%F)" origin/main
   # 修复 Bug 时可使用：
   # git checkout -b "fix/<slug>-$(TZ=Asia/Shanghai date +%F)" origin/main
   ```

   工作区里如果还有别的未提交改动，不要把它们带进这个分支。

3. 实现需求，完成本地单元测试与本地多系统端到端测试：

   - **本地单元测试**：为本次新功能或 Bugfix 编写并运行相关单元测试（以及必要的跨模块回归测试 `make test`）。
   - **本地多系统端到端测试**：
     - 改动影响 Windows、Ubuntu、macOS 中至少两个平台的用户可见行为时，开发完成后在本地三个系统上按 Issue 的验收标准执行新功能 / Bugfix 端到端用例；不确定是否涉及多端时按多端处理。纯文档、CI、测试、网站、仅 Android 或仅影响单个桌面平台的改动不触发。
     - Windows、Ubuntu 使用本机 VMPal 虚拟机，macOS 使用本机。环境检查、操作步骤、自动化 E2E 沉淀（`tests/e2e`，`make e2e`）和证据要求见 [docs/multi-platform-testing.md](docs/multi-platform-testing.md)。
     - 若本次改动属于核心用户路径，应顺手将可自动化的端到端用例补充进 `tests/e2e/`（`//go:build e2e`），让每日发版的多系统核心 E2E 回归永久覆盖。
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

   不要自己执行 `gh pr create`。推送后：
   - `Open PR` workflow 会开向 `main` 的 PR，正文包含单独一行的 `Closes #<编号>`，并在 Issue 下评论 PR 链接与验证摘要。
   - `CI` workflow 会触发**全量单元测试回归**（Linux / macOS / Windows / Android / Connectivity / Website）与 changeset 检查（开发 PR 阶段不重复跑云端重型多系统 E2E，由本地多系统 E2E 覆盖本次改动）。
   - 仅当 `pr-gate`（全量单测 + changeset 检查）**全部 PASS** 后，才自动构建并发布 Alpha 包（含 macOS `.dmg`/`.zip`、Windows `.zip`、Linux `.tar.gz`、Android 签名 `.apk`）并在 PR 下评论下载链接。

6. 看结果：

   ```bash
   gh run list --repo 11ucas/Sonar --branch "$(git branch --show-current)" --limit 5
   gh pr list --repo 11ucas/Sonar --head "$(git branch --show-current)" --state open
   ```

   检查失败时，按日志补 Issue、分支名、单测或 changeset，再推一次。PR 已经存在时，后续推送不会覆盖 PR 正文。changeset 或测试报告有改动的话，用 `gh pr edit` 更新正文，并保留 `Closes #<编号>` 单独成行。确认 PR 的「多系统验证」小节已展示报告结论和链接，Issue 评论已附完整报告或写明「不涉及桌面多端」；跳过验证时必须能看到「未经过多系统测试」及原因。报告或结论更新后，用 `gh pr edit` 更新 PR 正文，并在 Issue 下补充最新报告评论。

7. PR 所有门禁 **ALL PASS** 后合入 `main`，GitHub 会关闭开发 Issue。不要手动关。Squash merge 时保留 commit 正文里的 `Co-authored-by` 行。这次合并不会直接打正式版。

8. 每日发版（发版 Issue + Pre-version 预发校验 + 18:00 自动发布）：
   - `main` 上合入上次正式版之后的 changeset 时，`Release PR` workflow 会自动创建或更新**每日发版 Issue**（带 `release` 标签）和 `release/next` PR（正文列出本次发版更新日志）。
   - 每次更新 `release/next` 都会触发 **`Release Gate` workflow**，依次执行：
     1. **全量单元测试回归**（Linux / macOS / Windows / Android / Connectivity / Website）；
     2. **多系统核心端到端测试全量回归**（`e2e.yml`：Linux / macOS 含 Spotlight / Windows 含 WSearch / Android 模拟器）；
     3. 前两项全部 PASS 后，构建并发布 **Pre-version 预发包**（`vX.Y.Z-rc.<sha>`，含 macOS / Windows / Linux / Android 签名 APK），并把结果与预发包链接写回每日发版 Issue 和 `release/next` PR。
   - 上海时间每天 `18:00`，`Release schedule` 会核验 `release/next` 当前提交的 `Release Gate` 是否 **ALL PASS** 且 PR 状态为 `CLEAN`：
     - **ALL PASS**：自动合并 `release/next` 到 `main`，触发 `Release` workflow 发布正式版 `vX.Y.Z`（含 macOS / Windows / Linux / Android 签名 APK），并在发布完成后自动关闭每日发版 Issue；
     - **任一门禁失败**：阻断合并并在每日发版 Issue 中评论失败详情，修复合入 `main` 后会自动重跑；
     - **没有待发布变更**：不发布。
   - 不要手动合并 `release/next`，也不要自己推 `release/next`。升中版本或大版本时，先改根目录 `VERSION`。

## 对象存储测试凭据

阿里云 OSS、腾讯云 COS、火山引擎 TOS、七牛云 Kodo 的专用测试桶与设备连接信息保存在 1Password 的 `Sonar` 保险库中。需要添加测试设备或运行 `TestLiveS3` 实网测试时，必须通过 `op` CLI 从 1Password 读取对应条目，不要把密钥写入仓库、脚本、环境文件或测试报告。若 1Password 未解锁或 CLI 授权超时，请让用户先解锁并授权，不要改用明文凭据。每个条目是 API Credential：`username` 字段为访问密钥（AccessKey / SecretId），`credential` 字段为密钥（SecretKey），`provider`、`bucket`、`region`、`endpoint`、`path_style`、`conditional_writes` 字段为对应的设备连接信息；可用 `op item list --vault Sonar` 和 `op item get "Sonar 测试 - 阿里云 OSS" --vault Sonar --format json --reveal` 读取。
