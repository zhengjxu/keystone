# INTERFACE CONTRACTS — 现行接口契约（`v0.1`）

> **原则（先对齐契约，再改代码）**：本文件冻结 `context_infra` 的 CLI 命令面、纯 Markdown 零侵入判定规则、路由与链接分类、内部包边界、搜索索引契约与产物不变量。具体类型定义以 M1 起落盘的 Go 源码为唯一真相源（本文件不抄写代码块，不记录变更台账）。

---

## 1. 权威源码映射与核心包接口边界

| 契约域 | 规划源码路径 | 接口边界与机械守卫 |
| :--- | :--- | :--- |
| CLI 命令与退出码 | `cmd/context-infra`（M1） | 解析参数、路由子命令与退出码，不承载扫描或渲染逻辑 |
| 仓库扫描与语义模型 | `internal/model`（M1） | `Scan(*os.Root) -> Site`：只读扫描，仅含原文与元数据，不含 HTML 或大纲 |
| 渲染与静态产物生成 | `internal/render`（M1–M2） | `Render(Site) -> map[relPath][]byte`：`dev` 与 `build` 共用唯一渲染产物 |
| 本地预览与热更新 | `internal/server`（M1） | 回环监听 + `Host` 头防重绑定 + 500ms 双快照轮询 + SSE，仅分发渲染字节 |
| 嵌入式本地资产 | `internal/assets`（M1） | 仅暴露 `embed.FS`（CSS/JS/gzipped `mermaid@11.17.2` 与 LICENSE），零外网 |
| 机械守卫与冷启动 | `internal/guard` / `internal/scaffold`（M3 门控） | 100% 兼容 `.docguard.json`，M2 伴生站验收后再拍板启动 |
| 统一 Agent Skill | `skills/context-infra`（M4 门控） | 承接升级 `repo-contracts-guard`，M2 验收后再拍板启动 |

---

## 2. CLI 命令契约（`context-infra`）

| 命令 | 核心参数 | 行为与副作用边界 | 退出码约定 |
| :--- | :--- | :--- | :--- |
| `context-infra dev` | `--repo <dir>`（默认 `.`）、`--addr <host:port>`（默认 `127.0.0.1:4173`）、`--open` | 启动本地回环热更新伴生站（`Host` 校验 + 500ms 双快照轮询）；对目标仓严格只读 | `0` 正常退出；`1` 运行错误；`2` 参数非法 |
| `context-infra build` | `--repo <dir>`（默认 `.`）、`--out <dir>`（**必填**） | 导出零 CDN、全相对路径、支持 HTTP 与 `file://` 的静态站；仅写入安全校验通过的 `--out` | `0` 成功；`1` 构建/安全拒绝；`2` 参数非法或缺失 `--out` |
| `context-infra check` | `--repo <dir>`、`--config <path>`、`--hook <antigravity-stop\|claude-stop>`（M3 门控） | 执行目录、预算、`TREE.md` 双向同步、0 断链与 ADR 同步守卫；严格只读 | CLI：`0` 通过、`1` 拦截、`2` 参数错；Hook 输出 JSON 退出 `0` |
| `context-infra init` | `--repo <dir>`、`--name <name>`、`--version <v0.1>`、`--force`（M3 门控） | 生成工程记忆契约骨架与软链；默认跳过已有文件不覆盖 | `0` 成功；`1` 写入冲突或失败；`2` 参数非法 |

---

## 3. 纯 Markdown 零侵入读取与链接分类契约

### 3.1 元数据与语义判定规则
| 判定项 | 精确规则（机械可测） | 缺省降级策略 |
| :--- | :--- | :--- |
| 文档标题 | 取首个 `# H1`（去行内 Markdown 标记） | 回退至文档首个任意级标题（`H2`–`H6`），再回退至去扩展名文件名 |
| 版本徽标 | 取 `docs/TREE.md`「当前现行最新版本」行首个 `vX.Y`（含补丁号如 `v0.3.7`） | 回退至 `docs/PROGRESS.md`「当前版本」行，均无则不显示 |
| 工程栏目（9 枚举） | `home`（`PROGRESS.md`）、`core`（`CORE.md`+`AGENTS.md`）、`ideas`（`IDEAS.md`）、`arch`（`ARCHITECTURE.md`+`INTERFACE_CONTRACTS.md`）、`specs`（`specs/`）、`adr`（`adr/`）、`ops`（`tasks/`+`runbook/`）、`docs`（其他 `docs/` 文档与 `README.md`）、`cold`（冷区） | 无内容的栏目自动隐藏；根目录仅收 `AGENTS.md`，忽略 `CLAUDE.md`/`GEMINI.md` 软链 |
| 冷热分区 | 位于 `docs/{archive,research,product-research,references}/`，**或**前 12 行内 `**文档状态**`/`**状态**` 值以 `[历史归档`、`[已合入` 或 `Superseded` 开头 | 其余归热区置顶可见；冷区默认折叠且允许展开和搜索命中（带「归档」标签） |
| 首页驾驶舱 | 抽取 `docs/PROGRESS.md` 首个以「驾驶舱速览」开头的 H2 整节（突出「等我介入」）+ 3 组卡片（热区 `tasks/`、热区 `specs/`、编号最大 3 条 ADR） | 无该节则渲染整篇 `PROGRESS.md`；无 `PROGRESS.md` 则回退 `README.md` + 栏目卡片 |
| 状态徽章 | 仅匹配表格**整格**（去除加粗/斜体/反引号/emoji，允许尾随全角括号说明）且命中固定词典（`DONE`/`IN_PROGRESS`/`PENDING`/`BLOCKED`/`ARCHIVED`/`Accepted`/`Proposed`/`Rejected`/`Superseded`/`inbox`/`assessing`/`go`/`parked`/`killed`） | 不匹配句子内嵌词与列表正文；保留原始状态词文本，仅叠加语义圆点色 |
| 原始 HTML | 仅放行 `<br>` / `<br/>` | 其余内联 HTML（如 `<App>` 占位符）一律转义为可见纯文本，防静默吞字与 XSS |

### 3.2 路由、锚点与 6 类链接分流表
- **站点路由与资产命名**：保留源相对路径并将 `.md` 替换为 `.html`（如 `docs/specs/x.md` → `docs/specs/x.html`），首页固定 `index.html`，所有框架资产集中于 `_ci/`（无 Mermaid 图时不生成 Mermaid 文件）。
- **标题锚点规则**：严格按 GitHub 规则生成（小写、保留中文/Unicode 字母数字与连字符、去标点、空白转 `-`、同页重名追加 `-1` / `-2`），断链测试同步校验锚点存在性。

| 链接类别 | 处理方式 | 安全与 0 断链不变量 |
| :--- | :--- | :--- |
| 1. 仓内受管 `.md` | 重写为全相对 `.html` 路由并保留 `#anchor` | 在根路径 HTTP、子路径 HTTP 与 `file://` 下均 0 断链 |
| 2. 被 `.md` 引用的仓内本地图片 | 通过 `os.Root` 校验后随站安全提供（`dev` 内存 / `build` 仅拷贝被引用文件） | 仅放行白名单图片扩展名（png/jpg/jpeg/gif/webp/svg），不携带未引用大文件 |
| 3. `docs/` 内 `.html` 原型与仓内非 md/非图文件 | 渲染为不可点击 404 的等宽路径胶囊（支持一键复制相对路径） | 严禁复制 `.html` 原型进产物，杜绝带入外网 CDN |
| 4. 仓内目录链接 | 渲染为路径胶囊（支持一键复制路径） | 不依赖目录索引页，不产生 404 |
| 5. 外部 `http(s)://` / `mailto:` 链接与外网图片 | 普通外链保留新标签跳转；外网图片降级为普通外链文字不加载 `<img>` | 严禁发起任何外部资源自动加载请求 |
| 6. 越界路径（`../` 逃逸或指向仓外软链） | 由 Go 1.24 `os.Root` 拒绝读取，渲染为安全降级提示文本 | 严禁越出目标仓库根目录读取任何文件 |

---

## 4. 搜索索引契约（M2）与安全不变量
- **检索索引载体**：输出为普通脚本 `_ci/search-index.js`（挂载全局数据对象，不用 `fetch` 或 ES module，确保 `file://` 双击打开可用）；字段至少包含页路径、标题、栏目、冷热标签、章节标题与锚点、归一化正文文本与 `TREE.md` 顺序权重。
- **检索与排序契约**：按空格分词且全部命中（大小写不敏感，中文词零命中时自动二元组兜底）；固定 5 档排序（`标题整词 > 标题包含 > 路径 > 正文整词 > 正文包含`），**同档内热区优先**，其次按 `TREE.md` 顺序。
- **`build --out` 防误删契约**：`--out` 必填；解析全部软链后拒绝目标仓根及其任意子路径；仅允许目标目录不存在、为空、或根目录含本工具标记文件 `.context-infra-site`；先写入同级临时目录并在全量构建成功后再原子替换目标目录。
- **零外网 CDN 守卫**：`dev` 通过 HTTP CSP 响应头、`build` 按浏览器实测策略强化隔离；自动化测试解析产物 HTML 资源属性（`src`/`href` 等）与 CSS `url()`/`@import` 并辅以真实浏览器网络拦截，确认 0 外网资源加载；仓内仅存放 `mermaid@11.17.2` 的 `.gz`、LICENSE 与 SHA-256，单测解压校验哈希。
- **零回写与只读安全**：`dev`、`build`（源仓侧）与 `check` 对目标仓库严格只读，验收测试通过运行前后源仓文件哈希比对守死。
