<!-- 单一文件索引在 docs/TREE.md，受 scripts/check-docs-and-layout.py 机械守卫；本文件面向人类读者做项目介绍与顶层导航，严禁维护全仓逐文件清单 -->
# context_infra

> 当前版本：`v0.1`（M0–M4 全部完成：`keystone serve` 实时伴生站、本地秒搜、`keystone build` 离线静态导出、`keystone check` 原生守卫、`keystone init` 骨架与统一 Skill `skills/keystone/`）· 克制的**工程记忆专属伴生文档框架**（Go 单二进制）——**人读网站，Agent 读 Markdown**。

`context_infra` 将单个代码仓库内的纯 Markdown 工程记忆（`AGENTS.md`、`CORE`、`PROGRESS`、`TREE`、`IDEAS`、`ARCHITECTURE`、`INTERFACE_CONTRACTS`、`specs/`、`adr/`、`tasks/`、`runbook/`、`archive/`）**零改造、零 Frontmatter、零外部运行时依赖**地呈现为干净顺手的本地伴生网站与离线静态站，并将同一套 **Context 防腐蚀机械守卫**与**统一 Agent Skill**（承接并升级 `repo-contracts-guard`）收口在同一底座中。

## 设计理念

- **自用提效优先**：核心指标是每天指挥多 Agent 工程迭代时真省注意力、验收顺手、文档不腐烂；开源只是顺手分享。
- **纯 Markdown 零锁死**：无需 YAML Frontmatter、无需 `_index.md`、无需私有语法，离开本工具在 GitHub / IDE / Agent 中裸看依然 100% 干净。
- **单仓伴生、克制轻巧**：一个 Go 单二进制 `keystone` 搞定 `init` / `check` / `serve` / `build`，全本地零外网 CDN。

## 核心导航

- **统一开发与智能体入口（L0）**：[AGENTS.md](AGENTS.md)（`CLAUDE.md`、`GEMINI.md` 软链至此）· [项目宪章 CORE](docs/CORE.md)
- **项目驾驶舱与进度看板（L1）**：[docs/PROGRESS.md](docs/PROGRESS.md)
- **全仓目录与渐进披露索引（L1）**：[docs/TREE.md](docs/TREE.md)
- **架构与核心规格（L2）**：[系统架构 ARCHITECTURE](docs/ARCHITECTURE.md) · [v0.1 基线产品规格](docs/specs/v0.1-context-infra-spec.md) · [现行接口契约](docs/INTERFACE_CONTRACTS.md)
- **决策、想法与运维手册**：[ADR 索引](docs/adr/README.md) · [想法收件箱 IDEAS](docs/IDEAS.md) · [构建与验收手册](docs/runbook/acceptance.md)

## 快速上手与验证

```bash
# 1) 文档与目录守卫（Go 原生与 Python 双轨）
go run ./cmd/keystone check --repo .
python3 scripts/check-docs-and-layout.py

# 2) 启动当前仓库实时伴生站（或通过 --repo 指定任意遵循纯 Markdown 规范的仓库）
go run ./cmd/keystone serve --repo . --open

# 3) 导出零 CDN、支持双击 index.html 打开的离线静态站
go run ./cmd/keystone build --repo . --out /tmp/keystone-site

# 4) 在新项目目录一键初始化 15 项基线骨架（零 Python 脚本拷贝）
go run ./cmd/keystone init --repo /tmp/new-project
```
