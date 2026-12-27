# PROGRESS — 项目驾驶舱与活跃进度看板

> **用途**：纯 Markdown 版人类监工首页 + 跨会话/跨 Harness 实时总览看板。
> **冷热分离纪律**：受 `scripts/check-docs-and-layout.py` 机械守卫（`≤ 300` 行、`≤ 16 KiB`、单行 `≤ 600` B；满 80% 触发 Mode C-1 归档折叠）；未验证严禁标 `DONE`。

## 驾驶舱速览（10 秒看清全局）
- **当前版本与运行态**：`v0.1`（`main` · 最新代码提交 `83824b9`）· **M0–M2 伴生站已获用户终验通过**（任务 `fm_b0ad9175d51b` 结案），正式启动 **M3（Go 原生 `check` 守卫 + `init` 冷启动骨架）**
- **正在进行（AI 在干啥）**：协作任务 `fm_c92031c17904` 已完成 `m3_align_spec` 并落盘 [M3 增量 Spec](specs/v0.1-m3-check-init-spec.md) 与契约 §5，正在推进 **M3-A（`m3a_guard_core`）**——Claude Code 新会话实现 `internal/guard` 底座、配置解析与基础守卫，完工后送 Codex 聚焦审查
- **等我介入（待拍板 / 待验收）**：暂无阻塞项；M3 按 M3-A → M3-B → M3-C 三对小步自动推进，完成后进入 `m3_user_accept_and_m4_gate` 请你终验并拍板 M4
- **全景快捷入口**：[宪章 CORE](CORE.md) · [架构 ARCHITECTURE](ARCHITECTURE.md) · [想法收件箱 IDEAS](IDEAS.md) · [M3 任务单](tasks/m3-check-and-init.md) · [v0.1 基线 Spec](specs/v0.1-context-infra-spec.md) · [M3 增量 Spec](specs/v0.1-m3-check-init-spec.md) · [接口契约](INTERFACE_CONTRACTS.md) · [ADR 索引](adr/README.md) · [全仓索引 TREE](TREE.md)

---

## 1. 项目定位与已实测环境事实
- **目标**：打造克制的单仓工程记忆专属伴生文档框架（Go 单二进制 `context-infra` + 统一升级后的 Agent Skill），实现“人读网站，Agent 读 Markdown”。
- **工具链与运行环境**：macOS (`darwin/arm64`) · Go `1.24.13` (`/opt/homebrew/opt/go@1.24/bin/go`) · Git `2.49.0` · Python 3（运行 Day-0 守卫脚本）。
- **已授权外部依赖**：`github.com/yuin/goldmark` `v1.8.8`（纯 Go 零传递依赖、MIT）· `mermaid@11.17.2`（MIT，仓内仅存 `.gz` + LICENSE + SHA-256 单测校验）。
- **首批只读狗粮仓**：本仓 `28.context_infra` 与现网主力仓 `25.agent_bridge`（严格只读验证，运行前后比对文件哈希，绝不改动对方文件）。

---

## 2. 里程碑总览（始终保留全项目各阶段总览态）

| 里程碑 | 状态 | 关键提交 | 验收摘要 / 冷归档 |
| :--- | :---: | :--- | :--- |
| M0：项目初始化与契约定稿 | `DONE` | `aac2fab` | 目录契约、宪章、与 Claude Code 对齐并经用户拍板的 `v0.1` Spec/契约/架构（三仓验证冷区规则 0 误报）、Day-0 守卫全绿 |
| M1：前端风格拍板 + Go 底座 + `dev` 伴生站 | `DONE` | `0ef0602`、`72bf9dd`、`3bd9986` | v2 风格冻结 + Go 底座（Codex 6 轮 `B-1`–`B-31` 全清）+ 嵌入式前端与本地 Mermaid（Codex 6 轮 `F-1`–`F-26` 全清）+ 9.8 MB 单二进制双仓 Chrome 截图与只读哈希实测全绿 |
| M2：本地秒搜 + `build` 离线静态导出 | `DONE` | `83824b9` | `_ci/search-index.js` 5 档分层秒搜 + `build --out` 原子对换防误删（Codex 5 轮 `M2-1`–`M2-29` 全清、9.9 MB 单二进制、双仓 `dev`/根 HTTP/子路径/`file://` 6 场景 Chrome 截图与只读哈希全绿） |
| M3：Go 原生 `check` 守卫 + `init` 骨架 | `IN_PROGRESS` | — | 9 节点小步拆解已拍板（M3-A 基础守卫 → M3-B 状态同步与 Stop Hook → M3-C `init` 骨架，详单见 [m3-check-and-init.md](tasks/m3-check-and-init.md)） |
| M4：统一 Skill 收口与端到端狗粮验收 | `PENDING` | — | **门控待定**：随 M3 拍板后启动（`skills/context-infra/` 承接升级 `repo-contracts-guard`） |

---

## 3. 当前活跃执行区（热区 — 结项走 Mode C-1 原文迁 `docs/archive/` 并折叠进 §2）

### M3 活跃任务（协作任务 `fm_c92031c17904`，详见 [docs/tasks/m3-check-and-init.md](tasks/m3-check-and-init.md)）
- **M3 原生守卫与冷启动**（M3-A 进行中）：`m3_align_spec` ✅ → 正在执行 M3-A（`internal/guard` 配置/布局/TREE/断链/预算 + Codex 审查）→ 后续 M3-B（状态同步/`check` CLI/Stop Hook + 审查）→ M3-C（`internal/scaffold`/`init` + 审查）→ `m3_verify`（四仓对拍）→ `m3_user_accept_and_m4_gate`。

---

## 4. 最近会话交接日志（滚动保留近 8 条；历史归档见 `docs/archive/`，折叠前完整快照可查 `git show <sha>:docs/PROGRESS.md`）

| 日期 | 会话 | Commit | 事项与验证证据 | 交接建议 |
| :--- | :--- | :--- | :--- | :--- |
| 2026-12-26 | Bootstrap | `aac2fab` | 完成 M0 冷启动立项、与 Claude Code 方案对齐（三仓实测冷区规则 0 误报）、用户拍板 5 项决策并提交 M0 初始基线，`check-docs-and-layout.py` 0 error / 0 warning。 | 立即派发 `m1_style_proto` 给 Claude Code，完成后总控初核文案并交用户审阅风格。 |
| 2026-12-26 | AGY + Claude | `0ef0602` | 完成 M1 视觉样稿 v2（24 页 0 外网、9 短词 Tab 状态表、分组里程碑卡与独立任务详情），总控文案终审与用户拍板通过并冻结契约，清理 `docs/ui/` 防内部内容入库。 | 立即派发 `m1_go_backend` 给 Claude Code 启动 Go 底座编码，完工后送 Codex 审查。 |
| 2026-12-26 | AGY + Claude + Codex | `72bf9dd` | 完成 M1 Go 后端底座与 Codex 6 轮深度审查（`B-1`–`B-31` 全部 31 项清零，0 P0/P1/P2），全量 `-race` 与文档守卫全绿，同步 `TREE.md`/`INTERFACE_CONTRACTS.md`/`ARCHITECTURE.md`。 | 立即派发 `m1_frontend_render` 给 Claude Code 嵌入冻结样式、交互 JS 与本地 `mermaid@11.17.2`。 |
| 2026-12-27 | AGY + Claude + Codex | `3bd9986` | **M1 验收结项**：完成 `internal/assets` 与正式界面/Mermaid/SSE 集成及 Codex 6 轮审查（`F-1`–`F-26` 全清），去符号表单二进制 9.8 MB，双仓（28/25）真实 Chrome 截图、0 外网、0 报错与只读哈希校验全过，勾选 DoD-1/2。 | 立即派发 `m2_search_and_build` 给 Claude Code 启动 M2（本地秒搜 + `build` 离线导出）。 |
| 2026-12-27 | AGY + Claude + Codex | `83824b9` | **M2 验收结项**：完成 `_ci/search-index.js` 分层秒搜、搜索浮层分批加载、`build --out` 原子对换与 `openDir`/`go/types` 写盘守卫（Codex 5 轮 `M2-1`–`M2-29` 全清，覆盖率 cmd 91.3% / render 98.0%），9.9 MB 单二进制双仓 6 场景 Chrome 实测（含根 HTTP/子路径/`file://`）与只读哈希全绿，勾选 DoD-3/4。 | 进入 `m2_user_accept_and_m3_gate`，请用户实测伴生站并拍板是否启动 M3/M4。 |
