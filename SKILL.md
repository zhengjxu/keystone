---
name: repo-contracts-guard
description: >-
  跨语言仓库工程契约、版本化规格/调研归档与机械防腐化护栏技能。适用场景：
  （1）开启新项目时一键初始化 AGENTS.md、TREE.md、PROGRESS.md、INTERFACE_CONTRACTS.md、specs、adr、runbook 与 pre-commit 守卫（Bootstrap 冷启动）；
  （2）审计与瘦身存量仓库膨胀文档，将可检查规则迁入可执行脚本与单测（Audit & Harden）；
  （3）压缩接近或超出 300 行预算的 PROGRESS.md 活看板（Compact）；
  （4）项目进行中将新踩的坑与工程教训按五级优先级精准沉淀，防止文档重回流水账（Lesson Capture）。
---

# 仓库契约与机械防膨胀护栏（Repo Contracts Guard）

将面向智能体的非结构化散文转化为**分层清晰、版本可追溯、由代码与脚本机械守卫**的仓库契约体系——在大幅压低默认上下文占用的同时，完整留存产品规格与开源调研等高价值历史资产。

## 核心原则

1. **机械强制优先于文字叮嘱**：凡是能靠编译器、类型系统、Linter 或自动化测试拦截的约束，一律优先转成可执行检查（并在报错信息中写清改法），随后删除冗余文字。
2. **区分「现行活跃上下文」与「按需历史归档」**：
   - **现行入口**（`AGENTS.md`、`docs/PROGRESS.md`、`docs/TREE.md`、`docs/INTERFACE_CONTRACTS.md`、当期 `docs/specs/`、现行 `docs/adr/`、`docs/runbook/acceptance.md`）保持高信噪比、持续去重、就地更新；
   - **历史归档**（`docs/product-research/`、已被取代的旧版 `docs/specs/`、`Superseded` 状态 ADR）完整保留原文供复盘与避坑，顶部明确标注版本/归档状态，**豁免体积上限**（但仍强校验 0 断链），日常开发不默认加载；
   - **每大版本只保留 1 份 Spec**：`docs/specs/vX.Y-<name>-spec.md` 作为产品 PRD 与功能记录；评审避坑台账并入该 Spec 附录，不再另存平行 Plan 文档；
   - **文档严禁记流水账**：提交级历史全部留给 `git log`。`INTERFACE_CONTRACTS.md` **不限制总行数**（随系统复杂度自然增长），但机械禁止 `接口变更台账`/`Change Ledger` 章节、禁止单行超 600 字节塞多段日志、禁止大段抄写源码/SQL DDL。
3. **存量审计先评审再动手**：进入 Audit 模式时，必须先完成只读盘点并给出删/留/归档方案让用户 Review，**获批前严禁修改或删除任何文件**。
4. **四条通用工程判断基线（Mode A 与 Mode B 均须落入 `AGENTS.md`）**：
   - **契约与 ADR 先行**：改协议、Schema、目录或核心接口前先就地更新契约；重大折衷先落编号 ADR；
   - **小步串行与先核 Spec**：大任务拆小步、派活带可执行 DoD；验收先逐条核对 Spec 功能达成与强断言覆盖，再看测试绿灯与截图；
   - **同类通查**：指出一处遗漏须立即排查同类问题并一次补齐；
   - **五级防复发沉淀**：修 Bug/纠错后按下方五级决策树自上而下闭环，绝不把流水账写进文档。

---

## 日常经验与教训沉淀：五级分流决策树（Lesson Capture）

项目进行中每修复一个棘手 Bug、被用户纠错、通过一次代码审查或踩到外部宿主怪癖时，**严格自上而下分流，停在能兜住该问题的最高一级**：

1. **第 1 级 — 改类型 / 接口结构（上下文成本 0 B）**：通过强类型枚举、可失败构造器或 API 设计让错误在编译期/调用期根本写不出来（如用强类型命令白名单取代自由 shell 字符串）。
2. **第 2 级 — 补机械守卫测试 / Linter + 脱敏样本夹具（上下文成本 0 B）**：写入原生架构守卫或回归单测，把脱敏真实日志/协议样本落入 `Fixtures/`，并在断言报错信息中直接写明原因与正确改法。语言对照见 [references/mechanical-guards-catalog.md](./references/mechanical-guards-catalog.md)。
3. **第 3 级 — 精准落入 4 类现行权威文档之一（就地更新，禁止流水账）**：
   - 跨进程协议与外部宿主黑盒怪癖 → `docs/INTERFACE_CONTRACTS.md`
   - 架构折衷与「为何否决 B 方案」 → `docs/adr/NNNN-<short-kebab>.md`（旧 ADR 标 `Superseded by ADR-XXXX` 原文留档，绝不删除）
   - 产品功能边界变更与评审避坑 → 当期 `docs/specs/vX.Y-<name>-spec.md`（正文就地改，评审避坑入附录）
   - 可复用的构建、验证、发布与排障操作 → `docs/runbook/acceptance.md`（或 `docs/runbook/` 专题手册）
4. **第 4 级 — `AGENTS.md`（严格封顶 `≤ 100` 行 / `≤ 6 KiB`，满 80% 提醒）**：仅用于无法被工具检查、且跨全仓库反复适用的工程判断纪律；每新增 1 条前，先排查有无旧文字规则已转成守卫测试可删减。
5. **第 5 级 — 原子 `Git Commit` + `PROGRESS.md` 单行摘要**：具体改了哪些行与排错过程全留 commit message；`docs/PROGRESS.md` 仅记 1 行已验证结果与 commit SHA。

---

## Mode A：新项目冷启动初始化（Bootstrap）

适用于新仓库建制或从零搭建工程契约与护栏。

1. **确认最少必要信息**（工作区已明确的直接复用，不重复提问）：
   - 项目名称、主技术栈/语言，以及源码/测试根目录；
   - 是否立即安装可选的本机 `pre-commit` 钩子。
2. **基于 `./resources/` 同时创建目录与初始契约文件**：
   - 根目录：`AGENTS.md`（用 [resources/AGENTS.md.tmpl](./resources/AGENTS.md.tmpl)）+ 软链 `CLAUDE.md` 与 `GEMINI.md` 指向 `AGENTS.md`（`ln -sf AGENTS.md CLAUDE.md GEMINI.md`）；
   - `docs/TREE.md`（用 [resources/TREE.md.tmpl](./resources/TREE.md.tmpl)）——准确登记所有实际创建的文件与子系统目录，标明版本号与状态；
   - `docs/PROGRESS.md`（用 [resources/PROGRESS.md.tmpl](./resources/PROGRESS.md.tmpl)）；
   - `docs/INTERFACE_CONTRACTS.md`（用 [resources/INTERFACE_CONTRACTS.md.tmpl](./resources/INTERFACE_CONTRACTS.md.tmpl)）；
   - `docs/specs/` 目录 + `docs/specs/v0.1-<slug>-spec.md`（用 [resources/SPEC.md.tmpl](./resources/SPEC.md.tmpl)）；
   - `docs/adr/` 目录 + `docs/adr/README.md`（用 [resources/ADR_README.md.tmpl](./resources/ADR_README.md.tmpl)）；
   - `docs/runbook/` 目录 + `docs/runbook/acceptance.md`（用 [resources/ACCEPTANCE_RUNBOOK.md.tmpl](./resources/ACCEPTANCE_RUNBOOK.md.tmpl)）；
   - *按需目录*：仅当真正开展开源/竞品调研时创建 `docs/product-research/v0.1-<topic>-research.md`（用 [resources/PRODUCT_RESEARCH.md.tmpl](./resources/PRODUCT_RESEARCH.md.tmpl)），平时不放空壳 `.gitkeep`。
3. **安装可执行守卫脚本**：
   - 复制 [scripts/check_docs_and_layout.py](./scripts/check_docs_and_layout.py) → `<repo>/scripts/check-docs-and-layout.py`（赋 `+x`）；
   - 复制 [scripts/install_git_hooks.sh](./scripts/install_git_hooks.sh) → `<repo>/scripts/install-git-hooks.sh`（赋 `+x`）；
   - 如需自定义源码目录、根目录白名单或预算阈值，在根目录创建 `.docguard.json` 并登记进 `docs/TREE.md`；
   - 若用户确认启用提交钩子，运行 `./scripts/install-git-hooks.sh`。
4. **Day 0 绿灯验收**：运行 `python3 scripts/check-docs-and-layout.py`，确认 0 error / 0 warning 后交付。

---

## Mode B：存量项目审计与机械化瘦身（Audit & Harden）

适用于审计既有仓库文档、压降智能体上下文膨胀或将文字规则迁入测试。执行前先读 [references/audit-rubric.md](./references/audit-rubric.md)。

1. **只读盘点（严禁先动手改文件）**：
   - 统计每一份 `.md`、规则文件与仓内 Skill 的行数与 UTF-8 字节数；
   - 将文档与条款归入三类：① 重复代码/类型（删并改路径索引）、② 可机械强制执行（迁入类型/测试/脚本后删字）、③ 不可简化判断或历史资产（去重保留或原文归档）；
   - 输出清晰方案给用户 Review：明确哪些**原文归档**（`product-research/`、旧版 `specs/`、`Superseded` ADR）、哪些**合并去重**（Plan 避坑并入 Spec 附录、合同删流水账、`PROGRESS.md` 走 Mode C 压缩）、哪些**删除**（仅一次性历史流水/废置操作单），以及拟落地的机械守卫清单。
2. **等待用户明确拍板**（删除清单、目录命名、预算阈值）。
3. **先建护栏 → 再重组去重与基线对齐**：
   - 安装 `scripts/check-docs-and-layout.py` 与可选 `scripts/install-git-hooks.sh`（确认是否启用 `pre-commit`），核查并补齐 `CLAUDE.md`/`GEMINI.md -> AGENTS.md` 软链，并参考 [references/mechanical-guards-catalog.md](./references/mechanical-guards-catalog.md) 补齐语言原生架构/契约/高频回归守卫测试；
   - 将文档重组为 `docs/{specs,product-research,runbook,adr}/`，以 `docs/TREE.md` 为唯一双向校验索引；
   - **逐份对照基线补齐（防 Mode B 漏掉 Mode A 模板要素）**：瘦身 `AGENTS.md` 时须对照 [resources/AGENTS.md.tmpl](./resources/AGENTS.md.tmpl) 补齐全部契约指路与上述 4 条通用工程判断基线，并与该仓库特有的不可机械化安全/业务红线**取并集保留**；其余契约文档逐项核对 [references/audit-rubric.md](./references/audit-rubric.md) 的「七份契约基线对齐清单」；
   - 复用 **Mode C** 压缩 `docs/PROGRESS.md`。
4. **原子提交与实证验收汇报**：
   - 优先按「Commit 1：守卫脚本与测试 → 拿到真实短 SHA 写入 `docs/PROGRESS.md` → Commit 2：文档重组与看板」两步原子提交，**严禁在 `PROGRESS.md` 留下 `见提交` / `TBD` 等占位符**；
   - 运行守卫脚本与项目全量编译/测试（0 warning、0 失败、0 断链）；
   - 汇报改造前后 4 组精确 UTF-8 字节对比（默认入口 / 活跃文档 / 历史归档 / 全仓合计），并用实证说明留下的文本为何值得占用上下文窗口。

---

## Mode C：`docs/PROGRESS.md` 无损滚动压缩（Compact）

当守卫脚本输出 80% 温和提醒（`≥ 240` 行或 `≥ 13 KiB`）、撞上 100% 硬上限（`> 300` 行或 `> 16 KiB`），或作为 Mode B 的子步骤时执行：

1. **钉住无损历史指针**：记录当前完整版 `docs/PROGRESS.md` 所在的已提交 commit SHA（`git rev-parse --short HEAD`），在顶部与交接表标题写明 `git show <sha>:docs/PROGRESS.md`，确保零历史丢失。
2. **折叠已完结阶段**：将已结束里程碑的长篇过程说明收口为「里程碑总览表」中的 1 行摘要（含状态、提交区间与关键验证证据）。
3. **滚动修剪交接日志**：交接表仅保留最近约 8 条记录，每行严格 `≤ 600` UTF-8 字节（避免把多段日志塞进同一表格行）。
4. **保留现行活事实**：完整保留当前本机/生产环境实测事实、最新部署快照与未完成待办（未验证严禁标 `DONE`）。
5. **复验回绿**：运行 `python3 scripts/check-docs-and-layout.py`，确认 0 error 且 0 软警告。
