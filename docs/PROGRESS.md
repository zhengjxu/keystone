# PROGRESS — 项目驾驶舱与活跃进度看板

> **用途**：纯 Markdown 版人类监工首页 + 跨会话/跨 Harness 实时总览看板。
> **冷热分离纪律**：受 `scripts/check-docs-and-layout.py` 机械守卫（`≤ 300` 行、`≤ 16 KiB`、单行 `≤ 600` B；满 80% 触发 Mode C-1 归档折叠）；未验证严禁标 `DONE`。

## 驾驶舱速览（10 秒看清全局）
- **当前版本与运行态**：`v0.1`（`main` · 最新提交 `72bf9dd`）· M1 Go 后端底座与 Codex 6 轮深度审查全部通过，进入 **M1 前端与渲染集成**
- **正在进行（AI 在干啥）**：协作任务 `fm_b0ad9175d51b` 进入 **`m1_frontend_render`** — Claude Code 落盘 `internal/assets`（`go:embed` 冻结样式/交互 JS/gzipped `mermaid@11.17.2` + LICENSE + SHA-256 校验）与正式模板（SVG sprite、SSE 热刷新与页内重建失败条），完工后总控核文案并送 Codex 审查
- **等我介入（待拍板 / 待验收）**：暂无阻塞项；M1 前端编码、Codex 审查与总控双仓实测均在自主推进闭环内，M2 伴生站验收后再请人工终验与拍板 M3
- **全景快捷入口**：[宪章 CORE](CORE.md) · [架构 ARCHITECTURE](ARCHITECTURE.md) · [想法收件箱 IDEAS](IDEAS.md) · [v0.1 基线 Spec](specs/v0.1-context-infra-spec.md) · [接口契约](INTERFACE_CONTRACTS.md) · [ADR 索引](adr/README.md) · [全仓索引 TREE](TREE.md)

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
| M1：前端风格拍板 + Go 底座 + `dev` 伴生站 | `IN_PROGRESS` | — | 视觉风格样稿（`docs/ui/`）→ 人工拍板 → Go 底座（`model`/`render` 裸渲染/`server` 500ms 轮询）→ 正式前端与本地 Mermaid → Codex 审查 + 双仓真机验收 |
| M2：本地秒搜 + `build` 离线静态导出 | `PENDING` | — | `_ci/search-index.js` 全文子串分层检索、`build --out` 必填防误删导出，支持根路径 HTTP / 子路径 HTTP / `file://` 双击打开 |
| M3：Go 原生 `check` 守卫 + `init` 骨架 | `PENDING` | — | **门控待定**：待 M2 伴生站实测验收后由用户拍板是否启动 |
| M4：统一 Skill 收口与端到端狗粮验收 | `PENDING` | — | **门控待定**：随 M3 拍板后启动（`skills/context-infra/` 承接升级 `repo-contracts-guard`） |

---

## 3. 当前活跃执行区（热区 — 结项走 Mode C-1 原文迁 `docs/archive/` 并折叠进 §2）

### M1 执行清单（协作任务 `fm_b0ad9175d51b`）
- [x] `m1_style_proto` + `m1_style_user_review`（`0ef0602`）：M1 样稿 v2（9 短词 Tab 总览表、聚焦左栏、分组里程碑卡、独立任务详情页与 `file://` CSP 实测）经总控文案终审与用户拍板冻结，临时样稿不入库防隐私泄露。
- [x] `m1_go_backend` + `m1_backend_review`（`72bf9dd`）：Go 底座（`cmd/context-infra`、`internal/model`、`internal/render`、`internal/server`）完成 6 轮 Codex 深度审查，31 项问题（`B-1`–`B-31`）全数闭合，全量 `-race` 测试覆盖率 `83.5%–98.6%`。
- [ ] `m1_frontend_render` + `m1_frontend_review` + `m1_verify`：嵌入已拍板风格与本地 `mermaid@11.17.2`，Codex 审查闭合，总控文案复核 + 双仓浏览器实测截图并打 M1 原子 commit。

---

## 4. 最近会话交接日志（滚动保留近 8 条；历史归档见 `docs/archive/`，折叠前完整快照可查 `git show <sha>:docs/PROGRESS.md`）

| 日期 | 会话 | Commit | 事项与验证证据 | 交接建议 |
| :--- | :--- | :--- | :--- | :--- |
| 2026-12-26 | Bootstrap | `aac2fab` | 完成 M0 冷启动立项、与 Claude Code 方案对齐（三仓实测冷区规则 0 误报）、用户拍板 5 项决策并提交 M0 初始基线，`check-docs-and-layout.py` 0 error / 0 warning。 | 立即派发 `m1_style_proto` 给 Claude Code，完成后总控初核文案并交用户审阅风格。 |
| 2026-12-26 | AGY + Claude | `0ef0602` | 完成 M1 视觉样稿 v2（24 页 0 外网、9 短词 Tab 状态表、分组里程碑卡与独立任务详情），总控文案终审与用户拍板通过并冻结契约，清理 `docs/ui/` 防内部内容入库。 | 立即派发 `m1_go_backend` 给 Claude Code 启动 Go 底座编码，完工后送 Codex 审查。 |
| 2026-12-26 | AGY + Claude + Codex | `72bf9dd` | 完成 M1 Go 后端底座与 Codex 6 轮深度审查（`B-1`–`B-31` 全部 31 项清零，0 P0/P1/P2），全量 `-race` 与文档守卫全绿，同步 `TREE.md`/`INTERFACE_CONTRACTS.md`/`ARCHITECTURE.md`。 | 立即派发 `m1_frontend_render` 给 Claude Code 嵌入冻结样式、交互 JS 与本地 `mermaid@11.17.2`。 |
