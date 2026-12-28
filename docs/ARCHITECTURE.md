# ARCHITECTURE — context_infra 系统架构蓝图

> **文档状态**：`[L2 按需 · v0.1]`  
> **边界约定**：本文件只描述**系统的技术拓扑、模块职责边界、数据流与演进路线**；使命与克制红线归 [CORE.md](CORE.md)，CLI 与契约细节归 [INTERFACE_CONTRACTS.md](INTERFACE_CONTRACTS.md)，关键技术选型理由归 [ADR 索引](adr/README.md)。

---

## 1. 系统全景与核心数据流

```mermaid
flowchart LR
    Repo["目标仓库纯 Markdown\n(AGENTS.md / README.md / docs/**)"] --> Scan["Repository Scanner\n(零 Frontmatter / TREE.md 语义解析)"]
    Scan --> Model["SiteModel\n(热冷分区 / 栏目 / 页面 / 链接图)"]
    Model --> Render["Markdown & Template Renderer\n(Goldmark + go:embed → 路径到字节)"]
    Model --> Search["Search Index Builder\n(全文子串分层扫描 / 中文零命中二元组兜底)"]
    Render --> Serve["Local Preview Server\n(keystone serve · 回环 HTTP + 500ms 双快照轮询 SSE)"]
    Search --> Serve
    Render --> Build["Static Site Builder\n(零 CDN 离线 HTML，支持 HTTP 与 file://)"]
    Search --> Build
    Repo --> Guard["DocGuard Engine\n(目录 / 预算 / TREE 双向同步 / 0 断链 / 状态同步)"]
    Templates["嵌入式模板\n(go:embed)"] --> Init["Repo Initializer\n(Mode A 冷启动骨架)"]
```

---

## 2. 子系统与模块边界（`v0.1` 全部落盘）

| 子系统 | 包路径 | 唯一职责 | 严禁越权行为 |
| :--- | :--- | :--- | :--- |
| CLI 入口与离线构建 | `cmd/keystone` | 解析参数、路由 `init`/`check`/`serve`/`build`、执行 Fail-Closed 原子离线导出（`build.go`/`build_rename*.go`）并承载包依赖 DAG 与 `go/types` 写盘守卫 | 严禁承载文档解析、渲染或规则校验核心逻辑；严禁绕过 `openDir` 与单段卸载原语写删磁盘 |
| 仓库扫描与语义模型 | `internal/model` | 只读扫描目标仓库（Go 1.24 `os.Root`）、共享 Goldmark AST 行内/引用解析、提取标题/版本/状态/驾驶舱/里程碑、划分 9 工程栏目与精准冷热层 | 严禁写入目标仓库；严禁包含 HTML 渲染结果、import `goldmark/renderer`/`html/template`/`net/http` |
| Markdown 与站点渲染 | `internal/render` | 纯 Markdown 转 HTML（复用 `model` 行内解析与引用上下文、中文锚点、整格状态徽章、6 类链接分流、图片内容校验、页内原文）并输出统一 `路径 → 字节` 产物与 `_ci/search-index.js`（`search.go`） | 严禁写入源仓库；严禁输出任何外网 CDN 资源引用 |
| 嵌入式前端资产 | `internal/assets` | 通过 `go:embed` 暴露亮暗极简 CSS、大纲与本地检索（`ciSearch`）普通 `<script>` JS、压缩版 `mermaid@11.17.2`（`.gz` + SHA-256 校验） | 严禁依赖运行期 npm/Node 构建、ES module（破坏 `file://`）或外链字体/脚本 |
| 本地预览服务 | `internal/server` | 仅接收 `Snapshot`/`Build` 回调（零 `model`/`render` 依赖）、绑定回环字面量并校验 `Host` 防重绑定、500ms 双快照轮询原子热替换与无订阅表 SSE 广播 | 默认仅监听 `127.0.0.1`；重建失败须保留旧版；严禁写回源文档 |
| 机械守卫引擎 | `internal/guard` | 实现 `.docguard.json` 兼容的目录白名单、深度、预算、`TREE.md` 双向同步、0 断链、状态同步与 Agent Stop Hook | 严禁修改目标仓库内容（纯只读诊断与结构化退出码） |
| 仓库冷启动器 | `internal/scaffold` | 内嵌 13 份原版逐字回归的工程契约模板，在 `init` 时整体预检后安全生成 15 项骨架与软链（写盘收口 `write.go`） | 默认不覆盖已有文件；`--force` 仅覆写其余 11 份骨架 `.md`，跳过 `.gitignore` 与已有基线 Spec，硬拒覆普通文件 `CLAUDE.md`/`GEMINI.md` |
| 统一 Agent Skill | `skills/keystone` | 承接并升级 `repo-contracts-guard`，向各家 Coding Agent 暴露统一的工程记忆规范、Mode A/B/C 与 `keystone` 四子命令用法 | 仅包含 Skill 指令、按需模板与精简参考，不拷贝 Python 脚本，不重复实现渲染与守卫逻辑 |

---

## 3. 核心存储与运行时拓扑
- **部署与分发形态**：单一 Go 可执行二进制 `keystone`（无外部运行时依赖，不依赖 Hugo、Node 或 Python）。
- **只读与零污染边界**：
  - `serve` 全程在内存态构建并服务页面，不在目标仓库内写入任何缓存、临时目录或 `_index.md`；
  - `build` 要求显式必填 `--out <dir>`（按文件系统语义逐段解析软链，严禁落入或包含目标仓，仅允许目标不存在、为空或含精确小写 `.keystone-site` 标记；统一经 `openDir` 拒开源仓，先写同级临时目录再经 `renameatx_np`/`renameat2` 原子替换并单段 `unlinkat` 清理），绝不触碰目标仓库源文档；
  - `check` 严格只读目标仓库；仅 `init` 在空仓或显式初始化时向目标仓库写入契约骨架。
- **零外网原则**：运行期默认零出站网络请求；前端静态资源与离线检索索引全部随二进制内嵌并随 `build` 打包至静态目录。

---

## 4. 演进蓝图（v0.1 → 后续）
- **v0.1 现行范围（M0–M4 全部落盘）**：`keystone serve` 实时伴生站、本地秒搜、支持 `file://` 的 `keystone build` 离线静态导出、Go 原生 `keystone check` 守卫、`keystone init` 原版逐字骨架与统一 Skill `skills/keystone/`。
- **架构预留（暂不开启）**：`internal/model` 保持与前端呈现层完全解耦，未来若基于真实狗粮反馈需要增加只读 Git 变更提示或轻量章节引用复制，可在不破坏纯 Markdown 契约的前提下平滑扩展。
