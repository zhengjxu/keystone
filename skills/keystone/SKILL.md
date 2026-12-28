---
name: keystone
description: >-
  跨语言仓库工程契约、L0/L1/L2 渐进式披露、静/热/冷文档分层（CORE、ARCHITECTURE、IDEAS、基线+增量 Spec、PROGRESS 驾驶舱、docs/tasks/、docs/archive/）、单二进制机械防腐化护栏与纯 Markdown 伴生文档站（keystone init / check / serve / build）技能。适用场景：
  （1）开启新项目时用 keystone init 一键初始化 AGENTS.md、CORE.md、TREE.md、PROGRESS.md、INTERFACE_CONTRACTS.md、specs、adr、runbook 骨架并由 Agent 补齐项目红线（Bootstrap 冷启动）；
  （2）审计与瘦身存量仓库膨胀文档，将可检查规则迁入 keystone check 与原生单测（Audit & Harden）；
  （3）Milestone/单项结项冷归档（Mode C-1）或增量 Spec 达阈值合入基线主 Spec（Mode C-2）（Compact & Archive）；
  （4）项目进行中将新踩的坑与工程教训按三层防复发精准沉淀，防止热区文档膨胀（Lesson Capture）；
  （5）零改造、零 Frontmatter 启动单仓实时工程伴生网站（keystone serve）或导出零 CDN 离线静态文档站（keystone build），实现“人读网站，Agent 读 Markdown”。
---

# Keystone — 仓库契约、机械防膨胀护栏与伴生文档站

将面向智能体的非结构化散文转化为**L0/L1/L2 渐进式披露、静/热/冷分层清晰、版本可追溯、由单二进制 `keystone` 与代码测试机械守卫**的仓库契约体系——在不挤爆上下文的前提下，让人类拥有一眼监工的纯 Markdown 驾驶舱与零改造伴生文档站（`keystone serve` / `keystone build`），同时完整无损留存宪章、规格、调研与已结项执行事实。

## 核心原则

1. **机械强制优先于文字叮嘱**：凡能靠编译器、类型系统、Linter、`keystone check` 或测试拦截的约束，一律优先转成可执行检查（报错写清改法），再删冗余文字。
2. **L0 / L1 / L2 渐进式披露与静 / 热 / 冷分层架构**：
   - **L0 · 必读极薄入口（每次会话必读）**：
     - `AGENTS.md`（`≤ 150` 行 / `≤ 12 KiB`，`CLAUDE.md`/`GEMINI.md` 软链至此）：给 Agent 看的执行手册、自动化门禁、通用工程纪律、操作红线与渐进式披露路由；
     - `docs/CORE.md`（按需建置，**只要存在则必读**，`≤ 100` 行 / `≤ 6 KiB`）：项目宪章——使命愿景、核心原则、价值观取舍与明确长期非目标（与 `docs/ARCHITECTURE.md` 严格分离，避免在 `AGENTS.md` 重复抄写）。
   - **L1 · 人类驾驶舱与检索索引地图（接手任务先扫，不盲目全读全文）**：
     - `docs/PROGRESS.md`（`≤ 300` 行 / `≤ 16 KiB`、单行 `≤ 600` B）：纯 Markdown 项目首页与驾驶舱——顶部 10~15 行固定为「驾驶舱速览」（全局焦点与待人工拍板/验收指针，不展开各阶段细节），下方依次为全部 Milestone 总览、活跃任务概要区（不限死 1 行、不堆流水账，附跳转至 `docs/tasks/`）与近 8 条交接；
     - `docs/TREE.md`（不限总行、双向强守卫）：**仓库版 `llms.txt`**——从热到冷分区排列（活跃现行在前、源码脚本居中、冷归档在后），**每条必须写清检索导向的一句话触发摘要**（什么场景读它 / 核心结论是什么），让 Agent 扫 1 行索引即可决定是否加载全文；
     - 专题索引与约定：`docs/IDEAS.md`（想法漏斗）、`docs/adr/README.md`（决策索引与模板）、`docs/specs/README.md`（规格选用规则与基线/增量精简骨架）。
   - **L2 · 按需命中后加载全文（绝不开局全量灌入）**：
     - **现行接口契约**：`docs/INTERFACE_CONTRACTS.md`（**改协议/接口/Schema 前必读**；不限总行数，机械禁止变更台账标题、禁止单行超 600 B、禁止围栏抄写源码/SQL DDL）；
     - **纯技术架构蓝图**：`docs/ARCHITECTURE.md`（按需建置：系统全景图、Mermaid 数据流、子系统模块边界与演进路线，不混入愿景价值观）；
     - **基线总 Spec + 轻量增量 Spec（`docs/specs/`）**：以**「改完后既有 Spec 正文是否还能完整、准确地描述当前系统」**为唯一判据——尚无定稿基线时首建基线主 Spec；**已有定稿基线后，凡新增 Feature，或新增/改变既有 Spec 覆盖的行为、故障/状态语义或已写入 Spec 的架构/契约约束（含兼有纯纠偏与新语义的混合修复），实施前必须新建或补充同主题活跃增量 Spec（篇幅按需），不得把新/改正文直接塞进定稿基线**（基线正文仅跨大版本演进、**Mode C-2** 合入或无语义导航勘误可改）；配 `docs/specs/README.md` 自带选用规则与精简骨架；
     - **架构决策（`docs/adr/`）**：只追加不改写，记录为何选 A 否决 B（旧篇在头部与 `adr/README.md` 双向标 `Superseded`/已被取代原文留档）；
     - **运维与验收手册（`docs/runbook/`，对应 Ops）**：只沉淀可重复执行的构建、发版、监控、验收与排障 SOP，复杂项目可按主题拆多篇（严禁堆积一次性历史验收流水）；
     - **项目总览 `README.md`（面向人类读者）**：用于对外项目简介、使用说明与顶层导航——**默认不限制行数与字节数**（按需可在 `.docguard.json` 开启），但仍受 0 断链守卫与冷归档防清单化保护（默认禁直链 `docs/research/`、`docs/references/`、`docs/archive/` 单文件，**严禁充当影子 `TREE.md`**）。
   - **想法漏斗（`docs/IDEAS.md`，按需建置，人机权责分明）**：
     - 回答**“做不做”**的一行一条收件箱（`IDEA-001` 编号，状态 `inbox` / `assessing` / `go` / `parked` / `killed` + 来源锚点）；
     - **人 + Agent 均可追加 `inbox`**（5 秒低摩擦捕获瞬时灵感、审查次要隐患、Spec 刻意排除的非目标，绝不塞进 `PROGRESS.md` 或烂在聊天里）；启动调研即改 `assessing` 并外链 `docs/research/`（模板见 [resources/RESEARCH.md.tmpl](./resources/RESEARCH.md.tmpl)）；**`go` / `parked` / `killed` 终态拍板权归人**（Agent 不得擅自改 `go` 开工或把人的想法标 `killed`）。
   - **活跃执行记账（`PROGRESS` 概要 + `tasks` 流水账统一单轨，与 Spec 清晰解耦）**：Spec 只写目标行为、边界与 DoD，禁写施工流水；
     - **`docs/tasks/<topic>.md`（统一承接执行流水账）**：除单回合 1~2 行纯微修（无后续跟踪/验收需求）外，凡需推进、排查、验证或跨回合跟进的工作，实施前均新建或续写同主题 `docs/tasks/<topic>.md`（顶部锚定对应 Spec/模块，不限体积、**不硬套僵硬模板**，单回合闭环工作可精简记录并在结项时直接归档；单次纯只读调研直接落 `docs/research/`，无需另建 `docs/tasks/`），遵守**实时刷新纪律**——每完成一小步或切换上下文/等待前实时刷新背景、关键思路（含已排除路径）、改动与实测进度；结项走 **Mode C-1** 原文迁 `docs/archive/`；
     - **`docs/PROGRESS.md`（只做总览与概要，绝不堆流水账）**：顶部「驾驶舱速览」只写全局焦点与待人工拍板/验收指针（不展开各阶段提交号和测试细节）；§3「活跃任务区」按任务写清现状概要与 `docs/tasks/` 跳转链接（不限死 1 行、不堆逐轮排错/测试流水账），阶段变化或遇阻塞/待人工介入时同步刷新顶部驾驶舱。
   - **无损冷归档区（`docs/archive/`、`docs/research/`，以及兼容旧仓的 `docs/product-research/`、`docs/references/`、历史 Spec、`Superseded` ADR）**：
     - **统一调研收口**：新项目将竞品对比、技术调研与外部原件统一落 `docs/research/`（模板见 [resources/RESEARCH.md.tmpl](./resources/RESEARCH.md.tmpl)，在 `TREE.md` 用 `[竞品对比]` / `[技术调研]` / `[外部原件]` 区分）；`keystone check` 继续向后兼容旧仓已有的 `product-research/` 与 `references/`；
     - **物理扁平保 0 断链**：`docs/archive/` 严守第 2 层扁平结构（`docs/archive/<file>.md`，不建第 3 层子目录）；在 `docs/specs/`、`docs/tasks/` 内引用同目录文件时统一写 `../specs/...` 或 `../tasks/...`（不用裸文件名），确保迁入 `docs/archive/` 时出链零修改，迁移后同步更新全仓（含 `docs/archive/` 内）指向该文件的入链即可保持 0 断链；在 `docs/TREE.md` 冷归档区按 `[已合入 vX.Y · Spec]` / `[已结项 · Task]` 标签分栏展示；
     - 冷归档区**原文永久留存不压缩、豁免体积上限、永不默认加载**，仍受 `docs/` 白名单、`TREE.md` 双向索引与全仓 **0 断链** 守卫。
3. **存量审计先评审再动手**：进入 Audit 模式时，必须先只读盘点并提交方案让用户 Review，**获批前严禁修改或删除任何文件**。
4. **全场景四条工程判断基线（Mode A 与 Mode B 均须落入 `AGENTS.md`，任何任务场景均无例外遵守）**：
   - **`Spec-Anchored`（规格锚定）与单一索引红线**：**无论代码开发、配置调整、调研分析、测试验证、发布运维还是外部文档归档，均无例外遵守“文档先行 → 实施验证 → 回刷文档”与“每类内容只有一个去处”**：
     - **先锚定再动手，改完必回刷**：按实际语义定级（唯一试金石：**改完后既有 Spec 正文是否还能完整、准确描述当前系统**；兼有纠偏与新/改语义时整体按语义变更处理，不套用纯纠偏豁免）。尚无定稿基线时首建基线 Spec；**已有定稿基线时，凡新增功能，或新增/改变既有 Spec 覆盖的行为、故障/状态语义或已写入 Spec 的架构/契约约束，实施前必须新建或补充同主题活跃增量 Spec（篇幅按需），不得把新/改正文塞进定稿基线**（基线正文仅跨大版本演进、Mode C-2 合入或无语义导航勘误可改）；跨模块/架构重构、调研或重大 SOP 变更，实施前按需先锚定对应受管文档（`INTERFACE_CONTRACTS.md` / `ARCHITECTURE.md` / 编号 ADR / `docs/runbook/` / `docs/research/`），目录/文件变动时同步 `TREE.md`，完成后回刷对应受管文档与状态面；
     - **轻量豁免**：只读问答、常规单次跑测，以及**既有 Spec 逐条依然为真**的纯恢复原契约纠偏、不触碰 Spec 条款的纯内部重构、1~2 行纯微修或纯排查调研免造新 Spec（仍须核验既有契约并补测试；涉及目录、架构边界或权威源码路径照常同步对应受管文档与 `TREE.md`；需推进/验收时按下一条落 `docs/tasks/` 并锚定既有 Spec）；
     - **规格、概要与流水账三层分离**：`docs/specs/` 只写目标行为、边界与 DoD，禁写施工流水；除单回合 1~2 行纯微修（无后续跟踪/验收需求）外，凡需推进、排查、验证或跨回合跟进的工作均新建或续写同主题 `docs/tasks/<topic>.md` 记录完整流水账（单次纯只读调研直接落 `docs/research/`，无需另建 `docs/tasks/`）；`PROGRESS.md` §3 只写各活跃任务现状概要与跳转（不限死 1 行、不堆流水账），顶部驾驶舱只写全局焦点与待人工介入；
     - **严格分栏与单一索引**：新增/迁移文档禁平铺 `docs/` 一级目录（受管文件除外）或自造野目录；竞品对比、调研与外部原件统一入 `docs/research/`；全部文件登记 `docs/TREE.md` 并附检索导向一句话摘要，`README.md` 禁当文件清单；
   - **小步串行、先核 Spec 与实时刷新**：大任务拆小步、派活带可执行 DoD；验收先逐条核对 Spec 功能达成与强断言覆盖，再看测试绿灯与截图；推进中每完一小步或切换上下文前实时刷新 `docs/tasks/`，阶段变化或遇阻塞/待人工介入同步刷新 `PROGRESS.md` 顶部驾驶舱；
   - **同类通查**：指出一处遗漏须立即排查同类问题并一次补齐；
   - **三层防复发沉淀与全状态面收口**：修 Bug/纠错后按下方三层自上而下闭环；会话结束前核对 6 类状态文件（`tasks/`、`PROGRESS.md`、`IDEAS.md`、活跃 Spec 状态标与 DoD、`adr/README.md` 与旧 ADR `Superseded`、`TREE.md` 版本号与状态列）。

---

## 日常经验与教训沉淀：三层防复发（Lesson Capture）

项目进行中每修复一个棘手 Bug、被用户纠错、通过审查或踩到外部宿主怪癖时，**严格自上而下停在最高有效层级**：

1. **第 1 层 — 改类型 / 接口结构（上下文 0 B）**：通过强类型枚举、可失败构造器或 API 约束让错误在编译期/调用期根本写不出来。
2. **第 2 层 — 补机械守卫测试 / Linter + 脱敏夹具（上下文 0 B）**：落入原生守卫或回归单测并留存脱敏样本（`Fixtures/`），断言报错信息直接写明原因与改法。语言对照见 [references/mechanical-guards-catalog.md](./references/mechanical-guards-catalog.md)。
3. **第 3 层 — 必须落文字时按职责精准分流（严禁向热区塞流水账）**：
   - **权威现行文档（就地更新）**：外部协议与宿主怪癖 → `docs/INTERFACE_CONTRACTS.md`；架构取舍与否决方案 → `docs/adr/NNNN-*.md`；架构拓扑变化 → `docs/ARCHITECTURE.md`；改变既有 Spec 条款或新增行为/故障语义 → `docs/specs/`（已有定稿基线时必建或补充同主题活跃增量 Spec，基线正文仅跨大版本/Mode C-2/导航勘误可改）；可复用验收与排障步骤 → `docs/runbook/`；
   - **跨仓工程判断纪律**：仅当无法机械化且跨全仓反复适用时才写入 `AGENTS.md`（受 `≤ 150` 行 / `≤ 12 KiB` 守卫，满 80% 提醒，新增前先审视有无老规则已转测试可删）；产品原则/长期非目标入 `docs/CORE.md`（`≤ 100` 行 / `≤ 6 KiB`）；
   - **执行过程与单次排错明细**：统一写入 `docs/tasks/<topic>.md`（`PROGRESS.md` §3 仅维护任务概要），结项原文迁 `docs/archive/`；行级改动留给原子 `Git Commit`（`PROGRESS.md` 交接表仅留 1 行结果与短 SHA）。

---

## Mode A：新项目冷启动初始化（Bootstrap）

1. **确认最少必要信息**：项目名、初始版本号（默认 `v0.1`）、主技术栈、源码/测试根目录、是否保留全部可选文档（`docs/CORE.md` / `docs/ARCHITECTURE.md` / `docs/IDEAS.md`），及是否立即配置 Git `pre-commit` 与 Agent `Stop` 钩子。
2. **用 `keystone init` 生成 15 项基线骨架，再由 Agent 补齐项目上下文**：
   - 先确认 `command -v keystone` 可用，再运行 `keystone init --repo . --name "<项目名>" --version <vX.Y>`（默认安全跳过已有文件，不拷任何 Python 脚本、不建空壳目录；`--force` 仅覆写其余 11 份受管骨架 `.md`，跳过已有 `.gitignore` 与已有基线 Spec，对已有普通文件 `CLAUDE.md`/`GEMINI.md` 仍报冲突拒绝写入；若 `docs/specs/` 已有非 `README.md` 规格则复用并跳过生成）；若本机尚未安装 `keystone` 二进制，明确告知用户安装后再执行，严禁倒退回手抄旧 Python 脚本。
   - 一次生成 15 项基线文件：根目录 `AGENTS.md`、`README.md`、`.gitignore` + 软链 `CLAUDE.md`/`GEMINI.md -> AGENTS.md`；`docs/{CORE,PROGRESS,TREE,IDEAS,INTERFACE_CONTRACTS,ARCHITECTURE}.md`；`docs/specs/README.md`、`docs/specs/<version>-<slug>-spec.md`、`docs/adr/README.md`、`docs/runbook/acceptance.md`。
   - **Agent 补齐项目具体内容与红线**：将模板中的 `（待填：…）` 替换为本项目的真实技术栈、验收命令、源码目录与项目特有业务/安全红线；
   - **空白仓路径与可选文档链接对齐（防 Day-0 断链与过期报错）**：凡决定不保留的可选文档（如 `CORE.md`、`ARCHITECTURE.md`、`IDEAS.md`）或尚未建立的清单/源码目录，必须同步删除文件并从 `AGENTS.md`、`README.md`、`PROGRESS.md`、`CORE.md`、`ARCHITECTURE.md` 与 `docs/TREE.md` 中移除对应链接或条目，待实际创建时再补登；
   - *按需模板与目录*：后续新增增量需求用 [resources/DELTA_SPEC.md.tmpl](./resources/DELTA_SPEC.md.tmpl)，新增任务单用 [resources/TASK.md.tmpl](./resources/TASK.md.tmpl)，新增调研记录用 [resources/RESEARCH.md.tmpl](./resources/RESEARCH.md.tmpl)；`docs/research/`、`docs/tasks/` 与 `docs/archive/` 均按需创建，不放空壳 `.gitkeep`，且在无文件时勿用裸目录反引号写入 `TREE.md`。
3. **按需配置 `.docguard.json` 与双层钩子（零脚本拷贝）**：
   - 无需往目标仓库复制任何 Python 守卫脚本或 `.sh` 安装器；如需自定义白名单/源码根/阈值，在仓库根新增 `.docguard.json`（键名速查见 [references/audit-rubric.md](./references/audit-rubric.md)）并登记 `docs/TREE.md`；
   - 获批则按生成的 `docs/runbook/acceptance.md` 钩子片段配置 Git `pre-commit`（调用 `keystone check`）与工作区 Agent `Stop` 钩子（`.agents/hooks.json` 调用 `keystone check --hook antigravity-stop`，`.claude/settings.json` 调用 `keystone check --hook claude-stop`；`Stop` 钩子默认 fail-open 并支持 `SKIP_DOC_GUARDS=1`；两份配置文件随仓共享则并入提交并登 `TREE.md`，仅本机启用则加入 `.gitignore` 或 `.git/info/exclude`）。
4. **Day 0 绿灯验收**：运行 `keystone check --repo .`，确认 0 error / 0 warning；可按需运行 `keystone serve --repo . --open` 预览伴生文档站。

---

## Mode B：存量项目审计与机械化瘦身（Audit & Harden）

执行前先读 [references/audit-rubric.md](./references/audit-rubric.md)。**存量改造依赖 Agent 的语义理解与精准保留，绝不能用 `keystone init --force` 机械覆盖已有文档与仓库特有红线。**

1. **只读盘点（严禁先改文件）**：统计所有 `.md`/规则/仓内 Skill 的行数与 UTF-8 字节数，按「重复代码 / 可机械化 / 不可简化判断与历史资产」三分类，向用户提交清晰的 **原文冷归档 / 合并去重 / 仅删废置一次性日志** 方案与守卫清单（存量仓已有的 `docs/product-research/`、`docs/references/` 兼容保留，不必强行搬家）。
2. **等待用户明确拍板**后动手。
3. **先建护栏 → 再重组去重与基线对齐**：
   - 验证 `keystone check --repo .`（对已自带 `scripts/check-docs-and-layout.py` 与 `.docguard.json` 的旧仓：`keystone check` 100% 兼容 `.docguard.json`，可先双轨并跑验证，未经用户明确拍板不擅自删除旧 CI/脚本），补齐 `CLAUDE.md`/`GEMINI.md -> AGENTS.md` 软链与语言原生守卫单测（钩子留到步骤 4 全绿后再启用）；
   - 按受管目录重组（若需补齐尚不存在的骨架文件，可先运行无 `--force` 的 `keystone init --repo .` 安全跳过全部已有文件，再由 Agent 补齐内容），以 `docs/TREE.md` 为唯一双向校验索引（从热到冷排布、每条带检索导向一句话摘要）；
   - **逐份对照基线补齐（保留仓内特有红线）**：对照 [references/audit-rubric.md](./references/audit-rubric.md) §3.5 契约基线对齐核对清单，补齐 `AGENTS.md` 中的 L0/L1/L2 路由、4 条通用判断基线、全状态面收口与**本项目既有业务/安全红线**；
   - 复用 **Mode C-1 / Mode C-2** 完成旧执行详单归档、看板折叠及（若有堆积）增量 Spec 合入。
4. **两步原子提交与实证汇报**：
   - 优先「Commit 1：`.docguard.json` 与原生架构守卫测试 → 拿真实短 SHA 填入 `docs/PROGRESS.md` → Commit 2：文档重组与看板（若工作区 Agent `Stop` 钩子拟随仓共享，在 Commit 2 前配置并一并提交、登 `TREE.md`；仅本机启用则先入 `.gitignore`/`.git/info/exclude` 后再配钩子）→ 启用本机 `pre-commit` 钩子」，**禁留 `见提交` / `TBD` 占位符**；
   - 运行 `keystone check --repo .` 与全量编译/测试（编译/测试 0 error / 0 warning；文档守卫 0 error、0 断链，遇预算/活跃 Spec 软 `WARN` 按 Mode C-1/C-2 处置或说明），按 `audit-rubric.md §4` 汇报 4 组前后 UTF-8 字节对比与剩余文本上下文价值论证。

---

## Mode C：冷归档折叠与 Spec 合入（Compact & Archive）

### Mode C-1：执行详单冷归档与 `docs/PROGRESS.md` 折叠
触发条件：某个 Milestone / `docs/tasks/` 单项完成结项，或 `PROGRESS.md` 撞上 80% 提醒（`≥ 240` 行或 `≥ 13,107 B`）/ 100% 硬拦截（`> 300` 行或 `> 16,384 B`）。

1. **原文冷归档（不丢失任何可核查事实，且保持 0 断链）**：
   - 将已结项的 `docs/tasks/<topic>.md` 头部状态改为 `[历史归档]` 后**原文不压缩迁入 `docs/archive/`**（同属第 2 层，使用 `../` 规范写的出链零修改），并全局检索更新全仓（含 `PROGRESS.md`、`IDEAS.md` 及既有 `docs/archive/`）指向原路径的入链；
   - 若旧仓尚有直接展开在 `PROGRESS.md` §3 的历史执行清单，结项时整段原文切出至 `docs/archive/<milestone>-execution-log.md`（头部标 `[历史归档]`，深度 1→2 文内相对链接补一层 `../`）；同时在 `PROGRESS.md` 保留折叠前完整快照 `git show <sha>:docs/PROGRESS.md` 指针作双保险。
2. **折叠活看板并收口全状态面**：更新 `PROGRESS.md` 顶部「驾驶舱速览」；**Milestone 结项**在 Milestone 总览表折叠为 1 行（附归档链接与真实 commit SHA），**非 Milestone 独立 `docs/tasks/` 结项**则从 §3 移除并在近 8 条交接留 1 行（附归档链接与真实 SHA，单行 `≤ 600` B）；同步核对 `IDEAS.md`、活跃 Spec 状态与 `adr/README.md`。
3. **同步索引与复验**：同步更新 `docs/TREE.md`（若最后一个 `docs/tasks/*.md` 已迁走，确保无裸目录反引号残留），运行 `keystone check --repo .` 确认 0 error、0 断链且 `PROGRESS.md` 预算告警消除。

### Mode C-2：增量 Spec 合入基线（Spec Compaction）
触发条件（满足其一即执行）：① **大版本 / 大 Milestone 封板收口**；② `docs/specs/` 活跃 Spec 数量超软阈值（活跃 Spec = 现行基线 + 活跃增量总数，不含 `README.md` 与已标历史归档 Spec，默认 `> 4` 份，`keystone check` 输出 `WARN`）；③ **新增量 Spec 推翻或修订了尚未合入的旧增量 Spec 条款**。

1. **吸收进基线主 Spec**：新需求将使活跃 Spec `> 4` 份时，先将**已验收落地**的旧增量中长期有效的产品行为、边界规则与 DoD 吸收进现行（或新版）基线主 Spec，再为新需求新建增量 Spec（不把未实现需求塞进定稿基线）；若既有增量均未验收，优先推进收口或经人拍板在 `.docguard.json` 临时调高软阈值，严禁强行合入未验收规格；同步核对 `docs/ARCHITECTURE.md`、`docs/INTERFACE_CONTRACTS.md` 与（若有）条款追踪测试映射表。
2. **增量原文冷归档与入链同步（不删除、0 断链）**：将已合入的增量 Spec 头部状态改为 `[已合入 vX.Y · 历史归档]`（附基线主 Spec 链接），直接从 `docs/specs/` 迁入扁平的 `docs/archive/`（因文内同级引用已用 `../specs/...`，出链零修改）；随后全局检索并更新全仓（含 `PROGRESS.md`、`IDEAS.md`、`docs/tasks/`、既有 `docs/archive/` 及含具体增量链接的 `AGENTS.md`）指向原 `specs/<delta>.md` 路径的入链。
3. **同步索引与复验**：更新 `docs/TREE.md`（在冷归档区标 `[已合入 vX.Y · Spec]`），运行 `keystone check --repo .` 确认 0 error、0 断链且活跃 Spec 告警消除。

---

## 伴生文档站预览与离线静态导出（Companion Site：`serve` & `build`）

无需 YAML Frontmatter、无需 `_index.md`、无需修改目标仓库任何文件，用同一二进制 `keystone` 直接将仓库纯 Markdown 渲染为工程记忆伴生站：

| 命令 | 典型用法 | 行为边界与退出码 |
| :--- | :--- | :--- |
| `keystone serve` | `keystone serve --repo . --addr 127.0.0.1:4173 --open` | 启动本机回环热更新伴生站（500ms 双快照轮询 SSE、9 工程栏目与状态总览表、本地秒搜、本地 `mermaid@11.17.2`、零外网 CDN）；**对目标仓严格只读**。退出码：`0` 正常、`1` 运行错误、`2` 参数非法 |
| `keystone build` | `keystone build --repo . --out /tmp/keystone-site` | `--out` **必填**；导出零 CDN、全相对路径静态站（支持根路径 HTTP、子路径 HTTP 与 `file://` 双击打开）。仅向不存在/空/含 `.keystone-site` 标记且不与源仓互相包含的目录原子发布（支持 macOS/Linux `amd64`/`arm64`）；**对源仓严格只读**。退出码：`0` 成功、`1` 失败/安全拒绝、`2` 参数非法 |
| `keystone check` | `keystone check [--repo <dir>] [--config <path>] [--hook <antigravity-stop\|claude-stop>]` | 执行全量目录、预算、`TREE.md` 双向、0 断链与状态同步守卫（100% 兼容 `.docguard.json`，自定义正则为 Go RE2 语法）；**严格只读**。CLI 退出码：`0` 通过、`1` 违规、`2` 参数/配置错；Hook 恒退出 `0` 输出 JSON |
| `keystone init` | `keystone init [--repo .] [--name "<名>"] [--version v0.1] [--force]` | 生成 15 项基线骨架与软链（不拷 Python 脚本）；默认跳过已有文件，`--force` 仅覆写其余 11 份骨架 `.md`（仍跳过 `.gitignore` 与已有基线 Spec，并硬拒覆盖普通文件 `CLAUDE.md`/`GEMINI.md`）。退出码：`0` 成功、`1` 冲突/写错、`2` 参数非法 |

> **旧仓向后兼容提示**：若目标仓库已有 `scripts/check-docs-and-layout.py` 与 `.docguard.json`，`keystone check` 与 `keystone serve` 均可直接零改造只读运行；切至 `keystone check` 前先双轨核对一致，未经用户确认不擅自删除旧脚本或 CI 配置。
