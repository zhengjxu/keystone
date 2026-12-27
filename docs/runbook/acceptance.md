# 构建、验证与发布验收手册（Acceptance & Ops Runbook）

> **用途**：沉淀 `context_infra` 可复用的本地门禁、双仓只读狗粮验收、静态站核查与排障命令。只保留可重复执行的 SOP，严禁堆积一次性历史验收流水。

---

## 1. 日常开发一键门禁

```bash
# 1) 文档结构、TREE.md 双向同步、0 断链与预算守卫（< 1s）
python3 scripts/check-docs-and-layout.py

# 2) M1 建置 go.mod 后的 Go 编译与全量单测（含竞态检查；search_test.go 仅测试期调用本机 node，产物零依赖）
GOTOOLCHAIN=local go vet ./... && GOTOOLCHAIN=local go test -race -count=1 ./...

# 3) M2 零 CGO 去符号表单二进制构建与离线静态导出
CGO_ENABLED=0 GOTOOLCHAIN=local go build -trimpath -ldflags="-s -w" -o /tmp/context-infra ./cmd/context-infra
/tmp/context-infra build --repo . --out /tmp/ctx-infra-out

# 4) M3 Go 原生守卫自检（与 Python 守卫双轨并跑）
/tmp/context-infra check --repo .
```

---

## 2. 可选提交前与 Agent 运行期钩子

```bash
# 安装 Git pre-commit 钩子
./scripts/install-git-hooks.sh

# 安装工作区 Agent Stop 钩子
./scripts/install-agent-hooks.sh --target all

# 应急单次跳过 / 随时卸载
SKIP_DOC_GUARDS=1 git commit -m "wip: ..."
./scripts/install-git-hooks.sh --uninstall
./scripts/install-agent-hooks.sh --uninstall
```

---

## 3. 双仓只读狗粮验收 SOP（M1 起使用）

1. **本仓自举验收**：在 `/Users/bytedance/Desktop/Repos/28.context_infra` 运行 `context-infra dev`，确认驾驶舱首页、全部实际存在的栏目、Mermaid、亮暗主题、本地搜索与热更新全部正常；
2. **外部主力仓零改造只读验收**：对 `/Users/bytedance/Desktop/Repos/25.agent_bridge` 运行 `context-infra dev --repo /Users/bytedance/Desktop/Repos/25.agent_bridge`，并在验收前后执行 `git -C /Users/bytedance/Desktop/Repos/25.agent_bridge status` 与文件哈希比对确认**零文件被修改或新增**；
3. **离线静态产物验收**：运行 `context-infra build --repo /Users/bytedance/Desktop/Repos/25.agent_bridge --out /tmp/ctx-infra-smoke`（`--out` 必填，支持 `darwin/{amd64,arm64}` 与 `linux/{amd64,arm64}`，其他平台 Fail-Closed 报错退出 `1`），核查目录含精确小写 `.context-infra-site` 标记、`_ci/search-index.js`、0 外网资源标签，并在根路径 HTTP、子路径 HTTP 与 `file://` 双击打开三种方式下验证 0 断链、搜索与 Mermaid 均可用。
4. **跨平台真机待办**：当前 Linux `renameat2`/`unlinkat` 分支在 macOS 上仅完成 `GOOS=linux GOARCH={amd64,arm64} go vet ./...`；发布 Linux 产物前，须在真实 Linux 环境（建议同时覆盖含 `CAP_DAC_OVERRIDE` 的 root 容器）跑一次 `go test -race -count=1 ./cmd/...`。

---

## 4. 发布前核验清单
- [ ] 全量 Go 测试与文档守卫 0 error / 0 warning；
- [ ] 逐条核对 [v0.1 基线 Spec](../specs/v0.1-context-infra-spec.md) §6 DoD 全部勾选；
- [ ] 完成 6 类全状态面收口：[PROGRESS.md](../PROGRESS.md) 驾驶舱与真实短 SHA、活跃任务单、[IDEAS.md](../IDEAS.md)、Spec 状态标、[adr/README.md](../adr/README.md) 与 [TREE.md](../TREE.md)。
