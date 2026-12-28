# TREE — 全仓索引地图、渐进披露入口与模块边界契约

> **当前现行最新版本**：**`v0.1`**（`main` 分支 · M0–M4 全部终验封板，品牌与 CLI 统一为 `keystone`）  
> **机械双向守卫**：本文件由 `scripts/check-docs-and-layout.py` 强制双向校验——无论任何任务场景，新增、迁移或删除任何文档、脚本、资源或源码子系统必须同步更新本索引；**`README.md` 不得重复维护逐文件清单**。  
> **渐进式披露索引规范**：本文件即仓库版 `llms.txt`——从热到冷分区排布，**每条摘要写清“何时该读 / 核心职责或结论”**，让 Agent 扫表即定位、按需加载全文。

---

## 1. 文档权威索引（由热到冷分层，`docs/` 最大深度 2 层）

### 1.1 L0 必读与 L1 驾驶舱 / 索引地图（先看此处建立全景与检索路线）
| 路径 | 状态 | 何时阅读 / 核心职责（检索导向一句话摘要） |
| :--- | :---: | :--- |
| `AGENTS.md` | L0 · 必读 | 每次会话必读：执行手册、门禁命令、零侵入/零 CDN 红线与渐进披露路由（`CLAUDE.md`/`GEMINI.md` 软链至此，≤ 150 行 / ≤ 12 KiB） |
| `docs/CORE.md` | L0 · 必读 | 每次会话必读：项目宪章——自用提效使命、纯 Markdown 零侵入优先级、明确长期非目标与人机裁决归属（≤ 100 行 / ≤ 6 KiB） |
| `docs/PROGRESS.md` | L1 · 驾驶舱 | 接手任务或人工监工先看：顶部 10 秒速览当前阶段/待拍板项 + M0–M4 里程碑总览 + 活跃区 + 近 8 条交接（≤ 300 行 / ≤ 16 KiB） |
| `docs/TREE.md` | L1 · 总索引 | 找具体文档、源码子系统、脚本或归档前先扫本表（双向校验零漂移） |
| `docs/IDEAS.md` | L1 · 专题索引 | 捕获或评审非本轮延伸点子前先扫本表（`inbox` 人机可录，`go/parked/killed` 由人拍板） |
| `docs/adr/README.md` | L1 · 专题索引 | 做技术选型或质疑既有架构决定前先扫本表，再按需打开命中的 `docs/adr/NNNN-*.md`（只追加不改写） |

### 1.2 L2 按需现行契约、架构、规格、决策与运维手册（命中场景再加载全文）
| 路径 | 状态 | 何时阅读 / 核心职责（检索导向一句话摘要） |
| :--- | :---: | :--- |
| `docs/INTERFACE_CONTRACTS.md` | 现行 · 改接口必读 | 调整 `keystone`（`init`/`check`/`serve`/`build`）CLI 契约、纯 Markdown 解析规则、`.docguard.json` 兼容或静态导出不变量前必读 |
| `docs/ARCHITECTURE.md` | 现行 · 动架构时读 | 调整 Go 包拓扑、嵌入式前端资产、只读安全边界或数据流时读（纯技术架构蓝图） |
| `docs/specs/v0.1-context-infra-spec.md` | 现行基线 · 已拍板 | 开发或验收 `v0.1` 全部功能（F1–F6，已合入 M3 规格与 `keystone` 统一命名）与 DoD 时必读 |
| `docs/specs/v0.1-html-comments-spec.md` | 增量现行 · 基于 v0.1 | 调整或验收 Markdown HTML 注释 `<!-- ... -->` 静默剔除行为与边界时读 |
| `docs/runbook/acceptance.md` | 现行 · Ops | 执行本地门禁、安装双层钩子、双仓只读狗粮验收或发布前核查时读 |
| `README.md` | 现行 · 对外总览 | 面向人类读者的项目简介、设计理念与顶层导航（不限篇幅，不充当逐文件清单） |

#### 架构决策明细（`docs/adr/`，按 `docs/adr/README.md` 命中单篇加载）
| 路径 | 状态 | 何时阅读 / 核心决策结论 |
| :--- | :---: | :--- |
| `docs/adr/0001-go-single-binary-zero-frontmatter-companion-site.md` | Accepted | 质疑技术栈、Hugo/OINK 借壳方案或零 Frontmatter 原则时读：采用 Go 单二进制 + `go:embed` 轻量自实现 |
| `docs/adr/0002-unified-skill-absorbing-repo-contracts-guard.md` | Accepted | 规划 Skill 形态与本机迁移边界时读：合并为单一 Skill 承接升级 `repo-contracts-guard`，不并存两套 |

### 1.3 活跃并行单项与 AI 自主运行笔记（按需启用，仅登记实际文件）
- 遇到多线并行、大阶段推进或疑难排查时，按 `docs/tasks/<topic>.md` 扁平落盘并实时刷新，结项走 Mode C-1 原文迁入 `docs/archive/<topic>.md` 并更新全仓入链（当前无活跃单项）。

### 1.4 调研与无损冷归档区（永不默认加载，仅回溯核查时按索引查阅）
- 后续外部调研、技术对比与原件统一落盘于 `docs/research/<date>-<topic>.md`；已结项执行详单与已合入历史增量 Spec 扁平原文归档至 `docs/archive/<file>.md`，豁免体积上限且强检 0 断链。

| 路径 | 状态 | 摘要（何时回溯 / 核心结论或归档范围） |
| :--- | :---: | :--- |
| `docs/archive/m4-keystone-and-skill.md` | `[历史归档 · M4 结项]` | 回溯 M4（`keystone` 统一命名、12 份原版模板回归、`skills/keystone/`、Mode C-2 规格合入与 `v0.1` 封板实证）时读 |
| `docs/archive/m3-check-and-init.md` | `[历史归档 · M3 结项]` | 回溯 M3（Go 原生 `check` 守卫与 `init` 冷启动骨架）9 节点推进记录、审查收口与四仓只读对拍实证时读 |
| `docs/archive/v0.1-m3-check-init-spec.md` | `[已合入 v0.1 · Spec]` | 回溯 M3 增量规格全文（35+1 规则、RE2/仓外链接例外、Stop Hook、15 项骨架与 Python 偏离对照表，已按 Mode C-2 合入 `v0.1` 基线）时读 |
| `docs/research/2026-12-26-context-as-infra-thinking-and-skill-evolution.md` | `[技术调研]` | 回溯立项缘起、三次关键产品纠偏、`repo-contracts-guard` 升级与 A/B 实测（`-54.4%` md / `-77.6%` 总读入）及 OINK 路线对比时读 |

---

## 2. 仓库顶层、脚本与 Go 源码子系统索引

最大目录深度与受管目录约束（由 `scripts/check-docs-and-layout.py` 守卫）：
- `docs/` 最大深度 **2 层**（`docs/<subdir>/<file>`），路径禁含空格；
- `docs/` 一级目录仅允许 6 份受管核心文档，其余文档一律落入受管子目录。

| 路径 | 职责说明 |
| :--- | :--- |
| `.gitignore` | 拦截 Go 构建产物、伴生站输出目录、临时文件、本地库、敏感配置与可选本地钩子 |
| `.docguard.json` | 仓库级文档守卫覆盖配置（预登记 Go 与 Skill 源码根、保持 `README.md` 面向人类无长度硬截断） |
| `CLAUDE.md` / `GEMINI.md` | 软链至 `AGENTS.md`，供 Claude Code 与 Antigravity 自动发现 |
| `go.mod` / `go.sum` | Go 1.24 模块清单（唯一三方依赖 `github.com/yuin/goldmark v1.8.8`，纯 Go 零 CGO） |
| `scripts/check-docs-and-layout.py` | Day-0 零依赖文档结构、0 断链、`TREE.md` 双向同步与预算守卫（与原生 `keystone check` 双轨校验） |
| `scripts/install-git-hooks.sh` | 可选本机 Git `pre-commit` 钩子安装器 |
| `scripts/install-agent-hooks.sh` | 可选工作区 Agent `Stop` 钩子安装器（覆盖非提交回合，支持 Antigravity / Claude Code） |
| `cmd/` | 可执行命令根目录（含主 CLI 入口 `cmd/keystone/`） |
| `cmd/keystone/` | `keystone` 主 CLI 入口、`serve`、`build`（原子对换与单段卸载）、`check`（CLI 与 Stop Hook）、`init`（冷启动骨架）、包依赖 DAG 与 `go/types` 写盘/子进程守卫及回归测试 |
| `internal/` | 私有核心包根目录（扫描、渲染、预览服务、内嵌资产、原生守卫与冷启动骨架） |
| `internal/assets/` | `go:embed` 静态前端资产包（仅导出 `var FS embed.FS`：亮暗 CSS、交互与 `ciSearch` 本地检索 JS、gzipped `mermaid@11.17.2` 与 MIT LICENSE，零外网） |
| `internal/guard/` | Go 原生文档与布局只读守卫引擎（全量 35+1 规则已落盘：`.docguard.json`、软链/布局/Git 追踪、`TREE.md` 双向、0 断链、预算、ADR/PROGRESS/tasks/specs/IDEAS/TREE 状态同步与 Python 双轨对拍；严禁写盘与联网） |
| `internal/model/` | 只读仓库扫描器（Go 1.24 `os.Root`）、共享 Goldmark AST 解析器（含 `ShownText`）、9 栏目/状态/驾驶舱与里程碑模型（严禁 HTML/renderer/`net/http`） |
| `internal/render/` | Goldmark HTML 渲染、GitHub 中文锚点、6 类链接分流、图片内容校验、统一 `路径 → 字节` 产物与 `_ci/search-index.js` 生成（`search.go`）及 Node 检索/浮层回归（`search_test.go`） |
| `internal/scaffold/` | 仓库冷启动骨架生成器（`go:embed` 13 份逐字回归 12-27 原版模板，`init` 整体预检后写入 12 份 Markdown、`.gitignore` 与两个指向 `AGENTS.md` 的软链；写盘集中收口在 `write.go`） |
| `internal/server/` | 本机回环 HTTP 预览服务、`Host` 头防重绑定、500ms 双快照轮询原子热替换与无订阅表 SSE 广播 |
| `skills/` | Agent Skill 根目录（内含统一 Skill `skills/keystone/`） |
| `skills/keystone/` | 统一 Agent Skill（`SKILL.md`、3 份按需模板与 3 份审计/守卫/钩子参考，承接升级 `repo-contracts-guard` 并接入 `keystone init/check/serve/build`，零 Python 守卫脚本） |

---

## 3. 模块依赖方向（DAG，已由 `cmd/keystone/main_test.go` `TestPackageBoundaries` 机械守死）

```text
  cmd/keystone (CLI) ──┬──▶ internal/server (Local HTTP & Live Reload，零 model/render 依赖)
                            ├──▶ internal/render (Markdown / HTML / Search) ──▶ internal/model (Read-Only Scanner + AST Parser)
                            │         └──▶ internal/assets (go:embed，已落盘)
                            ├──▶ internal/guard  (DocGuard Engine，已落盘)
                            └──▶ internal/scaffold (Repo Bootstrap，已落盘)
```

---

## 4. 入库与防腐化红线
- 临时/运行期与敏感文件（`*.sqlite*`、`*.db`、`*.sock`、`*.tmp`、`*.log`、`.DS_Store`、`.env` 及除示例模板外的 `.env.*`）严禁入库；
- 根目录仅保留受管入口与构建清单文件；文档一律归档在 `docs/`，脚本一律归档在 `scripts/`。
