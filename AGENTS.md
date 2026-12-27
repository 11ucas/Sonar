# 研发流程

每次改代码都按这个顺序做。不要跳步，也不要直接推 `main`。

```text
开发 PR：新需求/缺陷 → 创建 Feature/Bug Issue → 开分支开发 → 本地单测 + 当前端验收 + 补自动化 E2E → 推送自动开 PR → GitHub Actions 按改动范围定向检查 + pr-gate →（仅 OS 原生特性按需评论 /alpha <平台> 构建 Alpha 后在 VMPal 复验）→ ALL PASS 可合入
每日发版：每日发版 Issue + release/next PR → GitHub Actions 全量单测回归 + 多系统重型核心 E2E 回归 + Build Pre-version → ALL PASS → 每日 18:00 自动合入并发布正式版（关闭发版 Issue）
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

3. 实现需求，完成本地验证并沉淀自动化用例：

   - **本地单元测试**：为本次新功能或 Bugfix 编写并运行相关单元测试（以及必要的跨模块回归测试 `make test`）。
   - **本地核心 E2E 与当前端验收**：
     - 日常共享逻辑 / 共享 UI 改动**无需每个 PR 本地开 VMPal 虚拟机**，也无需提交截图进 Git 仓库。在本机（当前系统）对照 Issue 验收标准验证本次改动，并运行 `make e2e` 验证核心路径即可；跨端回归交由 PR CI 在 Linux / macOS / Windows 三端自动执行全量单测 + 轻量 `tests/e2e`。
     - 若本次改动属于核心用户路径，应顺手将可自动化的端到端用例补充进 `tests/e2e/`（`//go:build e2e`），让后续每个 PR 的三端 CI 与每日发版自动回归。
     - **仅当改动涉及强 OS 原生特性**（窗口毛玻璃/标题栏/原生菜单、文件系统路径/权限/回收站、安装包/自更新、字体/高 DPI 渲染等）时，才按 [docs/multi-platform-testing.md](docs/multi-platform-testing.md) 在受影响的 VMPal 虚拟机中验收——推荐在 PR 的 `pr-gate` 通过后评论 `/alpha <平台>` 按需生成 Alpha 包，或使用每日 Pre-version 成品包验证（免 VM 内编译），结论和截图直接贴在 PR / Issue 评论，无需提交大体积截图进仓库。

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
   - OpenCode：`Co-authored-by: opencode-agent[bot] <219766164+opencode-agent[bot]@users.noreply.github.com>`

   ```bash
   git commit -m "提交说明" --trailer "Co-authored-by: gemini-code-assist[bot] <176961590+gemini-code-assist[bot]@users.noreply.github.com>"
   git push -u origin HEAD
   ```

   不要自己执行 `gh pr create`。推送后：
   - `Open PR` workflow 会开向 `main` 的 PR，正文包含单独一行的 `Closes #<编号>`，并在 Issue 下评论 PR 链接与验证摘要。
   - `CI` workflow 会根据 `packaging/ci-areas.sh` 对本次改动分类，**只运行受影响的检查**（Linux / macOS / Windows / iOS / Android / Connectivity / Issue Bridge / Website / WYSIWYG），并汇总到 `pr-gate`；未命中的平台 job 会跳过，纯文档改动只做分支与 changeset 校验。`main`、`release/next` 和 Release Gate 仍会运行全量检查。
   - PR 默认**不再自动构建 Alpha**。需要成品包验收时，在 `pr-gate` 通过后评论 `/alpha macos`、`/alpha windows`、`/alpha linux`、`/alpha android` 或 `/alpha all`（仅仓库写权限成员可用）；`Alpha On Demand` workflow 会按请求的平台构建并评论实际产物的下载链接。只有请求 macOS 时才会占用 macOS 打包 runner；Pre-version 和正式版仍构建全部平台产物并上传 iOS TestFlight。

6. 看结果：

   ```bash
   gh run list --repo 11ucas/Sonar --branch "$(git branch --show-current)" --limit 5
   gh pr list --repo 11ucas/Sonar --head "$(git branch --show-current)" --state open
   ```

   检查失败时，按日志补 Issue、分支名、单测、E2E 或 changeset，再推一次。PR 已经存在时，后续推送不会覆盖 PR 正文。changeset 有改动的话，用 `gh pr edit` 更新正文，并保留 `Closes #<编号>` 单独成行。涉及 OS 原生特性的改动，在下载 Alpha 包完成 VMPal 复验后，在 PR 与 Issue 评论补充结论。

7. PR 所有门禁 **ALL PASS** 后合入 `main`，GitHub 会关闭开发 Issue。不要手动关。Squash merge 时保留 commit 正文里的 `Co-authored-by` 行。这次合并不会直接打正式版。

8. 每日发版（发版 Issue + Pre-version 预发校验 + 18:00 自动发布）：
   - `main` 上合入上次正式版之后的 changeset 时，`Release PR` workflow 会自动创建或更新**每日发版 Issue**（带 `release` 标签）和 `release/next` PR（正文列出本次发版更新日志）。
   - 每次更新 `release/next` 都会触发 **`Release Gate` workflow**，依次执行：
     1. **全量单元测试回归 + 三端轻量 E2E**（Linux / macOS / Windows / Android / Connectivity / Website）；
     2. **多系统重型核心端到端测试全量回归**（`e2e.yml`：Linux 打包二进制 / macOS `.app` 含 Spotlight / Windows 含 WSearch / Android 13 模拟器）；
     3. 前两项全部 PASS 后，构建并发布 **Pre-version 预发包**（`vX.Y.Z-rc.<sha>`，含 macOS / Windows / Linux / Android 签名 APK），并把结果与预发包链接写回每日发版 Issue 和 `release/next` PR。
   - 上海时间每天 `18:00`，`Release schedule` 会核验 `release/next` 当前提交的 `Release Gate` 是否 **ALL PASS** 且 PR 状态为 `CLEAN`：
     - **ALL PASS**：自动合并 `release/next` 到 `main`，触发 `Release` workflow 发布正式版 `vX.Y.Z`（含 macOS / Windows / Linux / Android 签名 APK），并在发布完成后自动关闭每日发版 Issue；
     - **任一门禁失败**：阻断合并并在每日发版 Issue 中评论失败详情，修复合入 `main` 后会自动重跑；
     - **没有待发布变更**：不发布。
   - 不要手动合并 `release/next`，也不要自己推 `release/next`。升中版本或大版本时，先改根目录 `VERSION`。

## Issue 自动 Agent

- `.github/workflows/agent.yml` 会在 issue 评论包含 `/agent` 时触发（仅仓库协作者或 GitHub App `sonar-agent[bot]`），使用 OpenCode 按上面的研发流程建分支、实现、测试、写 changeset 并提交；工作流校验分支与 changeset 后用 App token 推送分支，由 `Open PR` 流程继续。它不直接开 PR，也不合并。
- GitHub Issue 与评论推送到 Telegram、在 Telegram 回复通知消息以 App 身份评论回 issue，由 `issue-bridge/` Worker 负责；配置与部署见 `issue-bridge/README.md`。

## 对象存储测试凭据

阿里云 OSS、腾讯云 COS、火山引擎 TOS、七牛云 Kodo 的专用测试桶与设备连接信息保存在 1Password 的 `Sonar` 保险库中。需要添加测试设备或运行 `TestLiveS3` 实网测试时，必须通过 `op` CLI 从 1Password 读取对应条目，不要把密钥写入仓库、脚本、环境文件或测试报告。若 1Password 未解锁或 CLI 授权超时，请让用户先解锁并授权，不要改用明文凭据。每个条目是 API Credential：`username` 字段为访问密钥（AccessKey / SecretId），`credential` 字段为密钥（SecretKey），`provider`、`bucket`、`region`、`endpoint`、`path_style`、`conditional_writes` 字段为对应的设备连接信息；可用 `op item list --vault Sonar` 和 `op item get "Sonar 测试 - 阿里云 OSS" --vault Sonar --format json --reveal` 读取。
