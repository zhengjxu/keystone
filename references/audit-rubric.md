# 存量仓库审计与瘦身标准（Mode B 参考手册）

在执行 **Mode B（存量项目审计与机械化瘦身）** 时按本手册完成三分类盘点、用户 Review 门禁、七份契约基线对齐与改造前后实证汇报。

---

## 1. 三分类盘点标准

全量盘点仓库中所有 `.md`、规则文件（`AGENTS.md`、`CLAUDE.md`、`GEMINI.md`、`.cursorrules`、`.agents/rules/*`）及仓内技能文件，逐文件记录 `(路径, 行数, UTF-8 字节数)` 并将核心陈述归类：

| 类别 | 判定特征 | 处置动作 |
| :--- | :--- | :--- |
| **1. 重复代码 / 类型** | 大段抄写结构体/枚举/接口/SQL DDL、与真实磁盘易漂移的手工文件列表、重复复述源码里的默认值 | 删除抄写代码块，改为 1 行「权威源码路径映射表」；目录清单统一交给双向守卫的 `docs/TREE.md` |
| **2. 可机械强制执行** | 目录深度、禁入临时/敏感文件、模块依赖方向、禁用不安全 API/UI 写法、工具/RPC 跨端同步、0 断链、反流水账与看板体积 | **先**转化为编译器类型、Linter、原生架构测试或 `scripts/check-docs-and-layout.py`（报错写清改法），**再**删掉冗余文字或浓缩为指向测试名的 1 句话 |
| **3. 不可简化判断 / 历史资产** | 为什么选 A 否决 B（`ADR`）、外部宿主/平台未公开怪癖、静态产品规格与 Milestone/DoD（`Spec`）、开源竞品调研（`product-research`）、已结项执行事实记录（`archive`）、可复用运维/验收步骤（`runbook`）、无法机械化的审查纪律（`AGENTS.md`）、当前实时态（`PROGRESS.md` / `tasks`） | **静/热/冷分层留存**：现行热区契约就地去重保持精炼；历史 Spec、开源调研、`Superseded` ADR 与已结项执行详单**原文迁入冷归档区**，豁免体积上限、移出默认必读入口 |

---

## 2. 默认护栏预算基线与 `.docguard.json` 速查

| 文档 / 范围 | 默认机械规则 | 设计原因 |
| :--- | :--- | :--- |
| `README.md` | **80% 温和提醒**；**100% 硬拦截**（默认 `> 120` 行或 `> 6,144` B）；禁止直链 `docs/references/`、`docs/archive/` 下的单文件 | 防止 `README.md` 演变成重复维护的影子 `TREE.md` |
| `AGENTS.md` | **80% 温和提醒**（`≥ 80` 行或 `≥ 4,915` B）；**100% 硬拦截**（`> 100` 行或 `> 6,144` B） | 每次会话默认全量注入；照顾中文 UTF-8 字节余量，保留全部契约指路 + 全场景 4 条通用基线 + 项目特有红线 |
| `docs/PROGRESS.md` | **80% 温和提醒**（`≥ 240` 行或 `≥ 13,107` B）；**100% 硬拦截**（`> 300` 行或 `> 16,384` B）；单行 `≤ 600` B | 保留项目总览、全部 Milestone 总览态、活跃执行区与近 8 条交接；满 80% 提醒走 Mode C 将已结项详单冷归档至 `docs/archive/` |
| `docs/INTERFACE_CONTRACTS.md` | **不限制总行数/总字节**；单行 `≤ 600` B；禁止 `#` 标题含 `接口变更台账`/`Change Ledger`/`Changelog`；禁止围栏内抄写源码/DDL 声明 | 随系统接口规模自然增长，同时机械堵死流水账与过时抄码 |
| `docs/TREE.md` | **不限制总行数/总字节**；强制与磁盘文件/子系统目录双向同步（支持中文/Unicode 文件名） | 全仓唯一权威索引，冷热迁移双向零漂移 |
| `docs/tasks/*.md`（档位 2 按需启用） | **不限制体积**（专记并行单项/topic 过程与事实核对）；受 `docs/` 2 层深度与 `TREE.md` 同步守卫 | 放开单篇活跃记账自由度，结项时原文迁入 `docs/archive/` 即可 |
| 现行 ADR（`docs/adr/*.md`，不含 `README.md` 与已取代旧篇） | 单篇 `≤ 6,144` UTF-8 字节（仅按头部显式状态行判定 `Superseded`/已被取代） | 倒逼每篇 ADR 聚焦「背景 / 决策 / 否决方案 / 后果与约束」，不写迭代流水 |
| 冷归档区（`docs/archive/`、`docs/references/`、`docs/product-research/`、`docs/research/`、归档 `docs/specs/`、`Superseded`/已被取代 ADR） | **不限制体积**（原文永久留存）；**仍强制 0 断链与 `TREE.md` 同步** | 随时原样核对历史事实与外部原件，且永不默认挤占热区上下文 |
| 仓库卫生 | `docs/` 最大深度 `≤ 2`；`docs/` 一级目录文件白名单（默认仅 `PROGRESS.md`/`TREE.md`/`INTERFACE_CONTRACTS.md`）与子目录白名单；根目录文件白名单；`CLAUDE.md`/`GEMINI.md` 软链指向 `AGENTS.md`；禁跟踪 `*.sqlite*`/`*.db`/`*.sock`/`*.tmp`/`*.log`/非包管理 `*.lock`/`.DS_Store`/`.env` 及除示例模板外的 `.env.*` | 从源头机械拦截目录野生长与仓腐化 |
| 运行期钩子（可选） | `install-agent-hooks.sh` 安装 Antigravity（`.agents/hooks.json`）与 Claude Code（`.claude/settings.json`）`Stop` 钩子，调用 `--hook antigravity-stop\|claude-stop` | 拦截**不执行 `git commit`** 的日常会话偏离，写错当场打回，消灭破窗效应 |

### `.docguard.json` 常用覆盖键速查（放在仓库根目录并登记进 `docs/TREE.md`）

> 凡以 `extra_` 开头的列表键（如 `extra_allowed_root_files`、`extra_banned_active_patterns`）会**追加合并**到默认值，无需抄写整张默认表；不带 `extra_` 则整体覆盖。

| 键名 | 类型 | 典型用途 |
| :--- | :--- | :--- |
| `require_harness_symlinks` | `bool` | Windows 或单 Harness 仓设为 `false`（仍会校验 `AGENTS.md` 存在） |
| `extra_allowed_root_files` / `allowed_root_dirs` | `string[]` | 放行额外根配置文件（如 `vitest.config.ts`）或锁定顶层目录白名单 |
| `allowed_docs_root_files` / `extra_allowed_docs_subdirs` | `string[]` | 限制 `docs/` 第一层文件与受管子目录白名单（设 `[]` 可显式关闭） |
| `readme_max_lines` / `readme_max_bytes` / `readme_banned_link_prefixes` | `int` / `string[]` | 调整 `README.md` 反清单化预算与禁止直链的冷归档目录前缀（设 `0` / `[]` 关闭） |
| `source_roots` / `two_level_source_roots` | `string[]` | 配置需登记进 `TREE.md` 的源码根与二级子系统目录（默认仅 `["Sources"]` 检二级） |
| `extra_ignored_dir_names` | `string[]` | 额外跳过目录（如 `.cache`、`vendor`） |
| `archive_prefixes` / `archive_paths` | `string[]` | 扩充免体积限制的冷归档目录或单文件 |
| `extra_banned_active_patterns` | `({pattern, reason}\|string)[]` | 封杀某条已证实错误/过时的历史说法回流到活跃文档 |

```json
{
  "extra_allowed_root_files": ["vitest.config.ts", "playwright.config.ts"],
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
   - **合并去重**（Plan 避坑并入 Spec 附录、合同去流水账、旧 `PROGRESS.md` 走 Mode C 归档折叠）
   - **删除**（仅限毫无事实留存价值的废置空壳/重复操作单，逐条说明理由）
3. 拟新增的机械守卫列表与项目阈值调整建议。

获得用户明确确认后再开始执行。

---

## 3.5 七份契约基线对齐核对清单（Mode B 执行必核，防漏掉 Mode A 模板要素）

| 文件 | 必须保留/补齐的基线要素 | 常见漏项 |
| :--- | :--- | :--- |
| `AGENTS.md` + 软链 | ① `CLAUDE.md`/`GEMINI.md -> AGENTS.md` 软链；② 全部现行契约与 Spec 指路（注明冷归档区永不默认加载）；③ 全场景 4 条通用工程判断（**无论任何任务场景均遵守目录与单一索引红线**、**小步串行与先核 Spec 再看绿灯/截图**、**同类通查**、三层防复发沉淀）；④ 无论是否 `git commit` 交付前均跑守卫；⑤ **保留该仓特有的不可机械化业务/安全红线** | 只留项目红线，漏掉「全场景遵守」「非提交也跑守卫」或「先核 Spec 再看绿灯」 |
| `README.md` | 顶层项目简介、导航链接与快速验证命令，含防清单化注释，不重复列举逐个文档 | 膨胀成影子 `TREE.md`，与 `docs/TREE.md` 长期漂移 |
| `docs/TREE.md` | 当前版本号、静/热/冷分层索引、`docs/tasks/`（若有）与 `docs/archive/` 归档表、模块边界表 | 漏登 `.docguard.json`、测试夹具，或按需空目录误留裸反引号 |
| `docs/PROGRESS.md` | 项目总览态、**全部 Milestone 总览表**（含归档链接与真实短 SHA）、活跃执行区、近 8 条滚动交接、无损历史指针（`git show <sha>`） | 留下「见提交」/「TBD」占位符、删掉已完成 Milestone 总览行或单行超 600 B |
| `docs/INTERFACE_CONTRACTS.md` | §1 权威源码映射表、跨进程协议/错误码、外部宿主怪癖；无抄码块、无变更台账标题 | 仍残留旧接口变更台账标题或围栏代码定义 |
| `docs/specs/vX.Y-*.md` | 顶部 `[现行最新 · vX.Y]` 或 `[历史归档]` 状态标、静态契约边界说明、Milestone/Step 拆解、DoD 清单、评审避坑附录 | 历史 Spec 漏写归档标导致误检，或把 Spec 当执行日志频繁改写 |
| `docs/adr/README.md` | 决策索引表 + 新增 ADR 标准模板 + `Superseded`/已被取代留档说明 | 被取代旧 ADR 被误删或未在头部状态行标明取代关系 |
| `docs/runbook/acceptance.md` | 可复用的验证命令、可选 `install-git-hooks.sh` 说明与排障经验 | 混入一次性历史验收流水快照（应归 `docs/archive/`） |

---

## 4. 验收实证报告格式

全部构建、测试与守卫跑绿后，用改造前基准 commit 对比改造后提交，给出一张 4 项实证对比表：
1. **默认热启动 4 件套**（`AGENTS.md` + `docs/PROGRESS.md` + `docs/TREE.md` + `docs/INTERFACE_CONTRACTS.md`）：字节变化与降幅（`-%`）；
2. **全仓活跃面向智能体文档**（不含冷归档区）：字节变化与降幅（`-%`）；
3. **完整留存的冷归档资产**（`docs/archive/` + `docs/product-research/` + `docs/research/` + 历史 Spec + `Superseded` ADR）：保留字节数（明确标注按需核查、不默认加载）；
4. **全仓 Markdown 合计**：文件数、总行数与总字节数变化。

最后用 3 条精炼结论说明：**剩下来的每一类文本为什么无法被代码/测试替代、确实值得占用上下文窗口**。
