# 代码级机械守卫速查表（`check-docs-and-layout.py` 的原生单测搭档）

`scripts/check-docs-and-layout.py` 负责跨语言的文档、链接、`TREE.md` 同步与目录卫生（`< 1 s`）。
对于**代码架构红线与高频 Bug 回归**，应进一步落入项目原生测试套件，让违规在编译期、单测或 `pre-commit` 中立即报错并指明改法。

---

## 1. 最值得转成原生单测的 5 类高频文字规则

| 常见文字规则 | 机械替代方案 | 失败报错信息应该写什么 |
| :--- | :--- | :--- |
| 「核心/领域层不得依赖 UI 或 Web 框架」 | 剥离注释后扫描核心目录的 `import` 语句 + 附一条构造假违规的负例自测 | 精确指出 `文件:行号` 以及 UI/框架代码应迁往哪个目录 |
| 「禁止裸调 shell / 禁止非回环外网 / 禁用危险数据库参数」 | ① 编译期强类型命令枚举（配合穷尽 `switch` 单测）；<br>② 静态扫描将裸 `Process`/`exec`/`fetch`/`URLSession` 限制在唯一封装文件内 | 写明唯一允许调用的封装入口，以及禁止裸调的安全/稳定性原因 |
| 「工具列表 / RPC 白名单 / 错误码须在服务端、CLI、Hook 与安装器间保持同步」 | 定义唯一常量数据源 + 单测解析其他表面源码并断言集合完全一致 | 打印缺失/多出的具体标识名及需同步更新的文件路径 |
| 「高频复发的 UI / 运行期踩坑（如禁用阻断退出的弹窗、颜色未集中、协作池阻塞 I/O、破坏性 `DROP TABLE`）」 | 针对目标目录做定向正则/AST 扫描，仅放行统一封装文件 | 直接写明替代组件/工具函数，以及历史踩坑根因 |
| 「禁止发布版本号漂移或各处清单不一致」 | 单一版本号常量与清单文件（`Info.plist` / `package.json` / `pyproject.toml` / `Cargo.toml`）在单测中双向断言一致 | 打印预期值、实际值及两处文件路径 |

> **守卫自检习惯**：每写一类静态正则/AST 扫描守卫，顺手补 3 行**负例自测**（喂一段假违规代码断言确实被抓到），防止守卫规则本身写偏或日后静默失效。

---

## 2. 按技术栈推荐的原生守卫落位

| 技术栈 | 推荐守卫测试文件 | 快速运行命令（可挂 `verify.sh` / `pre-commit`） |
| :--- | :--- | :--- |
| **Swift (SwiftPM)** | `Tests/<Core>Tests/RepoArchitectureAndContractGuardTests.swift` | `swift test -Xswiftc -warnings-as-errors --filter "RepoArchitectureAndContractGuardTests"` |
| **TypeScript / JS** | `tests/architecture-guards.test.ts`（Vitest / Jest）+ ESLint `no-restricted-imports` / `no-restricted-syntax` | `pnpm vitest run tests/architecture-guards.test.ts` |
| **Python** | `tests/test_architecture_guards.py`（`pytest` + 标准库 `ast` 精确检查导入与调用）+ Ruff | `pytest tests/test_architecture_guards.py -q` |
| **Go** | `internal/archguard/arch_guard_test.go`（`go/parser` + `go/ast`） | `go test ./internal/archguard/...` |
| **Rust** | `tests/architecture_guards.rs` + `clippy.toml` 的 `disallowed_methods` / `disallowed_types` | `cargo test --test architecture_guards` |

---

## 3. 保持 `pre-commit` 足够轻快（`< 2–3` 秒）

- `pre-commit` 默认必跑 `python3 scripts/check-docs-and-layout.py`（约 `0.1–0.3 s`）；
- 仅当原生架构守卫测试增量耗时 `< 3 s` 时，才通过 `./scripts/install-git-hooks.sh --extra-cmd "..."` 接入 `pre-commit`；较慢的集成/端到端测试留在 `scripts/verify.sh` 与 CI；
- 始终保留应急逃生通道（`SKIP_DOC_GUARDS=1 git commit ...`），方便特性分支临时保存进度。
