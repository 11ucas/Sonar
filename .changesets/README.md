# Changesets

一个功能分支新增一个文件：`.changesets/<slug>.md`。`<slug>` 与分支 `feat/<slug>-YYYY-MM-DD` 里的功能段相同。

```markdown
---
issue: 4
---
一句话摘要。这一行会成为 PR 标题。

需要时再写给用户看的补充。整段会进入 GitHub Release 的更新日志。
```

- `issue` 是已经建好、并且仍然打开的 Issue 编号。
- 正文写用户能看懂的变化，不写提交过程。
- 文件留在仓库里。正式版只收录上一个稳定标签之后新增加的文件。
