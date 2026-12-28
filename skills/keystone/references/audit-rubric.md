# 存量仓库审计与瘦身标准（Mode B 参考手册）

在执行 **Mode B（存量项目审计与机械化瘦身）** 时按本手册完成三分类盘点、用户 Review 门禁、契约基线对齐与改造前后实证汇报。

---

## 1. 三分类盘点标准

全量盘点仓库中所有 `.md`、规则文件（`AGENTS.md`、`CLAUDE.md`、`GEMINI.md`、`.cursorrules`、`.agents/rules/*`）及仓内技能文件，逐文件记录 `(路径, 行数, UTF-8 字节数)` 并将核心陈述归类：

| 类别 | 判定特征 | 处置动作 |
| :--- | :--- | :--- |
| **1. 重复代码 / 类型** | 大段抄写结构体/枚举/接口/SQL DDL、与真实磁盘易漂移的手工文件列表、重复复述源码里的默认值 | 删除抄写代码块，改为 1 行「权威源码路径映射表」；目录清单统一交给双向守卫的 `docs/TREE.md` |
| **2. 可机械强制执行** | 目录深度、禁入临时/敏感文件、模块依赖方向、禁用不安全 API/UI 写法、工具/RPC 跨端同步、0 断链、反流水账与看板体积 | **先**转化为编译器类型、Linter、原生架构测试或 `keystone check`（报错写清改法），**再**删掉冗余文字或浓缩为指向测试名的 1 句话 |
| **3. 不可简化判断 / 历史资产** | 项目宪章与长期非目标（`CORE`）、纯系统架构与数据流（`ARCHITECTURE`）、为什么选 A 否决 B（`ADR`）、外部宿主怪癖（`INTERFACE_CONTRACTS`）、产品规格与 DoD（基线 + 增量 `Spec`）、待评估想法（`IDEAS`）、竞品与技术调研（`research`）、已结项执行事实（`archive`）、可复用运维/验收 SOP（`runbook`）、无法机械化的执行纪律（`AGENTS.md`）、当前实时态（`PROGRESS.md` / `tasks`） | **L0/L1/L2 渐进式披露 + 静/热/冷分层留存**：`AGENTS.md` 与 `CORE.md` 为极薄 L0 必读；`PROGRESS.md` 与 `TREE.md` 为 L1 驾驶舱与索引地图；其余按需命中再加载；历史 Spec、调研、`Superseded` ADR 与已结项执行详单**原文迁入冷归档区**，豁免体积上限、移出默认入口 |

---

## 2. 默认护栏预算基线与 `.docguard.json` 速查

| 文档 / 范围 | 默认机械规则 | 设计原因 |
| :--- | :--- | :--- |
| `README.md`（面向人类） | **默认不限制总行数/总字节**（`readme_max_lines = 0`、`readme_max_bytes = 0`，按需可在 `.docguard.json` 开启）；仍受 0 断链与默认禁直链 `docs/research/`、`docs/references/`、`docs/archive/` 单文件守卫 | `README.md` 面向人类读者，允许充分写清产品价值与使用指南，同时防止演变成重复维护的影子 `TREE.md` |
| `AGENTS.md`（L0 必读） | **80% 温和提醒**（`≥ 120` 行或 `≥ 9,830` B）；**100% 硬拦截**（`> 150` 行或 `> 12,288` B） | 每次会话默认全量注入；适配中文 UTF-8 复杂项目红线与渐进披露路由，同时守死防膨胀上限 |
| `docs/CORE.md`（L0 必读，可选建置） | 存在时启用：**80% 温和提醒**（`≥ 80` 行或 `≥ 4,915` B）；**100% 硬拦截**（`> 100` 行或 `> 6,144` B） | 宪章作为 L0 必读须保持精炼（使命、核心原则、价值观、长期非目标），架构图归 `ARCHITECTURE.md` |
| `docs/PROGRESS.md`（L1 驾驶舱） | **80% 温和提醒**（`≥ 240` 行或 `≥ 13,107` B）；**100% 硬拦截**（`> 300` 行或 `> 16,384` B）；单行 `≤ 600` B；交接日志表 `≤ 8` 行；禁留 `见提交`/`TBD`/`<sha>` 占位符；里程碑表、交接表与 `git show` 引用的 commit SHA 强校验真实存在 | 顶部 10~15 行「驾驶舱速览」（全局焦点与待人工介入，不展开各阶段细节）+ 全部 Milestone 总览 + 活跃任务概要（不限死 1 行、不堆流水账，附跳转至 `docs/tasks/`）+ 近 8 条交接；满 80% 走 Mode C-1 归档折叠，消灭占位符与笔误 SHA |
| `docs/TREE.md`（L1 仓库版索引地图） | **不限制总行数/总字节**；强制与磁盘文件/子系统目录双向同步（支持中文/Unicode 文件名），且强制 ADR/Spec 归档状态列与文档头部状态一致 | 全仓唯一权威索引与渐进披露入口（热在前、冷在后，每条写检索导向一句话摘要，状态列零漂移） |
| `docs/INTERFACE_CONTRACTS.md`（L2 改接口前必读） | **不限制总行数/总字节**；单行 `≤ 600` B；禁止 `#` 标题含 `接口变更台账`/`Change Ledger`/`Changelog`；禁止围栏内抄写源码/DDL 声明 | 随系统接口规模自然增长，按需加载不挤占非接口任务上下文，同时机械堵死流水账与过时抄码 |
| `docs/ARCHITECTURE.md` / `docs/IDEAS.md`（按需建置） | 放行 `docs/` 一级目录，受 `TREE.md` 双向同步与 0 断链守卫；`IDEAS.md` 额外校验 `IDEA-NNN` 编号唯一且状态 ∈ `{inbox, assessing, go, parked, killed}` | `ARCHITECTURE.md` 专放系统架构与数据流图；`IDEAS.md` 专放人机低摩擦想法漏斗且防重号/非法态 |
| `docs/specs/*.md`（基线 + 增量 Spec，不含 `README.md`） | 活跃（基线 + 活跃增量，不含 `README.md` 与历史归档）Spec 数量 `> 4`（默认 `max_active_specs = 4`）触发 **温和 `WARN`**；已标 `[已合入 ...]` 仍滞留 `docs/specs/` 触发 **`FAIL`**；增量 Spec 禁止同目录裸链接（须写 `../specs/...`）；`docs/specs/README.md` 豁免计数与状态列校验 | 已有定稿基线时，凡使既有 Spec 缺漏或失真的改动（含改写 Spec 内已写明架构/约束的重构与混合修复）实施前必建或补充同主题活跃增量 Spec（篇幅按需），基线正文仅跨大版本/Mode C-2/导航勘误可改；堆积时先合入已验收旧增量走 **Mode C-2** 并迁 `docs/archive/`（未验收增量禁强行合入） |
| `docs/tasks/*.md`（统一执行流水账） | **不限制体积**（除单回合 1~2 行纯微修外，所有需推进/排查/验证的任务均新建或续写于此，`PROGRESS.md` §3 仅写概要）；已标 `[历史归档]` 仍滞留 `docs/tasks/` 触发 **`FAIL`**；禁止同目录裸链接（须写 `../tasks/...`）；受 `docs/` 2 层深度与 `TREE.md` 同步守卫 | 与 Spec（行为/DoD）及 `PROGRESS.md`（总览/概要）三层解耦，每完一小步实时刷新，结项走 Mode C-1 原文迁 `docs/archive/`（0 断链） |
| 现行 ADR（`docs/adr/*.md`，不含 `README.md` 与已取代旧篇） | 单篇 `≤ 6,144` UTF-8 字节；强制 `docs/adr/README.md` 与磁盘 ADR 双向同步，且 `Superseded` 状态在 ADR 头部与索引表双向一致 | 倒逼每篇 ADR 聚焦「背景 / 决策 / 否决方案 / 后果与约束」，杜绝漏登索引与单边 `Superseded` 漂移 |
| 冷归档区（`docs/archive/`、`docs/research/`、兼容旧仓 `docs/product-research/`/`docs/references/`、归档 `docs/specs/`、`Superseded` ADR） | **不限制体积**（原文永久留存）；**仍强制 0 断链（校验相对目标文件存在，不含 `#heading` 锚点）与 `TREE.md` 同步** | 新项目统一调研至 `docs/research/`，历史文档物理扁平留存于 `docs/archive/`（深度 2，0 断链） |
| 仓库卫生 | `docs/` 最大深度 `≤ 2` 且路径禁含空格；`docs/` 一级目录白名单（`PROGRESS.md`/`TREE.md`/`INTERFACE_CONTRACTS.md`/`CORE.md`/`ARCHITECTURE.md`/`IDEAS.md`）与受管子目录白名单；根目录文件白名单；`CLAUDE.md`/`GEMINI.md` 软链指向 `AGENTS.md`；禁跟踪 `*.sqlite*`/`*.db`/`*.sock`/`*.tmp`/`*.log`/非包管理 `*.lock`/`.DS_Store`/`.env` 及除示例模板外的 `.env.*` | 从源头机械拦截目录野生长与仓腐化 |
| 运行期钩子（可选） | 在 Antigravity（`.agents/hooks.json`）与 Claude Code（`.claude/settings.json`）配置 `Stop` 钩子调用 `keystone check --hook antigravity-stop\|claude-stop`（**fail-open**：缺 `keystone` 二进制/防循环标志 `continuationActive` & `stop_hook_active`/异常中断/`SKIP_DOC_GUARDS=1` 均返回 `{}`） | 拦截**不执行 `git commit`** 的日常会话偏离（仅 `FAIL` 拦截，`WARN` 放行）；两份配置文件随仓共享则提交并登 `TREE.md`，仅本机启用则加入 `.gitignore` 或 `.git/info/exclude` |

### `.docguard.json` 常用覆盖键速查（放在仓库根目录并登记进 `docs/TREE.md`）

> 凡以 `extra_` 开头的列表键（如 `extra_allowed_root_files`、`extra_tree_indexed_dirs`、`extra_banned_active_patterns`）会**追加合并**到默认值，无需抄写整张默认表；不带 `extra_` 则整体覆盖（同现时固定先覆写再合并去重）。未知键、类型不匹配或非 Go RE2 语法正则会直接报错退出 `2`（以 `$` 或 `_` 开头的注释键自动忽略）；100% 兼容既有 `repo-contracts-guard` `.docguard.json` 配置。

| 键名 | 类型 | 典型用途 |
| :--- | :--- | :--- |
| `require_harness_symlinks` / `harness_symlinks` | `bool` / `string[]` | Windows 或单 Harness 仓设为 `false`（或自定义软链清单，默认 `["CLAUDE.md", "GEMINI.md"]`） |
| `extra_allowed_root_files` / `allowed_root_dirs` | `string[]` | 放行额外根配置文件（如 `vitest.config.ts`）或锁定顶层目录白名单（同步拦截未跟踪野目录） |
| `tree_indexed_dirs`（追加用 `extra_tree_indexed_dirs`） | `string[]` | 需在 `TREE.md` 逐文件双向索引的顶层受管目录（默认 `["scripts"]`，如 SwiftPM 仓可追加 `["Resources"]`） |
| `docs_max_depth` / `allowed_docs_root_files` / `allowed_docs_subdirs`（追加用 `extra_*`） | `int` / `string[]` | 限制 `docs/` 最大深度（默认 `2`）、第一层受管文件与子目录白名单（非 `extra_` 键设 `[]` 可显式关闭） |
| `agents_max_lines` / `agents_max_bytes` / `agents_warn_ratio` | `int` / `float` | 调整 `AGENTS.md` 预算与软警告比例（默认 `150` 行 / `12288` B / `0.8`，设 `0` 关闭） |
| `core_max_lines` / `core_max_bytes` / `core_warn_ratio` | `int` / `float` | 调整 `docs/CORE.md` 预算与软警告比例（默认 `100` 行 / `6144` B / `0.8`，设 `0` 关闭） |
| `progress_max_lines` / `progress_max_bytes` / `progress_max_line_bytes` / `progress_warn_ratio` | `int` / `float` | 调整 `docs/PROGRESS.md` 体积、单行上限与软警告比例（默认 `300` 行 / `16384` B / `600` B / `0.8`） |
| `progress_max_handoff_rows` / `progress_banned_placeholders` / `progress_verify_handoff_shas` | `int` / `string[]` / `bool` | 调整交接日志条数上限（默认 `8`）、禁用占位符（设 `[]` 关闭）与里程碑/交接表及 `git show <sha>:` 提交 SHA 真实性校验 |
| `contracts_max_line_bytes` / `contracts_banned_headings` / `contracts_banned_fenced_patterns` | `int` / `string[]` | 调整 `INTERFACE_CONTRACTS.md` 单行上限（默认 `600` B）、禁止台账标题与围栏抄码正则 |
| `max_active_specs` / `active_adr_max_bytes` | `int` | 调整 `docs/specs/` 活跃 Spec 软警告阈值（默认 `4`）与现行 ADR 单篇字节上限（默认 `6144` B） |
| `check_adr_index_sync` / `check_archive_placement` / `check_migratable_relative_links` / `check_tree_status_sync` | `bool` | 开关 ADR 索引与 `Superseded` 双向同步、归档文件滞留检查、可迁移文档裸链接检查、TREE 状态列同步 |
| `ideas_allowed_statuses` | `string[]` | 调整 `docs/IDEAS.md` 允许的状态枚举（设 `[]` 关闭） |
| `readme_max_lines` / `readme_max_bytes` / `readme_banned_link_prefixes` | `int` / `string[]` | 可选为 `README.md` 启用行数/字节上限（默认均为 `0` 即不限）或调整禁止直链的冷归档目录前缀（设 `[]` 关闭） |
| `source_roots` / `two_level_source_roots` | `string[]` | 配置需登记进 `TREE.md` 的源码根与二级子系统目录（默认仅 `["Sources"]` 检二级） |
| `extra_ignored_dir_names` / `extra_forbidden_lock_exceptions` | `string[]` | 额外跳过扫描目录（如 `.cache`、`vendor`）或放行合法包管理 `.lock` 文件 |
| `extra_archive_prefixes` / `extra_archive_paths` | `string[]` | 扩充免体积限制的冷归档目录或单文件（不带 `extra_` 则整体覆盖默认归档前缀） |
| `extra_banned_active_patterns` | `({pattern, reason}\|string)[]` | 封杀某条已证实错误/过时的历史说法回流到活跃文档（Go RE2 正则语法） |

```json
{
  "extra_allowed_root_files": ["vitest.config.ts", "playwright.config.ts"],
  "max_active_specs": 5,
  "extra_banned_active_patterns": [
    {"pattern": "deprecated_tool_v1", "reason": "v1 工具已下线，请改用 v2"}
  ]
}
```

---

## 3. 动手前的强制 Review 门禁（Mode B 必经步骤）

在修改或删除任何文件前，先向用户提交精炼方案，包含：
1. 全量文档盘点表（路径、行数、UTF-8 字节数、归属类别）；
2. 明确的三列处置清单：
   - **原文冷归档**（历史 Spec / 调研 / `Superseded` ADR / 已结项执行记录分别迁往何处）
   - **合并去重**（Plan 避坑并入 Spec 附录、合同去流水账、旧 `PROGRESS.md` 走 Mode C-1 归档折叠）
   - **删除**（仅限毫无事实留存价值的废置空壳/重复操作单，逐条说明理由）
3. 拟新增的机械守卫列表与项目阈值调整建议。

获得用户明确确认后再开始执行。

---

## 3.5 契约基线对齐核对清单（Mode B 执行必核，防漏掉 Mode A 模板要素）

| 文件 | 必须保留/补齐的基线要素 | 常见漏项 |
| :--- | :--- | :--- |
| `AGENTS.md` + 软链 | ① `CLAUDE.md`/`GEMINI.md -> AGENTS.md` 软链；② L0/L1/L2 渐进式披露路由（注明 `CORE.md` 必读、冷归档永不默认加载）；③ 全场景 4 条通用工程判断（`Spec-Anchored` 以“是否使既有 Spec 缺漏或失真”定级：混合修复与改写 Spec 内约束的重构必落增量 Spec，不触碰既有 Spec 条款的纯纠偏/纯内部重构豁免、按需先锚定对应受管文档、规格/概要/流水账三层分离且流水账统一落 `docs/tasks/`、严格分栏与单一索引；小步串行/先核 Spec 与实时刷新；同类通查与三层防复发）；④ 无论是否 `git commit` 交付前均跑 `keystone check` + 全状态面收口；⑤ **保留该仓特有业务/安全红线** | 漏掉渐进披露路由、以“是否使既有 Spec 缺漏或失真”定级、`PROGRESS` 概要 + `tasks` 流水账单轨分工、「实时刷新」纪律、「全状态面收口」或「非提交也跑守卫」 |
| `docs/CORE.md`（若有） | 使命愿景、核心原则、价值观与阶段权衡、明确长期非目标；≤ 100 行 / ≤ 6 KiB | 混入架构图或接口细节，或与 `AGENTS.md` 重复抄写 |
| `docs/ARCHITECTURE.md`（若有） | 系统全景图 / 数据流、子系统边界表、演进蓝图 | 混入产品价值观或流水账 |
| `docs/IDEAS.md`（若有） | 一行一条表格（编号/想法/状态/来源/日期），写明 `inbox` 人机可录、终态由人拍板 | 想法落地或放弃后长期停在 `inbox` 不流转 |
| `README.md` | 面向人类的项目简介、架构/用法说明、快速验证与顶层导航（默认不限篇幅，不重复维护全仓逐文件清单） | 演变成影子 `TREE.md` 与 `docs/TREE.md` 长期漂移，或存在断链 |
| `docs/TREE.md` | 当前版本号、从热到冷分层索引、**每条带检索导向一句话摘要**、冷归档按 Spec/Task 标签分栏、模块边界表 | 漏登 `.docguard.json`、摘要空泛无法判断何时阅读，或按需空目录误留裸反引号 |
| `docs/PROGRESS.md` | **顶部 10~15 行「驾驶舱速览」**（全局焦点与待人工介入，不展开各阶段细节）、全部 Milestone 总览表（含归档链接与真实短 SHA）、活跃任务概要区（不限死 1 行、不堆流水账，附跳转 `docs/tasks/`）、近 8 条滚动交接、无损历史指针（`git show <sha>`） | 留下「见提交」/「TBD」占位符、把流水账堆进 §3 或在驾驶舱重复复述明细、忘了随 `docs/tasks/` 同步刷新或单行超 600 B |
| `docs/INTERFACE_CONTRACTS.md` | §1 权威源码映射表、跨进程协议/错误码、外部宿主怪癖；无抄码块、无变更台账标题 | 仍残留旧接口变更台账标题或围栏代码定义 |
| `docs/specs/README.md` 与 `docs/specs/*.md` | `README.md` 提供选用试金石、Mode C-2 门槛与基线/增量精简骨架；各 Spec 顶部 `[现行基线 · vX.Y]` / `[增量现行 · 基于 vX.Y]` / `[已合入 vX.Y · 历史归档]` 状态标、边界说明、DoD 清单；同目录引用用 `../specs/...` | 已有定稿基线却把新/改语义直接塞进基线正文（未先建/补充活跃增量 Spec）；活跃 Spec `> 4` 份未走 Mode C-2 合入，或完结后未勾 DoD/未改顶部状态标 |
| `docs/adr/README.md` | 决策索引表 + 新增 ADR 标准模板 + `Superseded`/已被取代双向留档说明 | 被取代旧 ADR 被误删或未在头部与索引表双向标明取代关系 |
| `docs/runbook/*.md` | 可复用的构建/发版/监控/验收/排障 SOP（复杂仓可按主题拆多篇） | 混入一次性历史验收流水快照（应归 `docs/archive/`） |

---

## 4. 验收实证报告格式

全部构建、测试与守卫跑绿后，用改造前基准 commit 对比改造后提交，给出一张 4 项实证对比表：
1. **L0 必读入口**（`AGENTS.md` + `docs/CORE.md`）与 **L1 索引/驾驶舱**（`docs/PROGRESS.md` + `docs/TREE.md` 热区）：字节变化与相比“全量热启动”的按需降幅（`-%`）；
2. **全仓活跃面向智能体文档**（不含冷归档区）：字节变化与降幅（`-%`）；
3. **完整留存的冷归档资产**（`docs/archive/` + `docs/research/` + 兼容旧仓 `product-research/`/`references/` + 历史 Spec + `Superseded` ADR）：保留字节数（明确标注按需核查、不默认加载）；
4. **全仓 Markdown 合计**：文件数、总行数与总字节数变化。

最后用 3 条精炼结论说明：**剩下来的每一类文本为什么无法被代码/测试替代、确实值得占用上下文窗口**。
