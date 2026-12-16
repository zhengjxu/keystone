---
name: repo-contracts-guard
description: >-
  跨语言仓库工程契约、静/热/冷文档分层（Spec、PROGRESS、docs/tasks/、docs/archive/）与机械防腐化护栏技能。适用场景：
  （1）开启新项目时一键初始化 AGENTS.md、TREE.md、PROGRESS.md、INTERFACE_CONTRACTS.md、specs、adr、runbook 与 pre-commit 守卫（Bootstrap 冷启动）；
  （2）审计与瘦身存量仓库膨胀文档，将可检查规则迁入可执行脚本与单测（Audit & Harden）；
  （3）Milestone 或并行单项结项时，将执行详单原文冷归档至 docs/archive/ 并折叠 PROGRESS.md 活看板（Compact & Archive）；
  （4）项目进行中将新踩的坑与工程教训按三层防复发精准沉淀，防止热区文档膨胀（Lesson Capture）。
---

# 仓库契约与机械防膨胀护栏（Repo Contracts Guard）

将面向智能体的非结构化散文转化为**静/热/冷分层清晰、版本可追溯、由代码与脚本机械守卫**的仓库契约体系——压低默认热启动上下文占用的同时，完整无损留存产品规格、开源调研与已结项执行事实。

## 核心原则

1. **机械强制优先于文字叮嘱**：凡能靠编译器、类型系统、Linter 或测试拦截的约束，一律优先转成可执行检查（报错写清改法），再删冗余文字。
2. **静 / 热 / 冷三层文档架构与两档执行记账**：
   - **静态真相源（`docs/specs/vX.Y-*.md`、`docs/adr/`）**：Spec 写清产品规格、**Milestone/Step 规划拆解**与可量化 DoD，定稿后作为稳定契约，**非需求或计划变更不动**（每大版本 1 份，评审避坑并入附录）；ADR 记录为何选 A 否决 B（旧篇标 `Superseded`/已被取代原文留档）。
   - **热区契约与手册**：其中 `AGENTS.md`、`docs/PROGRESS.md`、`docs/TREE.md`、`docs/INTERFACE_CONTRACTS.md` 为新会话**默认热启动 4 件套**，`README.md` 与 `docs/runbook/` 按需查阅；`README.md` 仅作项目总览与顶层导航（受 `≤ 120` 行 / `≤ 6 KiB` 及禁止直链 `docs/references/`、`docs/archive/` 守卫，**严禁充当影子 `TREE.md`**）；`INTERFACE_CONTRACTS.md` **不限总行数**，但机械禁止变更台账标题、禁止单行超 600 B、禁止围栏抄写源码/SQL DDL。
   - **活跃执行记账（两档共享同一套冷热分离闭环，仅热区容器粒度不同）**：
     - **档位 1（常规项目）**：在 `docs/PROGRESS.md` 保留项目总体态与**全部 Milestone 总览表**，同时直接在 `PROGRESS.md` 的活跃执行区展开当前在做的 Milestone 打勾与执行事实；某 Milestone 结项后，**原文切出归档至 `docs/archive/`**、在 `PROGRESS.md` 折叠为 1 行并开启下一 Milestone。
     - **档位 2（超大型 / 多子项目并行 / 重度记账）**：按需启用 `docs/tasks/`（扁平命名 `docs/tasks/<id>-<topic>.md`，模板见 [resources/TASK.md.tmpl](./resources/TASK.md.tmpl)，同一单项不同 topic 可拆多篇，不限体积，专门记录执行事实与流水账）；`docs/PROGRESS.md` 保留项目总览、全部 Milestone 总览与各活跃单项的 1 行汇总链接；单项/topic 结项后**同样原文不压缩迁入 `docs/archive/`**。
   - **冷归档区（`docs/archive/`、`docs/references/`、`docs/product-research/`、`docs/research/`、历史 Spec、`Superseded`/已被取代 ADR）**：**原文永久留存不压缩、豁免体积上限、永不默认加载**（外部拉取原件归 `docs/references/`，自研调研/问答笔记归 `docs/research/`），随时供核对历史事实与复盘，同时受 `docs/` 白名单、`TREE.md` 双向索引与全仓 **0 断链** 守卫。
3. **存量审计先评审再动手**：进入 Audit 模式时，必须先只读盘点并提交方案让用户 Review，**获批前严禁修改或删除任何文件**。
4. **全场景四条工程判断基线（Mode A 与 Mode B 均须落入 `AGENTS.md`，任何任务场景均无例外遵守）**：
   - **全场景契约与单一索引红线**：无论代码开发、调研分析、外部文档归档、笔记梳理还是配置变更，改协议、Schema、目录或核心接口前先就地更新契约；新增/迁移文档严禁平铺在 `docs/` 一级目录或自造野目录，统一登记 `docs/TREE.md`，`README.md` 禁当文件清单；重大折衷先落编号 ADR；
   - **小步串行与先核 Spec**：大任务拆小步、派活带可执行 DoD；验收先逐条核对 Spec 功能达成与强断言覆盖，再看测试绿灯与截图；
   - **同类通查**：指出一处遗漏须立即排查同类问题并一次补齐；
   - **三层防复发沉淀**：修 Bug/纠错后按下方三层自上而下闭环。

---

## 日常经验与教训沉淀：三层防复发（Lesson Capture）

项目进行中每修复一个棘手 Bug、被用户纠错、通过审查或踩到外部宿主怪癖时，**严格自上而下停在最高有效层级**：

1. **第 1 层 — 改类型 / 接口结构（上下文 0 B）**：通过强类型枚举、可失败构造器或 API 约束让错误在编译期/调用期根本写不出来。
2. **第 2 层 — 补机械守卫测试 / Linter + 脱敏夹具（上下文 0 B）**：落入原生守卫或回归单测并留存脱敏样本（`Fixtures/`），断言报错信息直接写明原因与改法。语言对照见 [references/mechanical-guards-catalog.md](./references/mechanical-guards-catalog.md)。
3. **第 3 层 — 必须落文字时按职责精准分流（严禁向热区塞流水账）**：
   - **权威现行文档（就地更新）**：外部协议与宿主怪癖 → `docs/INTERFACE_CONTRACTS.md`；架构取舍与否决方案 → `docs/adr/NNNN-*.md`；需求/计划变更与评审避坑 → 当期 `docs/specs/vX.Y-*.md`；可复用验收与排障步骤 → `docs/runbook/`；
   - **跨仓工程判断纪律**：仅当无法机械化且跨全仓反复适用时才写入 `AGENTS.md`（受 `≤ 100` 行 / `≤ 6 KiB` 守卫，满 80% 提醒，新增前先审视有无老规则已转测试可删）；
   - **执行过程与单次排错明细**：写入热区执行区（`PROGRESS.md` 或 `docs/tasks/`），结项原文迁 `docs/archive/`；行级改动留给原子 `Git Commit`（`PROGRESS.md` 仅留 1 行结果与短 SHA）。

---

## Mode A：新项目冷启动初始化（Bootstrap）

1. **确认最少必要信息**：项目名、初始版本号（默认 `v0.1`）、主技术栈、源码/测试根目录，及是否立即安装 Git `pre-commit` 与 Agent `Stop` 钩子。
2. **基于 `./resources/` 同时创建目录与初始契约文件**：
   - 根目录：`AGENTS.md`（[resources/AGENTS.md.tmpl](./resources/AGENTS.md.tmpl)）+ 软链 `CLAUDE.md`/`GEMINI.md -> AGENTS.md`；若为全新空白仓库，同时基于 [resources/README.md.tmpl](./resources/README.md.tmpl) 补齐最小 `README.md` 与 `.gitignore`（含 `*.sqlite*`/`.env`/`.DS_Store`）；
   - `docs/TREE.md`（[resources/TREE.md.tmpl](./resources/TREE.md.tmpl)）、`docs/PROGRESS.md`（[resources/PROGRESS.md.tmpl](./resources/PROGRESS.md.tmpl)）、`docs/INTERFACE_CONTRACTS.md`（[resources/INTERFACE_CONTRACTS.md.tmpl](./resources/INTERFACE_CONTRACTS.md.tmpl)）；
   - `docs/specs/{{VERSION}}-<slug>-spec.md`（[resources/SPEC.md.tmpl](./resources/SPEC.md.tmpl)）、`docs/adr/README.md`（[resources/ADR_README.md.tmpl](./resources/ADR_README.md.tmpl)）、`docs/runbook/acceptance.md`（[resources/ACCEPTANCE_RUNBOOK.md.tmpl](./resources/ACCEPTANCE_RUNBOOK.md.tmpl)）；
   - **空白仓路径对齐（防 Day-0 过期报错）**：`docs/TREE.md` 中只保留磁盘**实际已存在**的条目——若 `{{MANIFEST_FILE}}`、`{{SRC_DIR}}/`、`{{TESTS_DIR}}/` 在冷启动时尚未建立，要么一并创建脚手架，要么先从 `TREE.md` 移除对应行，待创建时补登；
   - *按需目录*：`docs/references/`、`docs/research/`、`docs/product-research/`（[resources/PRODUCT_RESEARCH.md.tmpl](./resources/PRODUCT_RESEARCH.md.tmpl)）、`docs/tasks/`（[resources/TASK.md.tmpl](./resources/TASK.md.tmpl)）与 `docs/archive/` 均按需创建，不放空壳 `.gitkeep`，且在无文件时勿用裸目录反引号写入 `TREE.md`。
3. **安装可执行守卫脚本与双层钩子**：复制 [scripts/check_docs_and_layout.py](./scripts/check_docs_and_layout.py) → `scripts/check-docs-and-layout.py`、[scripts/install_git_hooks.sh](./scripts/install_git_hooks.sh) → `scripts/install-git-hooks.sh` 与 [scripts/install_agent_hooks.sh](./scripts/install_agent_hooks.sh) → `scripts/install-agent-hooks.sh`（赋 `+x`，注意连字符文件名）；按需配 `.docguard.json`（键名速查见 [references/audit-rubric.md](./references/audit-rubric.md)）并登记 `TREE.md`；获批则装 Git `pre-commit` 与工作区 Agent `Stop` 钩子（`.agents/hooks.json` / `.claude/settings.json`，拦截非提交回合偏离）。
4. **Day 0 绿灯验收**：运行 `python3 scripts/check-docs-and-layout.py`，确认 0 error / 0 warning。

---

## Mode B：存量项目审计与机械化瘦身（Audit & Harden）

执行前先读 [references/audit-rubric.md](./references/audit-rubric.md)。

1. **只读盘点（严禁先改文件）**：统计所有 `.md`/规则/仓内 Skill 的行数与 UTF-8 字节数，按「重复代码 / 可机械化 / 不可简化判断与历史资产」三分类，向用户提交清晰的 **原文冷归档（`docs/product-research/`、`docs/research/`、`docs/archive/`、旧 Spec、`Superseded` ADR） / 合并去重 / 仅删废置一次性日志** 方案与守卫清单。
2. **等待用户明确拍板**后动手。
3. **先建护栏 → 再重组去重与基线对齐**：
   - 安装 `scripts/check-docs-and-layout.py`、可选 `scripts/install-git-hooks.sh` 与 `scripts/install-agent-hooks.sh`（**注意**：`pre-commit` 与 Agent `Stop` 钩子留到步骤 4 全量文档重组完且验证绿灯后再启用，避免 Commit 1 提交守卫脚本时被尚未瘦身的旧文档拦下），补齐 `CLAUDE.md`/`GEMINI.md -> AGENTS.md` 软链，并参考 [references/mechanical-guards-catalog.md](./references/mechanical-guards-catalog.md) 补齐语言原生守卫单测；
   - 按 `docs/{specs,product-research,runbook,adr}/`（及按需 `docs/references/`、`docs/research/`、`docs/tasks/`、`docs/archive/`）重组，以 `docs/TREE.md` 为唯一双向校验索引；
   - **逐份对照基线补齐**：瘦身 `AGENTS.md` 须对照 [resources/AGENTS.md.tmpl](./resources/AGENTS.md.tmpl) 补齐全部契约指路与 4 条通用工程判断基线，并与目标仓特有安全/业务红线**取并集保留**；逐项核对 [references/audit-rubric.md](./references/audit-rubric.md) 的七份契约基线清单；
   - 复用 **Mode C** 将旧 `PROGRESS.md` 中已完结的详细历史流水账原文归档至 `docs/archive/` 并折叠看板。
4. **两步原子提交与实证汇报**：
   - 优先「Commit 1：守卫脚本与测试（若已装钩子可临时带 `SKIP_DOC_GUARDS=1`）→ 拿到真实短 SHA 填入 `docs/PROGRESS.md` → Commit 2：文档重组与看板 → 启用 `pre-commit`」，**禁留 `见提交` / `TBD` 占位符**；
   - 运行守卫与全量编译/测试（0 warning、0 失败、0 断链），汇报 4 组前后 UTF-8 字节对比与剩余文本上下文价值论证。

---

## Mode C：结项冷归档与 `docs/PROGRESS.md` 折叠（Compact & Archive）

当某个 Milestone / `docs/tasks/` 单项完成结项，或 `check-docs-and-layout.py` 输出 80% 温和提醒（`≥ 240` 行或 `≥ 13,107 B`） / 撞上 100% 硬拦截（`> 300` 行或 `> 16,384 B`），或作为 Mode B 子步骤时执行：

1. **原文冷归档（不丢失任何可核查事实，且保持 0 断链）**：
   - **档位 1（`docs/PROGRESS.md` 内活跃 Milestone 结项）**：将已完成 Milestone 的完整执行清单与实测记录原文切出至 `docs/archive/<milestone>-execution-log.md`（顶部标 `[历史归档]`）；**因文件从 `docs/` 第 1 层移入第 2 层，须给切出内容中的相对链接统一补一层 `../`**（如 `specs/` → `../specs/`、`INTERFACE_CONTRACTS.md` → `../INTERFACE_CONTRACTS.md`、`../` → `../../`）；
   - **档位 2（`docs/tasks/` 单项或单 topic 结项）**：将对应 `docs/tasks/<id>-<topic>.md` 头部状态改为 `[历史归档]` 后**原文不压缩移入 `docs/archive/`**（同属第 2 层，内部相对链接不变；若同一 Milestone 下仅部分 topic 先结项，在 `PROGRESS.md` §4 将已结项 topic 链接更新为 `archive/...`，其余活跃 topic 保持不变）；
   - 同时在 `PROGRESS.md` 保留折叠前完整快照 `git show <sha>:docs/PROGRESS.md` 指针作双保险。
2. **折叠活看板并保持总览完整**：在 `docs/PROGRESS.md` 保留项目总体态与**全部 Milestone 总览表**（已结项 Milestone 折叠为 1 行，附 `docs/archive/...` 链接与真实 commit SHA），清空热区中已结项条目，交接日志滚动保留近 8 条（每行 `≤ 600` B）。
3. **同步索引与复验**：同步更新 `docs/TREE.md`（从活跃区迁入 `docs/archive/` 归档表；若最后一个 `docs/tasks/*.md` 已移走导致空目录消失，确认 `TREE.md` 无裸目录反引号残留），运行 `python3 scripts/check-docs-and-layout.py` 确认 0 error、0 断链且 0 软警告。
