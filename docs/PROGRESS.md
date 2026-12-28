# PROGRESS — 项目驾驶舱与活跃进度看板

> **用途**：纯 Markdown 版人类监工首页 + 跨会话/跨 Harness 实时总览看板。
> **冷热分离纪律**：受 `scripts/check-docs-and-layout.py` 机械守卫（`≤ 300` 行、`≤ 16 KiB`、单行 `≤ 600` B；满 80% 触发 Mode C-1 归档折叠）；未验证严禁标 `DONE`。

## 驾驶舱速览（10 秒看清全局）
- **当前版本与运行态**：`v0.1`（`main` · 最新代码提交 `f6ef5d1`）· **M0–M4 全部终验封板**（`~/.local/bin/keystone` 已重编安装入 PATH，Antigravity / Claude Code / Codex 全局 Skill 已切换为 `keystone` 并单份指向本仓 `skills/keystone/`）
- **正在进行（AI 在干啥）**：`v0.1` 全部里程碑与增量修复已验收结项，当前无进行中开发任务
- **等我介入（待拍板 / 待验收）**：暂无（后续增强点子按需从 [IDEAS.md](IDEAS.md) 拍板 `go` 启动 `v0.2`）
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
| M0：项目初始化与契约定稿 | `DONE` | `3874220` | 目录契约、宪章、与 Claude Code 对齐并经用户拍板的 `v0.1` Spec/契约/架构（三仓验证冷区规则 0 误报）、Day-0 守卫全绿 |
| M1：前端风格拍板 + Go 底座 + `dev` 伴生站 | `DONE` | `1f35d75`、`7461e53`、`29af361` | v2 风格冻结 + Go 底座（Codex 6 轮 `B-1`–`B-31` 全清）+ 嵌入式前端与本地 Mermaid（Codex 6 轮 `F-1`–`F-26` 全清）+ 9.8 MB 单二进制双仓 Chrome 截图与只读哈希实测全绿 |
| M2：本地秒搜 + `build` 离线静态导出 | `DONE` | `e9c41f2` | `_ci/search-index.js` 5 档分层秒搜 + `build --out` 原子对换防误删（Codex 5 轮 `M2-1`–`M2-29` 全清、9.9 MB 单二进制、双仓 `dev`/根 HTTP/子路径/`file://` 6 场景 Chrome 截图与只读哈希全绿） |
| M3：Go 原生 `check` 守卫 + `init` 骨架 | `DONE` | `70ebb91`、`78cd5b8`、`2a4b2f6` | 35+1 规则原生 `check`/Stop Hook + 15 项零 Python 骨架 `init`（`guard` 99.6% / `scaffold` 95.0% / `cmd` 93.3%、10 MB 零 CGO 单二进制、四仓 66,931 外部项 0 改动双轨对拍全绿、空白仓 `init→check→dev` 一次全绿，归档见 [m3-check-and-init.md](archive/m3-check-and-init.md)） |
| M4：`keystone` 统一命名、原版模板回归与统一 Skill 封板 | `DONE` | `b44fb47`、`c9238ad`、`cb8eee4`、`45b24c9` | 统一 CLI 为 `keystone`（`init`/`check`/`serve`/`build`、`.keystone-site`）、12 份模板手术刀式回归并迁出钩子至 `references/hooks-setup.md`、`skills/keystone/` 经 `git subtree` 承接老 12 条历史并由 `~/.cc-switch/skills/keystone` 反向软链单份指向、Mode C-2 规格合入、四仓 66,978 外部项 0 改动对拍与空白仓 E2E 全绿（归档见 [m4-keystone-and-skill.md](archive/m4-keystone-and-skill.md)） |

---

## 3. 当前活跃执行区（热区 — 结项走 Mode C-1 原文迁 `docs/archive/` 并折叠进 §2）

### 当前无活跃执行任务
- `v0.1`（M0–M4）与增量修复（[v0.1-html-comments-spec.md](specs/v0.1-html-comments-spec.md) · `b52fecd`）均已验收结项并重装 `~/.local/bin/keystone`（M4 归档见 [m4-keystone-and-skill.md](archive/m4-keystone-and-skill.md)）。

---

## 4. 最近会话交接日志（滚动保留近 8 条；历史归档见 `docs/archive/`，折叠前完整快照可查 `git show <sha>:docs/PROGRESS.md`）

| 日期 | 会话 | Commit | 事项与验证证据 | 交接建议 |
| :--- | :--- | :--- | :--- | :--- |
| 2026-12-27 | AGY + Claude + Codex | `29af361` | **M1 验收结项**：完成 `internal/assets` 与正式界面/Mermaid/SSE 集成及 Codex 6 轮审查（`F-1`–`F-26` 全清），去符号表单二进制 9.8 MB，双仓（28/25）真实 Chrome 截图、0 外网、0 报错与只读哈希校验全过，勾选 DoD-1/2。 | 立即派发 `m2_search_and_build` 给 Claude Code 启动 M2（本地秒搜 + `build` 离线导出）。 |
| 2026-12-27 | AGY + Claude + Codex | `e9c41f2` | **M2 验收结项**：完成 `_ci/search-index.js` 分层秒搜、搜索浮层分批加载、`build --out` 原子对换与 `openDir`/`go/types` 写盘守卫（Codex 5 轮 `M2-1`–`M2-29` 全清，覆盖率 cmd 91.3% / render 98.0%），9.9 MB 单二进制双仓 6 场景 Chrome 实测（含根 HTTP/子路径/`file://`）与只读哈希全绿，勾选 DoD-3/4。 | 进入 `m2_user_accept_and_m3_gate`，请用户实测伴生站并拍板是否启动 M3/M4。 |
| 2026-12-27 | AGY + Claude + Codex | `2a4b2f6` | **M3 验收结项**（含 `70ebb91`、`78cd5b8`）：实现 `internal/guard`（35+1 规则、Stop Hook、36/36 对拍全过、99.6%）与 `internal/scaffold`（15 项骨架、`init` 防误删、95.0%）；10 MB 单二进制四仓只读对拍（66,931 项 0 改动）与空白仓 `init→check→dev` 全绿，勾选 DoD-5 并归档。 | 进入 `m3_user_accept_and_m4_gate`，请用户终验 M3 并拍板 M4。 |
| 2026-12-28 | AGY + Subagents | `45b24c9` | **M4 与 `v0.1` 终验封板**（含 `b44fb47`、`c9238ad`、`cb8eee4`）：统一 `keystone`/`serve`/`.keystone-site`、模板与 Skill 手术刀精修、钩子迁 `hooks-setup.md`、`git subtree` 承接 12 条老历史、Mode C-2 合入（4 轮审查 0 遗留）；7 包 `-race` 与四仓 66,978 项 0 改动全绿，已完成 `~/.local/bin/keystone` 安装与全端 Skill 切换。 | `v0.1` 正式收口；后续按需从 `docs/IDEAS.md` 拍板启动 `v0.2`。 |
| 2026-12-28 | AGY | `b52fecd` | **Markdown HTML 注释静默剔除（`v0.1` 增量修复）**：`internal/model` 与 `internal/render` 识别并静默丢弃块级/行内 `<!-- ... -->` 注释（同步避开扫描与搜索索引，保留代码/转义/原文视图），7 包 `-race`、双轨守卫与 `README.html` 浏览器实测全绿并重装 `~/.local/bin/keystone`。 | 后续按需从 `docs/IDEAS.md` 拍板启动 `v0.2`（或大版本封板时按 Mode C-2 合入增量 Spec）。 |
| 2026-12-28 | AGY | `42e78f7` | **消除 `acceptance.md.tmpl` 对 Skill 路径的悬空依赖**：将 3 段最小钩子配置嵌回 `acceptance.md.tmpl` §2，`TestInitHookSnippets` 强断言与 `skills/keystone/references/hooks-setup.md` 零漂移并实测执行，7 包 `-race`、双轨守卫全绿并重装 `~/.local/bin/keystone`。 | 四仓只读与 Skill 演练收尾；按需推进 `v0.2`。 |
| 2026-12-28 | AGY | `33bd012` | **四仓 Skill 演练 P1 精准收口**：去掉 Antigravity 钩子 `--repo ..` 误拦截与 `pre-commit` 的 `exec` 截断、`scan.go` 兼容 `ADR-NNNN-*.md`、`SKILL.md` 补 1 句伴生站边界提示；7 包 `-race`、双仓真机复验（`25.agent_bridge` 根/子目录钩子 `{}`、`ole-alert-governance` 首页正常显 `ADR-0008`）与双轨守卫全绿并重装 `~/.local/bin/keystone`。 | `v0.1` 全部实测项收口；按需从 `docs/IDEAS.md` 拍板启动 `v0.2`。 |
| 2026-12-28 | AGY + Subagents | `b1d67da`、`94c7ad7`、`f6ef5d1` | **三路复测、Skill 精准修补与 GitHub 推送**：修 macOS `zsh` Claude 钩子 `--repo="..."`、`pre-commit` 用 `if` 隔离跳过，对齐 fail-open/退出码与 4 处「机械守卫」措辞，脱敏本机路径并改写全历史提交者为个人 GitHub 后推送至私有仓 `zhengjxu/keystone`。 | `v0.1` 已终验并推送 `zhengjxu/keystone`；后续按需从 `docs/IDEAS.md` 启动 `v0.2`。 |
