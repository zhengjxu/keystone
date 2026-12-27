# M3 执行任务单：Go 原生 `check` 守卫与 `init` 冷启动骨架

> **文档状态**：`[活跃 · 进行中]`  
> **锚定规格与契约**：[v0.1 基线 Spec（F5 / DoD-5）](../specs/v0.1-context-infra-spec.md) · [现行接口契约](../INTERFACE_CONTRACTS.md) · [系统架构](../ARCHITECTURE.md) · [进度驾驶舱](../PROGRESS.md) · [全仓索引](../TREE.md)

---

## 1. 目标与已拍板边界
- **目标**：在单二进制 `context-infra` 中原生实现 `check`（`internal/guard`）与 `init`（`internal/scaffold`），100% 兼容 `.docguard.json` 与 Stop Hook 协议，达成 DoD-5（四仓只读双轨对拍 0 误报/0 改动 + 空白仓 `init → check` 一次全绿）。
- **已拍板 4 项口径（2026-12-27）**：
  1. **对标基线**：直接以 2026-12-27 最新版 `repo-contracts-guard` 守卫脚本与 15 份模板为功能基线（`AGENTS.md` 预算 `12 KiB`、`docs/specs/README.md` 豁免、全量剥离 HTML 注释、大小写无关外链协议跳过）；开发期只读参考，绝不修改本机全局 Skill 目录；
  2. **`init` 不再拷贝 Python 脚本**：新仓生成的 `AGENTS.md` 与钩子指引直接指向单二进制 `context-infra check`，同时 `check` 100% 兼容旧仓 `.docguard.json`；
  3. **范围克制**：伴生站读取 `.docguard.json`（`extra_allowed_docs_subdirs` / `archive_prefixes`）已记入 [IDEAS.md](../IDEAS.md)（`IDEA-006`），不塞入 M3；
  4. **小步串行分工**：全栈实现由 Claude Code **新会话**承接，Codex（`codex:01a2b545-3bcc-77c3-98c1-f745f869ddaf`）按 M3-A / M3-B / M3-C 三对逐段只读审查（单问题 ≤ 3 轮上限），总控负责文档、文案、验证与原子提交。

---

## 2. 9 节点小步推进清单
- [ ] **Step 1 · `m3_align_spec`**（Claude Code 新会话只读 → 总控落 `docs/specs/v0.1-m3-check-init-spec.md` 与契约更新）：对齐 Go RE2 正则兼容、包边界、`go/types` 写盘守卫扩展与 15 份骨架模板清单。
- [ ] **Step 2–3 · M3-A `m3a_guard_core` + `m3a_guard_core_review`**：`internal/guard` 配置加载与 `extra_*` 合并、HTML 注释/表格/链接解析、Harness 软链、目录白名单/深度/Git 追踪违禁文件、`TREE.md` 双向同步、0 断链、预算与反抄码/反流水账 + 合成测试矩阵。
- [ ] **Step 4–5 · M3-B `m3b_guard_sync_and_cli` + `m3b_guard_sync_review`**：ADR 双向与 `Superseded` 同步（修复无状态列边界）、`PROGRESS.md` 占位符/近 8 条/`git cat-file --batch-check` SHA 校验、`tasks`/`specs` 归档与可迁移链接、`IDEAS.md` 校验、`TREE.md` 归档同步；接入 `context-infra check` 与 `--hook antigravity-stop|claude-stop` + Python 双轨对拍单测。
- [ ] **Step 6–7 · M3-C `m3c_scaffold_init` + `m3c_scaffold_review`**：`internal/scaffold`（`go:embed` 骨架模板、默认不覆盖、`--force`、安全软链、`init → check` 一次全绿强断言）+ `context-infra init` 接入 + `go/types` 写盘守卫精确白名单升级。
- [ ] **Step 8 · `m3_verify`**（总控）：四仓（`28.context_infra`、`25.agent_bridge`、`22.project_manage`、`ole-alert-governance`）只读双轨对拍与文件哈希校验 + 空白仓 `init → check → dev` 实测 + 勾选 DoD-5 + Mode C-1 归档本任务单 + 原子提交。
- [ ] **Step 9 · `m3_user_accept_and_m4_gate`**（用户）：验收 M3 并拍板是否启动 M4（统一 Skill `skills/context-infra/`）。

---

## 3. 实时推进记录
- **2026-12-27**：M0–M2 获用户终验通过并结案 `fm_b0ad9175d51b`；M3 9 步拆解与 4 项口径获批；已将本仓 `scripts/check-docs-and-layout.py` 同步至 12-27 基线并登记 `IDEA-006`；等待用户在 Claude Desktop 为 `28.context_infra` 新建独立会话后创建 M3 协作任务并启动 `m3_align_spec`。
