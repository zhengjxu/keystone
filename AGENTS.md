# context_infra — 跨会话 / 跨 Harness 开发入口

> 共用入口：`CLAUDE.md`、`GEMINI.md` 软链至此。

## 1. 渐进式披露路由（L0 必读 → L1 扫地图 → L2 命中加载，拒绝开局全量灌入）
- **L0 · 每次会话必读**：本文件 + [docs/CORE.md](docs/CORE.md)（项目宪章：使命愿景、克制边界、价值观优先级、长期非目标与人机裁决归属）。
- **L1 · 接手任务先扫驾驶舱与索引**：
  1. [docs/PROGRESS.md](docs/PROGRESS.md) — 人类驾驶舱首页（顶部 10 秒看清当前态 / 待人工拍板与验收项 + 全局里程碑 + 活跃区 + 近 8 条交接）。
  2. [docs/TREE.md](docs/TREE.md) — 全仓双向校验索引地图（由热到冷，先扫检索导向一句话摘要，再按需加载全文）。
  3. 专题单表索引（按需扫表）：[docs/IDEAS.md](docs/IDEAS.md)（想法收件箱）· [docs/adr/README.md](docs/adr/README.md)（架构决策索引）。
- **L2 · 按任务命中后加载全文**：
  - 改 CLI 命令、目录扫描约定、`.docguard.json` 兼容或导出产物契约前必读：[docs/INTERFACE_CONTRACTS.md](docs/INTERFACE_CONTRACTS.md)（无变更台账、无抄码）；
  - 动 Go 模块拓扑、嵌入式前端或数据流时读：[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)（纯技术架构蓝图）；
  - 开发 / 验收按索引打开命中的单篇：[v0.1 基线 Spec](docs/specs/v0.1-context-infra-spec.md) / 增量专项 Spec · [验收与运维手册](docs/runbook/acceptance.md) · 活跃任务单；
  - *无损冷归档区*：`docs/research/`、`docs/archive/` 及 `Superseded` ADR **永不默认加载**，仅回溯核查时按索引查阅。

## 2. 自动化门禁（机械守卫优先于文字记忆）
- 文档与目录守卫：`python3 scripts/check-docs-and-layout.py`（与原生 `keystone check` 双轨校验）；
- Go 构建与测试（M1 建置 `go.mod` 后生效）：`go vet ./... && go test -race ./...`；
- 可选钩子：`./scripts/install-git-hooks.sh`（提交前）· `./scripts/install-agent-hooks.sh`（会话结束前 `Stop` 拦截）。

## 3. 自动化无法替代的工程判断与经验沉淀
- **`Spec-Anchored`（规格锚定）与单一索引红线**：**无论代码开发、配置调整、调研分析、测试验证、发布运维还是外部文档归档，均无例外遵守“文档先行 → 实施验证 → 回刷文档”与“每类内容只有一个去处”**——
  - **先锚定再动手，改完必回刷**：新功能、行为/故障语义变更、跨模块/架构重构、调研分析或重大验证/发布 SOP 变更前，先在对应受管文档落锚点（`docs/specs/` 增量 Spec 优先、`INTERFACE_CONTRACTS.md`、`ARCHITECTURE.md`、`docs/adr/NNNN-*.md`、`docs/runbook/`、`docs/research/`、`docs/tasks/`，目录/文件变动同步 `TREE.md`），再写代码或跑实验，完成后回刷对应受管文档与 §4.3 状态面；
  - **轻量豁免**：只读问答、常规单次跑测，以及不改既定 Spec 行为/故障语义与契约的 Bug 纠偏修复、1 行微修或纯内部重构免造新 Spec（仍须核验既有契约并补测试；若涉及目录、权威源码路径或模块边界，照常同步 `TREE.md`/`INTERFACE_CONTRACTS.md`/`ARCHITECTURE.md`）；
  - **严格分栏与单一索引**：新增或迁移文档禁平铺 `docs/` 一级目录（6 份受管文件除外）或自造野目录；调研与外部原件入 `docs/research/`；瞬时想法与非本轮遗留追加 1 行至 `docs/IDEAS.md`（`inbox` 人机可录，终态由人拍板）；全部文件登记 `docs/TREE.md` 并附检索导向一句话摘要；**`README.md` 面向人类做项目简介与顶层导航，严禁充当逐文件清单**。
- **小步串行、先核 Spec 与实时刷新**：
  - 大任务拆小步串行推进，派活带可执行 DoD；验收先逐条核对 Spec 功能达成与强断言测试覆盖，再看测试绿灯与实测截图；
  - 长任务、疑难排查或全自主运行每完一小步/切换上下文前，实时刷新活跃过程文档（`docs/tasks/` 或 `PROGRESS.md` §3，严禁把施工过程日志写入 Spec），阶段变化或遇阻塞/待人工介入同步刷新 `docs/PROGRESS.md` 顶部「驾驶舱速览」。
- **同类通查与三层防复发沉淀**：指出一处遗漏立即通查同类；纠错或踩坑按三层闭环——**① 改类型/结构 → ② 补机械守卫测试与脱敏夹具（报错写清改法）→ ③ 必须落文字时精准分流（事实/决策/架构/规格/排障入 Contract/ADR/Architecture/Spec/Runbook ＞ 跨仓判断才入本文件 ＞ 过程细节入热区并结项冷归档至 `docs/archive/` 与 Git）**。
- **`context_infra` 特有红线**：
  - **源仓库纯 Markdown 零侵入**：绝不要求目标仓库添加 YAML Frontmatter、`_index.md` 或私有 Markdown 语法；
  - **零外网 CDN 与离线可用**：渲染产物与伴生站所有 CSS/JS/图标/图表渲染资产必须全本地内嵌，禁止运行时拉取外部 CDN；
  - **只读扫描安全边界**：`serve`、`build`（源仓侧）与 `check` 对目标仓库内容严格只读，绝不回写或污染目标仓库的源文档；用 `25.agent_bridge` 等真实仓做狗粮验证时严禁改动对方仓库任何文件。

## 4. 会话结束前交接
1. **无论本次是否执行 `git commit`**，只要改动了任何文档、目录、`README.md` 或脚本，结束回复前必须运行 `python3 scripts/check-docs-and-layout.py` 与 `keystone check`（有 Go 代码改动时同时跑 `go vet ./... && go test -race ./...`）确保 0 error / 0 warning；
2. **需要提交时**，按任务粒度做原子 `git commit`（先提交代码/守卫拿到真实短 SHA，再更新看板，禁留 `见提交` / `TBD` 占位符）；
3. **全状态面收口（6 项核对）**：更新 [docs/PROGRESS.md](docs/PROGRESS.md)（顶部驾驶舱速览、里程碑态与近 8 条交接，未验证严禁标 `DONE`），并同步核对本次触及的活跃任务单、`docs/IDEAS.md`、活跃 Spec（状态标与 DoD）、`docs/adr/README.md`（含旧 ADR `Superseded` 双向标记）与 `docs/TREE.md`（版本号与状态列）；
4. **冷归档与合入**：Milestone / 活跃任务单结项即走 Mode C-1 原文迁 `docs/archive/`；活跃 Spec 达合并门槛（大版本收口 / 活跃 Spec `> 4` 份 / 互相覆盖）即走 Mode C-2 合入基线并归档原文，同步更新全仓入链。
