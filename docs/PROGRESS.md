# PROGRESS — 项目驾驶舱与活跃进度看板

> **用途**：纯 Markdown 版人类监工首页 + 跨会话/跨 Harness 实时总览看板。
> **冷热分离纪律**：受 `scripts/check-docs-and-layout.py` 机械守卫（`≤ 300` 行、`≤ 16 KiB`、单行 `≤ 600` B；满 80% 触发 Mode C-1 归档折叠）；未验证严禁标 `DONE`。

## 驾驶舱速览（10 秒看清全局）
- **当前版本与运行态**：`v0.1`（`main` · 最新提交 `0811a60`）· **M0–M4 全部完成并实测通过**（零 CGO 单二进制 `keystone` 覆盖 `init`/`check`/`serve`/`build`，12 份内嵌模板原版回归，`skills/keystone/` 已以 `git subtree` 承接 `repo-contracts-guard@6a44720` 全部 12 条历史并由 `~/.cc-switch/skills/keystone` 反向软链指向），**等待用户终验 `v0.1` 并拍板安装切换**
- **正在进行（AI 在干啥）**：已完成 M4 全部实现、3 轮独立只读 Subagent 审查、Mode C-2 规格合入、四仓只读对拍（66,978 项 0 改动）与空白仓全流程 E2E，进入 `m4_user_accept_and_install_gate`
- **等我介入（待拍板 / 待验收）**：**`v0.1` 终验与本机安装门控**——① 审阅 12 份原版回归模板与 `skills/keystone/SKILL.md` diff 并终验 `v0.1`；② 拍板是否及往何处安装 `/tmp/keystone` 至 PATH；③ 拍板本机全局 Skill `keystone` 激活方式（与旧 `repo-contracts-guard` 并存/切换/暂放仓内）
- **全景快捷入口**：[宪章 CORE](CORE.md) · [架构 ARCHITECTURE](ARCHITECTURE.md) · [想法收件箱 IDEAS](IDEAS.md) · [M4 归档单](archive/m4-keystone-and-skill.md) · [v0.1 基线 Spec](specs/v0.1-context-infra-spec.md) · [M3 历史 Spec](archive/v0.1-m3-check-init-spec.md) · [接口契约](INTERFACE_CONTRACTS.md) · [ADR 索引](adr/README.md) · [全仓索引 TREE](TREE.md)

---

## 1. 项目定位与已实测环境事实
- **目标**：打造克制的单仓工程记忆专属伴生文档框架（Go 单二进制 `keystone` + 统一升级后的 Agent Skill `skills/keystone/`），实现“人读网站，Agent 读 Markdown”。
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
| M3：Go 原生 `check` 守卫 + `init` 骨架 | `DONE` | `c0f08ae`、`2fd6cfd`、`54e4794` | 35+1 规则原生 `check`/Stop Hook + 15 项零 Python 骨架 `init`（`guard` 99.6% / `scaffold` 95.0% / `cmd` 93.3%、10 MB 零 CGO 单二进制、四仓 66,931 外部项 0 改动双轨对拍全绿、空白仓 `init→check→dev` 一次全绿，归档见 [m3-check-and-init.md](archive/m3-check-and-init.md)） |
| M4：`keystone` 统一命名、原版模板回归与统一 Skill 封板 | `DONE` | `0093060`、`6107c60`、`d007f1f`、`0811a60` | 统一 CLI 为 `keystone`（`init`/`check`/`serve`/`build`、`.keystone-site`）、12 份模板手术刀式回归并迁出钩子至 `references/hooks-setup.md`、`skills/keystone/` 经 `git subtree` 承接老 12 条历史并由 `~/.cc-switch/skills/keystone` 反向软链单份指向、Mode C-2 规格合入、四仓 66,978 外部项 0 改动对拍与空白仓 E2E 全绿（归档见 [m4-keystone-and-skill.md](archive/m4-keystone-and-skill.md)） |

---

## 3. 当前活跃执行区（热区 — 结项走 Mode C-1 原文迁 `docs/archive/` 并折叠进 §2）

### 当前无活跃执行任务
- M0–M4 全部交付并完成 Mode C-1 / C-2 归档（[m4-keystone-and-skill.md](archive/m4-keystone-and-skill.md) · [v0.1-m3-check-init-spec.md](archive/v0.1-m3-check-init-spec.md)）；等待用户在 `m4_user_accept_and_install_gate` 终验 `v0.1` 并拍板本机 `/tmp/keystone` PATH 安装与全局 Skill 切换方式。

---

## 4. 最近会话交接日志（滚动保留近 8 条；历史归档见 `docs/archive/`，折叠前完整快照可查 `git show <sha>:docs/PROGRESS.md`）

| 日期 | 会话 | Commit | 事项与验证证据 | 交接建议 |
| :--- | :--- | :--- | :--- | :--- |
| 2026-12-26 | Bootstrap | `aac2fab` | 完成 M0 冷启动立项、与 Claude Code 方案对齐（三仓实测冷区规则 0 误报）、用户拍板 5 项决策并提交 M0 初始基线，`check-docs-and-layout.py` 0 error / 0 warning。 | 立即派发 `m1_style_proto` 给 Claude Code，完成后总控初核文案并交用户审阅风格。 |
| 2026-12-26 | AGY + Claude | `0ef0602` | 完成 M1 视觉样稿 v2（24 页 0 外网、9 短词 Tab 状态表、分组里程碑卡与独立任务详情），总控文案终审与用户拍板通过并冻结契约，清理 `docs/ui/` 防内部内容入库。 | 立即派发 `m1_go_backend` 给 Claude Code 启动 Go 底座编码，完工后送 Codex 审查。 |
| 2026-12-26 | AGY + Claude + Codex | `72bf9dd` | 完成 M1 Go 后端底座与 Codex 6 轮深度审查（`B-1`–`B-31` 全部 31 项清零，0 P0/P1/P2），全量 `-race` 与文档守卫全绿，同步 `TREE.md`/`INTERFACE_CONTRACTS.md`/`ARCHITECTURE.md`。 | 立即派发 `m1_frontend_render` 给 Claude Code 嵌入冻结样式、交互 JS 与本地 `mermaid@11.17.2`。 |
| 2026-12-27 | AGY + Claude + Codex | `3bd9986` | **M1 验收结项**：完成 `internal/assets` 与正式界面/Mermaid/SSE 集成及 Codex 6 轮审查（`F-1`–`F-26` 全清），去符号表单二进制 9.8 MB，双仓（28/25）真实 Chrome 截图、0 外网、0 报错与只读哈希校验全过，勾选 DoD-1/2。 | 立即派发 `m2_search_and_build` 给 Claude Code 启动 M2（本地秒搜 + `build` 离线导出）。 |
| 2026-12-27 | AGY + Claude + Codex | `83824b9` | **M2 验收结项**：完成 `_ci/search-index.js` 分层秒搜、搜索浮层分批加载、`build --out` 原子对换与 `openDir`/`go/types` 写盘守卫（Codex 5 轮 `M2-1`–`M2-29` 全清，覆盖率 cmd 91.3% / render 98.0%），9.9 MB 单二进制双仓 6 场景 Chrome 实测（含根 HTTP/子路径/`file://`）与只读哈希全绿，勾选 DoD-3/4。 | 进入 `m2_user_accept_and_m3_gate`，请用户实测伴生站并拍板是否启动 M3/M4。 |
| 2026-12-27 | AGY + Claude + Codex | `54e4794` | **M3 验收结项**（含 `c0f08ae`、`2fd6cfd`）：实现 `internal/guard`（35+1 规则、Stop Hook、36/36 对拍全过、99.6%）与 `internal/scaffold`（15 项骨架、`init` 防误删、95.0%）；10 MB 单二进制四仓只读对拍（66,931 项 0 改动）与空白仓 `init→check→dev` 全绿，勾选 DoD-5 并归档。 | 进入 `m3_user_accept_and_m4_gate`，请用户终验 M3 并拍板 M4。 |
| 2026-12-28 | AGY + Subagents | `0811a60` | **M4 封板与单仓收口**（含 `0093060`、`6107c60`、`d007f1f`）：统一 `keystone`/`serve`/`.keystone-site`、模板与 Skill 手术刀精修、钩子迁 `hooks-setup.md`、`git subtree` 承接 12 条老历史并建 `~/.cc-switch/skills/keystone` 反向软链、Mode C-2 规格合入（4 轮审查 0 遗留）；7 包 `-race` 与四仓 66,978 项 0 改动全绿，勾 DoD-6。 | 请拍板 `/tmp/keystone` 本机安装与 `~/.gemini/config/skills/keystone` 启用。 |
