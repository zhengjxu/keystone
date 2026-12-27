# context_infra 调研与演进记录：Context as Infra 思考与 repo-contracts-guard Skill 升级复盘

> **文档状态**：`[技术调研]`（永不默认加载，原文永久留存免体积上限）  
> **关联索引**：[全仓目录与索引](../TREE.md) · [项目宪章 CORE](../CORE.md) · [v0.1 基线 Spec](../specs/v0.1-context-infra-spec.md) · [ADR-0001](../adr/0001-go-single-binary-zero-frontmatter-companion-site.md) · [ADR-0002](../adr/0002-unified-skill-absorbing-repo-contracts-guard.md) · [想法收件箱](../IDEAS.md)

---

## 1. 思考起点：从“跨 Agent 上下文交接”走向「Context as Infra」

2026-12-25 至 2026-12-26，我们围绕多 Coding Agent（Codex / Claude Code / Antigravity）长期协同开发时的上下文管理痛点，完成了一次从「方法论剖析 → Skill 升级实测 → 伴生文档框架立项」的完整推演。

触发点来自两个并行的观察：
1. **对标外部最佳实践（PGSTY / Mimus 与 OINK 框架）**：研读老冯关于原生黑板模式、一人数据库公司工程管理与 OINK 伴生文档框架的三篇实战总结（原件存于本机 `/Users/bytedance/Desktop/Repos/26.agent_flow/`），提炼出三条直击 AI 工程本质的原则：
   - **省注意力（*Attention is all you need*）**：AI 时代最稀缺的不是算力，而是人的注意力带宽。与其在项目根目录翻散装草稿或逐行读代码 diff，不如用伴生文档站作为人与 Agent 之间的沟通与验收界面——左目录、右大纲、中间架构图与对比表，扫一眼拍板或打回；
   - **给 Agent 立法与续命（软件的 DNA）**：大模型本身人人可订阅、没有壁垒；跨会话不失忆靠的是把使命愿景、模块边界、接口契约、ADR 决策与规格沉淀成越用越厚的 **Context（环境资产）**；
   - **信任硬通货**：清爽、零断链、可直接输出 `.md` 原文的文档站，既写给人看，也写给外部评审 Agent 看。
2. **反观自身多仓实践（`25.agent_bridge`、`22.project_manage`、`ole-alert-governance`）**：
   - `AgentBridge` 解决了跨桌面端 Agent 通信与任务编排的“人肉总线”问题，但上下文持久化与跨会话接力归根结底依赖仓库内的工程文档质量；
   - 既有仓库普遍存在几处共性短板：单篇 Spec 越滚越大、小改造直接改大 Spec 导致历史漂移、缺少独立的宪章与低摩擦想法收件箱、缺少面向人类“10 秒看清全局”的驾驶舱首页，且随着文档增多，Agent 每次新开会话极易盲目全量加载拖爆上下文。

---

## 2. 第一阶段落地：`repo-contracts-guard` Skill 升级与实证结果

在立项 `context_infra` 之前，我们先对既有 `repo-contracts-guard` Skill（源仓 `/Users/bytedance/.cc-switch/skills/repo-contracts-guard`，核心提交 `24b2d93` 及后续增量 `250ad15` / `2004aa9` / `44de9d7`）完成了一次系统性架构升级，核心改动与实测结果沉淀如下：

### 2.1 六项核心设计升级
1. **L0 / L1 / L2 渐进式披露路由（控量加载）**：
   - **L0 必读极薄入口**：`AGENTS.md`（≤ 150 行 / ≤ 10 KiB，`CLAUDE.md`/`GEMINI.md` 软链至此）+ `docs/CORE.md`（≤ 100 行 / ≤ 6 KiB，只要存在则必读）；
   - **L1 人类驾驶舱与检索地图**：`docs/PROGRESS.md`（≤ 300 行 / ≤ 16 KiB，顶部 10~15 行固定为「驾驶舱速览」：当前运行态 / AI 在干啥 / 等人工拍板与验收 / 全景入口）+ 仓库版 `llms.txt` 化的 `docs/TREE.md`（由热到冷分区，每条强制附检索导向一句话摘要）+ 专题单表索引 `docs/IDEAS.md`、`docs/adr/README.md`；
   - **L2 命中按需加载**：`docs/INTERFACE_CONTRACTS.md`、`docs/ARCHITECTURE.md`、`docs/specs/`、`docs/adr/NNNN-*.md`、`docs/runbook/`、`docs/tasks/`，严禁开局全量灌入。
2. **宪章与技术架构严格分离**：
   - 将使命愿景、核心原则、价值观优先级、明确长期非目标与人机裁决边界独立抽进 `docs/CORE.md`；
   - `docs/ARCHITECTURE.md` 仅承载系统全景图、Mermaid 数据流、子系统边界与演进路线，不再混入散文愿景。
3. **想法漏斗 `docs/IDEAS.md` 人机权责明晰**：
   - 一行一条收件箱（`IDEA-001` 编号，状态 `inbox` / `assessing` / `go` / `parked` / `killed`）；
   - `inbox` 人与 Agent 均可 5 秒低摩擦追加（不塞进 `PROGRESS.md` 也不烂在聊天记录里）；进入调研标 `assessing` 并外链 `docs/research/`；**`go` / `parked` / `killed` 终态拍板权严格归人**。
4. **基线主 Spec + 轻量增量 Spec + 双轨冷热代谢（Mode C-1 / C-2）**：
   - 活跃执行记账区分两档：常规单线用 `PROGRESS.md` §3，多线并行 / 疑难排查 / AI 全自主运行落盘 `docs/tasks/<id>-<topic>.md`（不硬套僵硬模板，强调每完一小步实时刷新思路/改动/进度并同步驾驶舱）；结项走 **Mode C-1** 原文扁平迁入 `docs/archive/`（第 2 层扁平保 0 断链）；
   - 新 Feature / 架构小改 / 故障语义变更优先新建 50~120 行轻量增量 Spec，触达任一合并门槛（大版本封板 / `docs/specs/` 活跃数 `> 4` / 新旧增量 Spec 互相覆盖）即走 **Mode C-2** 合入基线主 Spec 并将原文无损归档至 `docs/archive/`。
5. **调研收口与全场景 `Spec-Anchored` 铁律**：
   - 新仓竞品对比、技术调研与外部原件统一落盘 `docs/research/`（状态列以 `[竞品对比]` / `[技术调研]` / `[外部原件]` 区分），守卫向后兼容旧仓 `docs/product-research/`、`docs/references/`；
   - 明确 `Spec-Anchored` 铁律及轻量豁免边界（只读问答、常规跑测、不改既定行为与契约的 Bug 纠偏修复免造新 Spec），同时放开 `README.md` 面向人类的默认行数/字节限制，但保留 0 断链与防逐文件清单化守卫；
   - 会话结束前固化 **6 类全状态面收口**核对（`tasks/`、`PROGRESS.md`、`IDEAS.md`、活跃 Spec、`adr/README.md` 与 `Superseded` 双向标、`TREE.md`）。
6. **三层防复发沉淀与机械守卫收严**：
   - 明确“① 改类型/结构 → ② 补机械守卫测试与脱敏夹具 → ③ 精准分流落文字”三层闭环，并补齐 Git `pre-commit` 与工作区 Agent `Stop` 双层钩子。

### 2.2 三层实证验证数据
- **真实仓库与合成矩阵**：在 3 个真实业务仓及多组边界合成夹具上验证通过（并修清了初版模板中 `TREE.md.tmpl` 裸目录反引号误报、`docs/product-research/` 向后兼容冲突等细节）。
- **盲测 Subagent A/B 对比实验**：构造内容等价的对照组（旧扁平文档结构）与实验组（新版 L0/L1/L2 渐进披露结构），派盲测 Subagent 执行相同工程理解与定位任务，结果显示在结论准确率一致的前提下：
  - Agent 读取的 **`.md` 字节数下降 54.4%**；
  - Agent 的 **总读取字节数下降 77.6%**。
- **独立对抗审查**：经独立审查 Subagent 逐项核查语义一致性与目标对齐度，修正全部 P1/P2 后复审 0 P1 / 0 P2 通过。

### 2.3 遗留给 `context_infra` M3 修复的已知存量缺陷
- `repo-contracts-guard` 后续增量提交 `44de9d7` 将 Python 守卫 `check_docs_and_layout.py` 扩展至 1,676 行且尚缺独立单元测试套件；其中新增的 `check_adr_index_and_superseded_sync` 在扫描缺少「状态」列的存量 `docs/adr/README.md`（如 `22.project_manage`）时会产生 8 条误报。
- 该问题已明确纳入 `context_infra` `v0.1` M3（Go 原生 `internal/guard` 守卫引擎 + 完整单测矩阵）的必修复回归项。

---

## 3. 第二阶段演进：升级为「Context as Infra」伴生框架的思考与三次关键纠偏

在 `repo-contracts-guard` 跑顺纯 Markdown 侧之后，我们进一步思考：**是否要把这套工程记忆底座升级为类似 OINK 的「Context as Infra」伴生文档框架（人读网站，Agent 读 Markdown）？**

围绕这一问题，我们经历了与 Claude Code 的多轮碰撞及**三次决定产品气质的关键纠偏**（记录于此，防止后续会话重走弯路）：

### 3.1 三次关键纠偏
1. **纠偏一：剥离“多仓项目管理看板”与“纯 Linter CLI”误区**
   - 讨论中途一度滑向“跨仓聚合看板（对标 Backlog.md）”和“把精力全放在做强力 CLI 检查器”。
   - 校准结论：**不需要跨仓聚合，也不做项目管理**；核心形态就是**单仓伴生文档框架**——每个仓库都有自己干净的伴生网站，人读网站省注意力，Agent 读纯 Markdown 续命。
2. **纠偏二：回归“自用提效第一性原理”，放弃竞品争胜思维**
   - 讨论中途一度带着“怎么跟 OINK 错位竞争、怎么对外抢 GitHub Star”的视角评估路线。
   - 校准结论：**做这个工具的唯一目的是让自己每天指挥多 Agent 研发更顺手、更省注意力、更提效；开源纯粹是为了顺手分享，不为了跟谁比胜负。**
3. **纠偏三：果断砍掉“炫技型重状态机”，死守克制与零维护税**
   - 脑爆中曾出现一组听起来很酷的方案：内容哈希印章（改字即碎）、网页划线直连 AgentBridge 返工、逐句手写出处标记（人拍板/机器验证/Agent 推断）等。
   - 冷静拆解后全部否决（已记入 [IDEAS.md](../IDEAS.md) `IDEA-004` `killed`）：
     - 网页直连原会话返工难以可靠追踪会话归属（Git 只记人名不记会话 ID）、正文改动后锚点极易漂移，还会把一个干净只读的伴生站绑死在 AgentBridge 运行时与写锁上；
     - 实测本仓类项目（`25.agent_bridge` 近 40 次提交中 36 次动了文档），**维护文档本身已经在消耗精力**，绝不能再叠加任何手写元数据税。

### 3.2 与 OINK 的关系及四条实现路线对比

| 路线 | 核心做法 | 优势 | 为何未选 / 适用定位 |
| :--- | :--- | :--- | :--- |
| 直接改仓接 OINK（Hugo 主题） | 源仓库改用 `content/`，每页加 YAML Frontmatter，每目录补 `_index.md` | 直接获得 OINK 全部排版、主题与搜索能力 | 实测 `25.agent_bridge` 34 篇文档零页头、7 子目录无 `_index.md`、24 条源码外链；长期给所有 Agent 强加 Hugo 语法税，破坏纯 Markdown 零侵入原则 |
| 影子站点借壳 OINK | 源文档不改，预览时生成临时副本喂给 Hugo + OINK 渲染 | 不污染源文档，借用 OINK 前端 | 仍强依赖本机安装 Hugo，且工程驾驶舱首页、冷热默认折叠与源码外链胶囊受制于通用 Hugo 模板 |
| 保留两套独立 Skill | 留着 `repo-contracts-guard`，另建伴生站 Skill | 改造旧 Skill 零变动 | 两份 Skill 重复定义同一套目录与归档契约，长期必然漂移 |
| **选定方案：Go 单二进制轻量自研 + 单一统一 Skill** | **`context-infra`（`init`/`dev`/`build`/`check`）+ `go:embed` 嵌入式极简前端 + 仓内唯一 Skill** | **零 Frontmatter、零 Hugo/Node/CDN 依赖、原生懂工程栏目与冷热分层、人机共用单一真相源** | **最终拍板方案（见 [ADR-0001](../adr/0001-go-single-binary-zero-frontmatter-companion-site.md) & [ADR-0002](../adr/0002-unified-skill-absorbing-repo-contracts-guard.md)）** |

**对外部优秀实现的“取 20% 精华、弃 80% 包袱”策略**：
- **明确借鉴**：纯 Markdown 零锁死理念、类 Mimus SPEC 的克制工程排版、全本地零 CDN 交付、无词典扫描式本地检索思路（中文重叠二元组 + 英文边界 + 代码标识符字面命中）；
- **明确放弃**：通用博客/游记地图/社交嵌入卡片/音视频播放器/评论区/多语言出版/十几套主题市场。

---

## 4. 最终拍板落点与后续执行锚点

本次全部思考与演进结论已严格按“每类内容只有一个去处”落锚至本仓受管文档：
- 使命、优先级与长期非目标 → [docs/CORE.md](../CORE.md)
- 产品规格（F1–F6）、M0–M4 拆解与 6 条可量化 DoD → [docs/specs/v0.1-context-infra-spec.md](../specs/v0.1-context-infra-spec.md)
- Go 单二进制模块拓扑与只读/零 CDN 边界 → [docs/ARCHITECTURE.md](../ARCHITECTURE.md)
- `init` / `dev` / `build` / `check` 命令契约与纯 Markdown 降级规则 → [docs/INTERFACE_CONTRACTS.md](../INTERFACE_CONTRACTS.md)
- 技术栈与统一 Skill 决策留痕 → [ADR-0001](../adr/0001-go-single-binary-zero-frontmatter-companion-site.md)、[ADR-0002](../adr/0002-unified-skill-absorbing-repo-contracts-guard.md)
- 待定轻想法与已否决方案死因 → [docs/IDEAS.md](../IDEAS.md)（`IDEA-001`~`IDEA-004`）
