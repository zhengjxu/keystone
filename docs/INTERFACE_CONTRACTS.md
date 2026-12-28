# INTERFACE CONTRACTS — 现行接口契约（`v0.1`）

> **原则（先对齐契约，再改代码）**：本文件冻结 `context_infra` 的 CLI 命令面、纯 Markdown 零侵入判定规则、Tab 总览与路由、链接分类、内部包边界、前端 DOM/Token 约定、搜索索引与产物不变量。具体类型定义以 M1 起落盘的 Go 源码为唯一真相源（本文件不抄写代码块，不记录变更台账）。

---

## 1. 权威源码映射与核心包接口边界

| 契约域 | 规划源码路径 | 接口边界与机械守卫 |
| :--- | :--- | :--- |
| CLI 命令与退出码 | `cmd/keystone`（`serve`/`build`/`check`/`init` 全部落盘） | 路由子命令与退出码，含 `TestPackageBoundaries` DAG 守卫与 `go/types` 写盘/子进程守卫（仅 `build.go`/`build_rename.go`/`scaffold/write.go` 可写盘，仅 `main.go`/`guard/git.go` 可启子进程，全仓禁 `Root.Remove`） |
| 仓库扫描与语义模型 | `internal/model`（已落盘） | `Scan(*os.Root, name) -> Site`：只读扫描与共享 Goldmark AST 行内/引用解析，严禁 renderer、`html/template`、`net/http` |
| 渲染与静态产物生成 | `internal/render`（M1+M2 已落盘） | `Render(Site, *os.Root, Options) -> map[relPath][]byte`：`serve` 与 `build` 共用唯一产物（含按需解压资产隔离副本与 `_ci/search-index.js`） |
| 本地预览与热更新 | `internal/server`（已落盘） | 仅接收 `Snapshot`/`Build` 回调，回环监听 + `Host` 防重绑定 + 500ms 双快照轮询 + 同源 `data-version` 注入 + SSE |
| 嵌入式本地资产 | `internal/assets`（已落盘） | 仅暴露 `var FS embed.FS`（`style.css`/`app.js`/`mermaid.min.js.gz`/`mermaid.LICENSE`），零外网、零样稿残留 |
| 机械守卫引擎 | `internal/guard`（已落盘） | `Load(root, cfgPath) -> Config`、`Check(ctx, root, cfg) -> Report`：仅标准库、严格零写盘、禁 `net*`，100% 兼容 `0ca0b64d` 版 `.docguard.json` |
| 仓库冷启动骨架 | `internal/scaffold`（已落盘） | `Init(root, Options) -> Result`：仅标准库+`embed`、禁 `net*`，内嵌 12-27 原版逐字回归的 13 份骨架模板（不拷 Python 脚本），写盘收口 `write.go` |
| 统一 Agent Skill | `skills/keystone`（已落盘） | 承接升级 `repo-contracts-guard`（`SKILL.md`、3 份按需模板与 3 份参考手册，接入 `keystone init/check/serve/build`，零 Python 守卫脚本） |

---

## 2. CLI 命令契约（`keystone`）

| 命令 | 核心参数 | 行为与副作用边界 | 退出码约定 |
| :--- | :--- | :--- | :--- |
| `keystone serve` | `--repo <dir>`（默认 `.`）、`--addr <host:port>`（默认 `127.0.0.1:4173`）、`--open` | 启动本地回环热更新伴生站（`Host` 校验 + 500ms 双快照轮询）；对目标仓严格只读 | `0` 正常退出；`1` 运行错误；`2` 参数非法 |
| `keystone build` | `--repo <dir>`（默认 `.`）、`--out <dir>`（**必填**） | 导出零 CDN、全相对路径、支持 HTTP 与 `file://` 的静态站；仅向通过 Fail-Closed 核验的 `--out` 原子发布 | `0` 成功（含新站生效但旧目录有残留并 stderr 告警）；`1` 失败/取消/安全拒绝/停在中途；`2` 参数非法或缺失 `--out` |
| `keystone check` | `--repo <dir>`（省略时向上找 `.git`，Hook 取 `cwd`/`workspacePaths[0]` 再向上找）、`--config <path>`、`--hook <antigravity-stop\|claude-stop>` | 执行目录、预算、`TREE.md` 双向、0 断链与状态同步守卫；严格只读（相对链接越界/绝对路径仅 `Stat` 不读内容） | CLI：`0` 通过、`1` 违规/失败、`2` 参数或配置错；Hook 恒退出 `0` 输出 JSON（仅参数错退出 `2`） |
| `keystone init` | `--repo <dir>`（默认 `.`，不向上找）、`--name <name>`、`--version <vX.Y[.Z]>`、`--force` | 生成 15 项基线骨架与软链（不拷 Python 脚本）；默认跳过已有文件，`--force` 仅覆写其余 11 份骨架 `.md`（跳过 `.gitignore` 与已有基线 Spec，硬拒覆普通文件 `CLAUDE/GEMINI.md`） | `0` 成功；`1` 冲突或写入失败；`2` 参数非法 |

---

## 3. 纯 Markdown 零侵入读取、状态映射与链接分类契约

### 3.1 元数据、栏目与状态判定规则
| 判定项 | 精确规则（机械可测） | 缺省降级与边界策略 |
| :--- | :--- | :--- |
| 项目名与版本 | 项目名取 `README.md` 首个 H1（无则按文件系统解析 `--repo` 软链后的真实目录名，`serve`/`build` 一致）；版本取 `docs/TREE.md`「当前现行最新版本」首个 `vX.Y`（含补丁号） | 版本回退至 `docs/PROGRESS.md`「当前版本」行，均无则不显示 |
| 文档标题 | 取首个 `# H1`（去行内 Markdown 标记） | 回退至首个任意级标题（`H2`–`H6`），再回退至去扩展名文件名 |
| 9 短词工程栏目 | `home`（`PROGRESS`/`TREE`/`README` 及未归类 `docs/`）、`core`（`CORE`/`AGENTS`）、`ideas`（`IDEAS`）、`tasks`（`tasks/`）、`specs`（热区 `specs/`）、`arch`（`ARCHITECTURE`/`INTERFACE_CONTRACTS`）、`adr`（`adr/`）、`ops`（`runbook/`）、`cold`（冷区） | 无内容栏目在顶栏隐藏；根目录仅收 `AGENTS.md`（跳过软链）；被取代 ADR 同列 `adr` 与 `cold` 双计 |
| 已结项任务过滤 | `tasks` 总览页底部折叠「已结项任务」区 | 仅取 `docs/archive/` 中状态不含 `Spec` 且文件名不以 `-spec.md` 结尾的文件 |
| 冷热分区 | 位于 `docs/{archive,research,product-research,references}/`，**或**前 12 行内 `**文档状态**`/`**状态**` 值以 `[历史归档`、`[已合入` 或 `Superseded` 开头 | 其余归热区；冷区集中归入 `cold` Tab，详情页顶部显示归档提示，支持搜索命中 |
| 文档状态提取 | 归档页优先取 `TREE.md` 状态列，其余优先前 12 行 `**文档状态**`/`**状态**`（兼容 `- 状态：`）再回退 `TREE.md`；ADR 日期无则回退 `adr/README.md` | 有方括号取括号内，否则取全角括号前；首个 ` · ` 前作药丸，其余作备注 |
| 状态 6 态映射 | 先看药丸再看整条状态，映射 `done`/`progress`/`attn`/`wait`/`over`；无映射分类（`L0`/`技术调研` 等）用无圆点中性药丸 `none` | `go` 仅整词匹配；多词冲突按 `over > attn > progress > done > wait` 裁决 |
| 首页驾驶舱速览 | 抽 `PROGRESS.md` 首个「驾驶舱速览」H2 整节（「等我介入」以“暂无/无”开头为 `data-need="no"`，否则 `yes`） | 无速览节则渲染整篇 `PROGRESS.md`；无 `PROGRESS.md` 回退 `README.md` + 栏目卡片 |
| 首页里程碑与卡片 | 抽首个含「里程碑总览」H2 下首表（首列名称、状态列、末列保链接现状），按中文分 6 组（后两组默认折叠） | 6 组序：`需介入/进行中/待开始/未标状态/已完成/已归档`；下方三卡片空态 `暂无活跃任务/暂无现行规格/暂无架构决策` |
| 表格徽章与排版 | 仅匹配表格**整格**（去强调/反引号/emoji，允许尾随 ` by ADR-NNNN` 或全角括号说明）；按列正文最长字符数标 `data-col="short\|long"`（>22 字为 `long`）；Mermaid 缩放 `<70%` 默认原始大小横滚 | 不匹配句中词与列表正文；原始 HTML 仅放行 `<br>`/`<br/>`、静默丢弃 Markdown 注释 `<!-- ... -->`（不入 HTML/检索/扫描，原文视图保留），其余转义；渲染层兼容中文引号/括号紧贴 `**` 加粗失效问题（不改源文档） |

### 3.2 路由、锚点与 6 类链接分流表
- **站点路由与资产命名**：首页 `index.html`；多文档 Tab 总览状态表放根级 `<tab>.html`（`core`/`tasks`/`specs`/`arch`/`adr`/`ops`/`cold`），`ideas` 直出 `docs/IDEAS.md` 且刻意不设右侧大纲以给宽表留全宽；详情页源路径 `.md`→`.html`；资产放 `_ci/`，含 Mermaid 图时同出 `_ci/mermaid.min.js` 与 `_ci/mermaid.LICENSE`。
- **标题锚点规则**：按 GitHub 规则生成（小写、保留中文/Unicode 字母数字与连字符、去标点、全部 Unicode 空白 `unicode.IsSpace` 转 `-`、同页重名追加 `-1` / `-2`），断链测试同步校验锚点存在性。

| 链接类别 | 处理方式 | 安全与 0 断链不变量 |
| :--- | :--- | :--- |
| 1. 仓内受管 `.md` | 重写为全相对 `.html` 路由并保留 `#anchor` | 在根路径 HTTP、子路径 HTTP 与 `file://` 下均 0 断链 |
| 2. 被 `.md` 引用的仓内本地图片 | 经 `os.Root` 读取并核验实际文件字节（PNG/JPEG/GIF/WEBP 魔数；SVG 解析至 EOF 仅允许单一闭合 `<svg>` 根）后随站提供 | 仅放行有效图片且独立缓存不与页面混淆；已存在图片遇权限/I/O 不可读时令构建失败（`serve` 保旧页并重试，首启退出 `1`） |
| 3. `docs/` 内 `.html` 原型与仓内非 md/非图文件 | 渲染为不可点击 404 的等宽路径胶囊（支持一键复制相对路径） | 严禁复制 `.html` 原型进产物，杜绝带入外网 CDN |
| 4. 仓内目录链接 | 渲染为路径胶囊（支持一键复制路径） | 不依赖目录索引页，不产生 404 |
| 5. 外部 `http(s)://` / `mailto:` 链接与外网图片 | 普通外链保留新标签跳转；外网图片降级为普通外链文字不加载 `<img>` | 严禁发起任何外部资源自动加载请求 |
| 6. 越界路径（`../` 逃逸或指向仓外软链） | 由 Go 1.24 `os.Root` 拒绝读取，渲染为安全降级提示文本 | 严禁越出目标仓库根目录读取任何文件 |

---

## 4. 已冻结前端接口、搜索契约（M2）与安全不变量
- **已冻结前端骨架 DOM（M1 风格拍板）**：框架 `.topbar/.brand/.tabs/.tab/.tab-count/.shell[data-toc]/.side/.side-link/.side-dot/.page/.toc`，总览 `.lead/.tile/.tally/.board[data-cols=doc|adr]/.row/.fold`，首页 `.glance-card[data-kind][data-need]/.stages/.stage/.panel/.entry`。
- **已冻结前端组件与状态**：正文 `.sheet/.sheet-bar/.prose/.raw/.table/.path-chip/.code/.diagram/.notice/.cold-note/.pill[data-tone]`，搜索 `.search-btn/.search/.search-hits/.hit/.search-more`（`id="ci:hits"` / `ci:hit-N`），状态 `html[data-theme]`（键 `ci-theme`）、`body[data-open=side|toc|search]`、`body[data-view=read|raw]`；内联 SVG sprite 用 `#i-:名称`（含 `#i-:search`）、图表用 `Diagram-N`、主区用 `ci:content` 防撞名；禁带 `.proto`/`data-proto-missing`。
- **`serve` 热更新协议**：`server` 发送 `.html` 时从同一 `state` 注入 `data-version`；前端仅在 `data-dev` 存在且标签页可见时连 `/_ci/events`（后台断开、切回重连核对版本，避 6 连接限制），版本变动保存阅读态、搜索词与滚动位置刷新，报错显 `.notice`。
- **检索索引载体（M2 已冻结）**：输出普通脚本 `_ci/search-index.js`（`<script async>` 加载并直接监听脚本 `load`/`error`，挂载 `window.ciIndex`，供 `window.ciSearch` 扫描，不用 `fetch`/ES module，确保 `file://` 可用）；含 `page`/`path`/`title`/`tab`/`cold` 与按实际渲染标题顺序划分的 `parts`（首段 + 嵌套块内有锚点 H2/H3，复用空 alt 外图显示文本）。
- **检索排序与交互契约（M2 已冻结）**：空格分词文档级 AND（大小写折叠等长，`İ`→`i`、`ς`→`σ`），多词取最弱档位且每篇列最相符 1 段；固定 5 档（`标题整词 > 标题包含 > 路径 > 正文整词 > 正文包含`，文档标题与 H2/H3 同享 1/2 档），**同档内热区优先**，再按 `TREE.md` 序；仅纯汉字 `≥3` 字零命中时在标题/路径/单章节内分别按二元组覆盖 `≥50%` 兜底（不跨区拼凑）。
- **搜索浮层与快捷键契约（M2 已冻结）**：结果每批渲染 50 条配「显示更多（还有 N 篇）」（方向键触底自动续载，归档项必可达且显「归档」标）；`/` 与 `Ctrl/Cmd+K` 在 `INPUT`/`TEXTAREA`/`SELECT`/`contentEditable` 内不劫持（搜索框自身支持 `Ctrl/Cmd+K` 重选），全程保护输入法 `isComposing`/`keyCode=229` 与 `Esc` 关闭回焦。
- **`build --out` 安全与平台契约（M2 已冻结）**：`--out` 必填；按文件系统逐段先跟软链再算 `..`（未存在路径后接 `..` 拒绝）；拒绝根目录、软链、`--out` 落入或包含源仓，以及非空且无精确小写常规文件 `.keystone-site` 的目录；支持 `darwin/{amd64,arm64}`（`renameatx_np`/`unlinkat`）与 `linux/{amd64,arm64}`（`renameat2`/`unlinkat`），其他平台在写盘前 Fail-Closed 报错退出 `1`（`serve` 不受影响）。
- **`build` 原子发布与源仓防线（M2 已冻结）**：临时目录最先写标记、排他创建防重名、清理时最后删标记；所有目录打开统一经 `openDir` 拒开源仓，删除统一走单段 `AT_REMOVEDIR`/`unlinkat`。
- **`build` 退出码与现场语义（M2 已冻结）**：发布前不符/已还原/取消退出 `1`（保原站）；停在中途（新站或旧目录被换、换不回、清理时 `--out` 改指/断链）退出 `1` 且两处原样保留不删；新站生效且 `--out` 未漂移，仅旧目录失格/含源仓/删不净或 `--repo` 单独挪走退出 `0` 并 stderr 报残留（旧目录已被用户挪走退出 `0`）。
- **零外网 CDN 与 CSP 守卫**：全页启用 `<meta>` CSP（`default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; base-uri 'none'; form-action 'none'`）；`serve` 模式因浏览器对响应头与 `<meta>` 取交集，两者均附 `connect-src 'self'` 给 SSE，`build` 不含该项。
- **启动一致性与资产校验**：`serve` 首次构建后复核快照，若文件持续变动最多重试 5 次后清晰报错退出 `1`；所有脚本均为外部 `<script>`（禁内联脚本）；自动化测试核验 HTML/CSS 零外网资源与 `mermaid@11.17.2` `.gz` 解压 SHA-256。
- **零回写与只读安全**：`serve`、`build`（源仓侧）与 `check` 对目标仓库严格只读，验收测试通过运行前后源仓文件哈希比对守死。

---

## 5. `check` 与 `init` 专项契约（详见 [v0.1 基线 Spec](specs/v0.1-context-infra-spec.md) F5 与 [M3 历史 Spec](archive/v0.1-m3-check-init-spec.md)）
- **仓外与绝对路径链接例外（仅 `check`）**：`check` 读文档与遍历严格限于仓库根（`docs/` 内指向仓外的文件软链报硬错误，绝不读取）；仅在验证相对 Markdown 链接（含 `../` 越界兄弟仓与绝对路径如 `/a/b.md`）时允许仅调用 `os.Stat` 判存在、绝不读内容。`serve`/`build` 无此例外。
- **`.docguard.json` 与正则边界**：键名严格区分大小写（忽略 `$`/`_` 开头键），未知键、类型错/非 UTF-8/BOM/缺 `pattern`/非法 RE2 正则一律退出 `2`；支持 `tree_indexed_dirs`（默认 `["scripts"]`）；`extra_*` 与主字段固定先覆写后合并去重；内置规则用 Go 精确扫描器/Unicode 边界复刻 `0ca0b64d` 基线，用户自定义正则按 Go RE2 语义执行。
- **受限 `git` 与无状态列 ADR**：`internal/guard/git.go` 仅调用固定枚举的 `ls-files -z`、`check-ignore -z --stdin`、`rev-parse --is-shallow-repository`、`cat-file --batch-check`，禁 trace/联网/写锁并剥离跨仓 Git 环境变量与非本仓 `GIT_INDEX_FILE`（越界 `.git` 软链不启动 `git` 仅报 `git-unavailable`）；无状态列 `adr/README.md` 表格计入登记但不做状态同步。
- **Stop Hook 协议**：支持 `antigravity-stop`（`decision:"continue"`）与 `claude-stop`（`decision:"block"`）；`SKIP_DOC_GUARDS=1` 放行；配置/正则错与守卫违规输出关闭 HTML 转义的拦截 JSON 并退出 `0`，未预期系统异常 fail-open 输出 `{}` + stderr 告警退出 `0`（仅参数非法退出 `2`）。
- **`init` 写盘与保护契约**：先整体预检再写盘（冲突零写入退出 `1`）；空白仓生成 15 项骨架后一次通过 `keystone check`；`--force` 仅覆写其余 11 份骨架 `.md`，永不覆写已有普通文件 `CLAUDE.md`/`GEMINI.md`（报冲突拒写）、`.gitignore` 与已有基线 Spec（跳过）；`docs/specs/` 已有非 `README.md` 规格时不重复生成基线 Spec。
