# 提交前与 Agent 运行期钩子配置参考

以下钩子片段均直接调用本机 `keystone check`（先将 `keystone` 安装并加入 `PATH`），无需向目标仓库拷贝任何安装脚本。

---

## 1. Git `pre-commit` 钩子

将以下内容保存为 `.git/hooks/pre-commit` 并执行 `chmod +x .git/hooks/pre-commit`（仓库已有钩子时请合并，勿覆盖）：

```sh
#!/bin/sh
if [ "${SKIP_DOC_GUARDS:-}" != 1 ]; then
  command -v keystone >/dev/null 2>&1 || { echo "找不到 keystone，请先安装并加入 PATH" >&2; exit 1; }
  keystone check --repo "$(git rev-parse --show-toplevel)" || exit 1
fi
```

---

## 2. 工作区 Agent `Stop` 钩子

### Claude Code（并入 `.claude/settings.json`）

```json
{
  "hooks": {
    "Stop": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "command -v keystone >/dev/null 2>&1 || { echo '{}'; exit 0; }; keystone check ${CLAUDE_PROJECT_DIR:+--repo=\"$CLAUDE_PROJECT_DIR\"} --hook claude-stop",
            "timeout": 15
          }
        ]
      }
    ]
  }
}
```

### Antigravity（并入 `.agents/hooks.json`）

```json
{
  "keystone": {
    "Stop": [
      {
        "type": "command",
        "command": "command -v keystone >/dev/null 2>&1 || { echo '{}'; exit 0; }; keystone check --hook antigravity-stop",
        "timeout": 15
      }
    ]
  }
}
```

---

## 3. 应急跳过与仓内共享边界
- 应急单次跳过（同时适用于 `pre-commit` 与 Agent `Stop` 钩子）：`SKIP_DOC_GUARDS=1 git commit -m "wip: ..."`；
- Agent `Stop` 钩子默认 **fail-open**（缺 `keystone` 二进制、触发防循环标志、运行异常或 `SKIP_DOC_GUARDS=1` 时返回 `{}` 放行，仅在文档守卫出现硬 `FAIL` 或配置错时拦截，`WARN` 放行）；
- `.agents/hooks.json` 与 `.claude/settings.json` 随仓共享时并入提交并登记 `docs/TREE.md`；仅本机启用时加入 `.gitignore` 或 `.git/info/exclude`；
- **老仓迁移替换**：若仓库已有旧 `repo-contracts-guard` 钩子，直接替换 `.agents/hooks.json` 中的 `"repo-contracts-guard"`、`.claude/settings.json` 中的 `check-docs-and-layout.py --hook claude-stop` 与 `.git/hooks/pre-commit` 中的 Python 守卫调用（保留原有项目原生单测），勿重复追加。
