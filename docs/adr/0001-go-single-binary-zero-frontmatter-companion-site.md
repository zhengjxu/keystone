# ADR-0001: 采用 Go 单二进制自包含实现零侵入工程伴生文档框架

- **状态**：Accepted
- **日期**：2026-12-26

## 背景（Context）
我们需要一个服务于单个代码仓库的“人读网站，Agent 读 Markdown”伴生文档框架，核心目标是让自己日常指挥多 Coding Agent 迭代与验收时省注意力、提效率。现有仓库（如 `25.agent_bridge`）已沉淀了一套纯 Markdown 工程记忆结构（`AGENTS.md` + `docs/{CORE,PROGRESS,TREE,IDEAS,ARCHITECTURE,INTERFACE_CONTRACTS}.md` + `docs/{specs,adr,tasks,runbook,research,archive}/`），全仓零 YAML Frontmatter、零 `_index.md`、且含指向 `docs/` 外源码文件的相对链接。

## 决策（Decision）
采用 **Go 单二进制（`context-infra`）+ `go:embed` 嵌入式轻量前端**自包含实现本框架：
1. 零外部运行时依赖（无需安装 Hugo、Node、npm 或 Python 即可运行 `dev`/`build`/`check`/`init`）；
2. 直接只读解析纯 Markdown 仓库，原生理解工程记忆栏目与冷热分区，绝不要求源文档添加 Frontmatter 或 `_index.md`；
3. 静态资产（精简 CSS、亮暗主题、本地中文+标识符检索 JS、本地 Mermaid）全量本地内嵌，零外网 CDN；
4. 可借鉴 OINK / Mimus SPEC 的排版品味与无词典扫描式本地检索思路，但按自身克制需求独立实现，不背通用博客/官网出版包袱。

## 否决的备选方案（Rejected Alternatives）
- **直接改用 OINK/Hugo 托管源仓库文档**：需为每篇文档增加 Frontmatter 并为每个子目录补 `_index.md`，带来持续的 Agent 写文档语法税，并与现有目录守卫冲突。
- **使用 OINK 作为影子站点外部渲染壳**：需要用户安装并维护 Hugo 运行时，且工程专属首页（驾驶舱速览、冷热折叠、源码外链胶囊）受限于通用 Hugo 主题模板。
- **Node/TypeScript 或 Python Web 框架实现**：引入运行时版本管理与三方包安装摩擦，不如 Go 单二进制“编译即分发、敲一条命令毫秒级开站”省心。

## 后果与约束（Consequences & Invariants）
- 前端实现必须严格克制：只做 1 套亮色 + 1 套暗色高质感工程排版、三栏大纲、本地搜索、Mermaid 与原文查看，严禁滑向造大而全的博客/CMS 框架；
- 自动化测试必须机械守死“零外网 CDN 资源引用”和“目标仓库只读不污染”两条红线。
