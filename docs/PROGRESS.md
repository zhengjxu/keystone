# PROGRESS — 项目驾驶舱与活跃进度看板

> **用途**：纯 Markdown 版人类监工首页 + 跨会话/跨 Harness 实时总览看板。
> **冷热分离纪律**：受 `scripts/check-docs-and-layout.py` 机械守卫（`≤ 300` 行、`≤ 16 KiB`、单行 `≤ 600` B；满 80% 触发 Mode C-1 归档折叠）；未验证严禁标 `DONE`。

## 驾驶舱速览（10 秒看清全局）
- **当前版本与运行态**：`v0.1`（`main`）· M0 冷启动与基线规格草案已就绪，尚未开始 Go 编码
- **正在进行（AI 在干啥）**：`M0 项目初始化与契约定稿` — 已完成目录契约、宪章、架构、接口契约、ADR-0001~0002 与 `v0.1` 基线 Spec 草案
- **等我介入（待拍板 / 待验收）**：请审阅 [v0.1 基线 Spec](specs/v0.1-context-infra-spec.md) 与 [项目宪章 CORE](CORE.md)，拍板后即启动 M1（Go 底座 + `dev` 伴生站原型）
- **全景快捷入口**：[宪章 CORE](CORE.md) · [架构 ARCHITECTURE](ARCHITECTURE.md) · [想法收件箱 IDEAS](IDEAS.md) · [v0.1 基线 Spec](specs/v0.1-context-infra-spec.md) · [接口契约](INTERFACE_CONTRACTS.md) · [ADR 索引](adr/README.md) · [全仓索引 TREE](TREE.md)

---

## 1. 项目定位与已实测环境事实
- **目标**：打造克制的单仓工程记忆专属伴生文档框架（Go 单二进制 `context-infra` + 统一升级后的 Agent Skill），实现“人读网站，Agent 读 Markdown”。
- **工具链与运行环境**：macOS (`darwin/arm64`) · Go `1.24.13` (`/opt/homebrew/opt/go@1.24/bin/go`) · Git `2.49.0` · Python 3（运行 Day-0 守卫脚本）。
- **首批只读狗粮仓**：本仓 `28.context_infra` 与现网主力仓 `25.agent_bridge`（只读验证，绝不改动对方文件）。

---

## 2. 里程碑总览（始终保留全项目各阶段总览态）

| 里程碑 | 状态 | 关键提交 | 验收摘要 / 冷归档 |
| :--- | :---: | :--- | :--- |
| M0：项目初始化与契约定稿 | `IN_PROGRESS` | — | 目录契约、宪章、`v0.1` Spec、架构、ADR-0001~0002 与 Day-0 守卫绿灯，待人工审阅 Spec 后封板 |
| M1：Go 底座 + `dev` 最小可读伴生站 | `PENDING` | — | 纯 Markdown 扫描解析、`TREE.md` 导航映射、亮暗工程风界面、Mermaid、状态徽章与热更新，双仓零改造跑通 |
| M2：本地秒搜 + `build` 离线静态导出 | `PENDING` | — | 无词典中英文+代码标识符本地检索、查看/复制原文、`context-infra build` 零 CDN 静态目录实测 |
| M3：Go 原生 `check` 守卫 + `init` 骨架 | `PENDING` | — | `.docguard.json` 兼容、目录/预算/断链/TREE 双向校验与完整单测矩阵，并修复存量 ADR 无 Status 列误报 |
| M4：统一 Skill 收口与端到端狗粮验收 | `PENDING` | — | 仓内落盘统一 Skill（承接并升级 `repo-contracts-guard`）、双仓验收与开源 README 完备 |

---

## 3. 当前活跃执行区（热区 — 结项走 Mode C-1 原文迁 `docs/archive/` 并折叠进 §2）

### M0 执行清单（活跃）
- [x] 建立 `/Users/bytedance/Desktop/Repos/28.context_infra` 仓库骨架、`CLAUDE.md`/`GEMINI.md` 软链与 Day-0 守卫脚本。
- [x] 起草 [CORE.md](CORE.md)、[ARCHITECTURE.md](ARCHITECTURE.md)、[INTERFACE_CONTRACTS.md](INTERFACE_CONTRACTS.md)、[v0.1 基线 Spec](specs/v0.1-context-infra-spec.md)、[ADR-0001](adr/0001-go-single-binary-zero-frontmatter-companion-site.md)、[ADR-0002](adr/0002-unified-skill-absorbing-repo-contracts-guard.md) 与 [acceptance.md](runbook/acceptance.md)。
- [ ] 待用户审阅 `v0.1` 基线 Spec、确认细节并决定首批原子 commit 后，正式进入 M1 编码。

---

## 4. 最近会话交接日志（滚动保留近 8 条；历史归档见 `docs/archive/`，折叠前完整快照可查 `git show <sha>:docs/PROGRESS.md`）

| 日期 | 会话 | Commit | 事项与验证证据 | 交接建议 |
| :--- | :--- | :--- | :--- | :--- |
| 2026-12-26 | Bootstrap | — | 完成 M0 冷启动立项与全套 `v0.1` 契约/Spec 草案，守卫 0 error / 0 warning；任务已交接给主控会话待命，并补录 [立项思考与 Skill 演进调研](research/2026-12-26-context-as-infra-thinking-and-skill-evolution.md)。 | 用户在主控会话拍板 `v0.1` Spec 后提交 M0 基线并启动 M1。 |
