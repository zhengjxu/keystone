# M3 执行任务单：Go 原生 `check` 守卫与 `init` 冷启动骨架

> **文档状态**：`[历史归档 · M3 已完成]`（Mode C-1 原文归档，详见 [PROGRESS.md](../PROGRESS.md) §2）  
> **锚定规格与契约**：[v0.1 基线 Spec（F5 / DoD-5）](../specs/v0.1-context-infra-spec.md) · [M3 增量 Spec（历史归档）](../archive/v0.1-m3-check-init-spec.md) · [现行接口契约](../INTERFACE_CONTRACTS.md) · [系统架构](../ARCHITECTURE.md) · [进度驾驶舱](../PROGRESS.md) · [全仓索引](../TREE.md)

---

## 1. 目标与已拍板边界
- **目标**：在单二进制 `context-infra` 中原生实现 `check`（`internal/guard`）与 `init`（`internal/scaffold`），100% 兼容 `.docguard.json` 与 Stop Hook 协议，达成 DoD-5（四仓只读双轨对拍 0 误报/0 改动 + 空白仓 `init → check` 一次全绿）。
- **已拍板 4 项口径（2026-12-27）**：
  1. **对标基线**：直接以 2026-12-27 最新版 `repo-contracts-guard` 守卫脚本与 15 份模板为功能基线（`AGENTS.md` 预算 `12 KiB`、`docs/specs/README.md` 豁免、全量剥离 HTML 注释、大小写无关外链协议跳过）；开发期只读参考，绝不修改本机全局 Skill 目录；
  2. **`init` 不再拷贝 Python 脚本**：新仓生成的 `AGENTS.md` 与钩子指引直接指向单二进制 `context-infra check`，同时 `check` 100% 兼容旧仓 `.docguard.json`；
  3. **范围克制**：伴生站读取 `.docguard.json`（`extra_allowed_docs_subdirs` / `archive_prefixes`）已记入 [IDEAS.md](../IDEAS.md)（`IDEA-006`），不塞入 M3；
  4. **小步串行分工**：协作任务 `fm_c92031c17904`，全栈实现由 Claude Code **新会话**（`claude:e6b3a712-34d5-4a90-b10c-e77359f70b50`）承接，Codex（`codex:01a2b545-3bcc-77c3-98c1-f745f869ddaf`）按 M3-A / M3-B / M3-C 三对逐段只读审查（单问题 ≤ 3 轮上限），总控独占 `docs/` 与原子提交并在每对通过后及时同步 `TREE.md`。

---

## 2. 9 节点小步推进清单（`fm_c92031c17904`）
- [x] **Step 1 · `m3_align_spec`**（已完成）：与 Claude 新会话对齐 5 项疑点与 6 项细节裁决，落盘 [v0.1-m3-check-init-spec.md](../archive/v0.1-m3-check-init-spec.md) 与 [INTERFACE_CONTRACTS.md](../INTERFACE_CONTRACTS.md) §5。
- [x] **Step 2–3 · M3-A `m3a_guard_core` + `m3a_guard_core_review`**（已完成）：`internal/guard` 底座、配置严格解析、归档状态判定、HTML 注释/表格/链接解析、Harness 软链、布局/追踪卫生、`TREE.md` 双向同步、0 断链（含仓外仅 `Stat` 例外）、预算与反抄码/反流水账 + `go/types` 子进程守卫升级；Codex 5 轮审查（`M3A-1`–`M3A-22`）全清，覆盖率 99.4%。
- [x] **Step 4–5 · M3-B `m3b_guard_sync_and_cli` + `m3b_guard_sync_review`**（已完成）：ADR 双向与 `Superseded` 同步（修复无状态列边界）、`PROGRESS.md` 占位符/近 8 条/`git cat-file --batch-check` SHA 校验、`tasks`/`specs` 归档与可迁移链接、`IDEAS.md` 校验、`TREE.md` 归档同步；接入 `context-infra check` 与 `--hook antigravity-stop|claude-stop` + 全量 36 规则 Python 双轨对拍单测；Codex 2 轮审查（`M3B-1`–`M3B-3`）全清，覆盖率 `guard` 99.6% / `cmd` 93.0%。
- [x] **Step 6–7 · M3-C `m3c_scaffold_init` + `m3c_scaffold_review`**（已完成）：`internal/scaffold`（`go:embed` 13 份对齐 12-27 基线模板、15 项骨架、默认不覆盖、`--force` 硬保护普通文件 `CLAUDE.md`/`GEMINI.md` 与 `.gitignore` 及多硬链、结构化 `Result.Incomplete`、POSIX shell 引用、`init → check` 一次 0 error/0 warning 强断言）+ `context-infra init` 接入 + `go/types` 写盘守卫双向白名单；Codex 2 轮审查（`M3C-1` 按 macOS 范围撤回闭合、`M3C-2/3/5/7` 闭合，剩余 2 项 P2 `M3C-4/6` 经用户拍板 `fd_c534c829867e` 修复并由总控直验，覆盖率 `scaffold` 95.0% / `cmd` 93.3%）。
- [x] **Step 8 · `m3_verify`**（已完成）：全量 `gofmt`/`go mod verify`/`go vet` + 4 平台交叉 vet + `go test -race -count=1 -cover ./...` 全绿；零 CGO 去符号表单二进制 10 MB；四仓（`28.context_infra`、`25.agent_bridge` 7,863 项、`22.project_manage` 52,652 项、`ole-alert-governance` 6,416 项）只读双轨对拍 0 误报/0 差异且前后哈希/权限/大小/mtime 100% 一致；空白仓 `init → check → Python 守卫 → dev` 全绿；勾选 DoD-5 并完成 Mode C-1 归档。
- [ ] **Step 9 · `m3_user_accept_and_m4_gate`**（待用户拍板）：用户终验 M3 并拍板是否启动 M4（统一 Skill `skills/context-infra/`）。

---

## 3. 实时推进记录
- **2026-12-27**：M0–M2 获用户终验通过并结案 `fm_b0ad9175d51b`；M3 9 步拆解、4 项基础口径与 5 项技术对齐口径均获用户批准；已建协作任务 `fm_c92031c17904` 绑定新 Claude 会话 `claude:e6b3a712-34d5-4a90-b10c-e77359f70b50`。
- **2026-12-27**：`m3_align_spec` 完成，总控敲定 6 项工程边界，落盘增量 Spec 与契约 §5，启动 M3-A（`m3a_guard_core`）；Codex 第 1 轮返工 15 项（`M3A-1`–`M3A-15`）全部修完且覆盖率 99.6%。
- **2026-12-27**：检测到上游全局守卫与 4 个主力仓均已升至 `0ca0b64d`（新增 `tree_indexed_dirs`、未知键报错、CommonMark 围栏/嵌套链接、README 禁链仓内规范路径、`git check-ignore` 与 Hook 异常 fail-open），经用户拍板（`fd_c625c77b96c9`）已将本仓脚本与 M3 Spec/契约同步至 `0ca0b64d`，派 Claude Code 补齐 M3-A 增量项后送 Codex 复审。
- **2026-12-27**：M3-A 第 3 轮触发 `M3A-7` 3/3 上限，经用户拍板（`fd_371e83ab9fe5`）批准随 `M3A-19`–`M3A-22` 同轮补齐并终局封顶；Codex 第 5 轮终审正式通过（`ab_6f0b51dbecc0`，`M3A-1`–`M3A-22` 全部闭合，0 P0/P1/P2，`internal/guard` 覆盖率 99.4%），完成 M3-A 原子提交（`c0f08ae`）并解锁 M3-B。
- **2026-12-27**：用户明确切至务实提速档（免跑大规模随机模糊/变异测试、Codex 审查每步最多 2 轮且只关注 P2+ 真实问题不死抠 corner case）；M3-B 经 Codex 2 轮审查通过（`ab_eff5356fdafe`，`M3B-1`–`M3B-3` 全闭，`guard` 99.6% / `cmd` 93.0%，`TestPythonParity` 36/36 规则全过），完成 M3-B 原子提交（`2fd6cfd`）并解锁 M3-C。
- **2026-12-27**：M3-C 完成 `internal/scaffold`（13 份内嵌模板 + `write.go` 写盘收口）与 `context-infra init`；Codex 2 轮审查后明确“仅用 macOS”并撤回 Windows `M3C-1`（0 P0/0 P1），经用户拍板 `fd_c534c829867e` 快速修清 `M3C-4/6` 由总控直验；全量 `-race`、10 MB 零 CGO 单二进制、四仓 66,931 项外部条目只读哈希零改动双轨对拍与空白仓 `init → check → dev` 实测全部通过，本单 Mode C-1 归档至 `docs/archive/m3-check-and-init.md`。
