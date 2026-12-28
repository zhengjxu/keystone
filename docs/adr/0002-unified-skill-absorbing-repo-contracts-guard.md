# ADR-0002: 将伴生文档能力与 repo-contracts-guard 合并为单一 Skill

- **状态**：Accepted
- **日期**：2026-12-26

## 背景（Context）
既有 `repo-contracts-guard` Skill 已经沉淀了跨语言工程记忆规范（L0/L1/L2 渐进披露、静/热/冷文档分层、Mode A/B/C 与三层防复发沉淀）及 Python 版机械守卫脚本。现在引入 `context_infra` 伴生文档框架后，如果再单独维护第二个 Skill，两份 Skill 会在目录规范、归档规则与守卫命令上产生重复与漂移。

## 决策（Decision）
在 `context_infra` 仓库内维护**唯一的一份统一 Skill**（规划路径 `skills/context-infra/`），直接承接并升级 `repo-contracts-guard`：
1. **单一真相源**：目录结构、冷热分层、Mode A/B/C 流程与机械守卫契约由同一份规范定义，Agent 读 Markdown 与人读伴生站天然一致；
2. **薄 Skill + 强工具分工**：文档语义判断、规划与冷热归档提炼（Mode B/C）留在 Skill 中指导 Agent；确定性校验（`check`）、骨架初始化（`init`）、伴生站预览（`dev`）与静态导出（`build`）收口到 `context-infra` 单二进制中；
3. **平滑兼容旧仓**：对已内嵌 `scripts/check-docs-and-layout.py` 与 `.docguard.json` 的既有仓库保持兼容，不强制破坏已有 CI/钩子。

## 否决的备选方案（Rejected Alternatives）
- **保留 `repo-contracts-guard` 并新建独立的伴生站 Skill**：导致两个 Skill 抢占同一触发场景、长期维护两套目录契约并引发漂移。
- **只做 CLI 不配 Skill**：CLI 无法替代 Agent 执行需要语义判断的存量审计（Mode B）、增量 Spec 合入（Mode C-2）与日常经验三层沉淀。

## 后果与约束（Consequences & Invariants）
- 本机通过 `cc-switch` 同步 Skill 时，待 M4 验收成熟后再经用户授权统一切换，开发期严禁擅自覆盖或破坏用户当前正在使用的全局 `repo-contracts-guard`；
- Skill 文本保持精炼高信噪比，机械规则全部交由 `context-infra check` 执行。

> **落地注记（2026-12-28 · M4）**：最终落地品牌与 CLI 统一拍板为 **`keystone`**（`skills/keystone/`、`cmd/keystone/`，四子命令 `keystone init` / `check` / `serve` / `build`），本 ADR 原决策实质不变。
