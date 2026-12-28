# M4 执行任务单：`keystone` 品牌统一、原版模板回归与统一 Skill 封板 `v0.1`

> **文档状态**：`[历史归档]`（M4 已完成并经双轨对拍与全流程 E2E 实测通过，按 Mode C-1 原文归档）  
> **锚定规格与契约**：[v0.1 基线 Spec](../specs/v0.1-context-infra-spec.md) · [M3 历史 Spec](../archive/v0.1-m3-check-init-spec.md) · [现行接口契约](../INTERFACE_CONTRACTS.md) · [ADR-0002](../adr/0002-unified-skill-absorbing-repo-contracts-guard.md) · [进度驾驶舱](../PROGRESS.md) · [全仓索引](../TREE.md)

---

## 1. 已拍板范围与分工（2026-12-27）
- **品牌与 CLI 统一**：Skill 与命令行统一命名为 **`keystone`**（`skills/keystone/`、`cmd/keystone/`、静态标记 `.keystone-site`，Go module 名与仓库目录 `28.context_infra` 不动）；四子命令定为 `keystone init / check / serve / build`（`dev` 直接改名 `serve`，不留旧名）。
- **12 份模板严格回归原版**：`internal/scaffold/templates/` 以 `/Users/bytedance/.cc-switch/skills/repo-contracts-guard/resources/`（12-27 04:30）逐字原文为母本，零口语化改写、零条款删减，仅做 3 类机械替换（命令与钩子、消除空白仓不存在路径/渲染提示/示例行、参数占位替换）。
- **执行与审查分工**：由 Antigravity 总控直接完成全部 M4 改动，每步完成后启动独立只读 `research` Subagent 做务实审查（聚焦 P2+、仅限 macOS、核对零遗漏与零非预期重写）；开发期严禁触碰本机 PATH 或 `~/.cc-switch/skills/repo-contracts-guard/`。

---

## 2. 4 步推进清单
- [x] **Step 1 · `m4a_rename_and_restore_templates`**：`cmd/context-infra` → `cmd/keystone`、`dev` → `serve`、`.context-infra-site` → `.keystone-site`；12 份内置模板严格回归原版并生成干净 `diff -u`；Subagent 审查后原子提交。
- [x] **Step 2 · `m4b_keystone_skill`**：落盘 `skills/keystone/`（`SKILL.md` 100% 继承原版规则并接入 `keystone init/check/serve/build`，`resources/` 留 3 份按需模板，`references/` 完整继承 2 份参考，零 Python 守卫脚本）；Subagent 审查后原子提交。
- [x] **Step 3 · `m4_verify_and_v01_seal`**：更新全仓契约/架构/索引/手册/ADR-0002，按 Mode C-2 合入 `v0.1-m3-check-init-spec.md` 至基线并归档原文、勾选 DoD-6，编译 `/tmp/keystone` 跑四仓只读双轨对拍（66,978 外部项 0 改动）与空白仓 `init → check → serve → build` 全流程实测，Mode C-1 归档本单并原子提交。
- [ ] **Step 4 · `m4_user_accept_and_install_gate`**（待用户终验拍板）：交付完整 `v0.1` 终验包（含 12 份模板 diff、`SKILL.md` diff 与四仓报告），请用户终验并拍板本机 PATH 安装与全局 Skill 切换方式。

---

## 3. 实时工作记录
- **2026-12-27**：M3 获用户正式验收并结案 `fm_c92031c17904`；用户拍板 `keystone` 统一命名、`serve` 改名、12 份模板回归原版及由总控直接执行 + Subagent 逐步审查，启动 Step 1。
- **2026-12-28**：完成 Step 1（`cmd/keystone/`、`serve`、`.keystone-site` 与 12 份内嵌模板逐字回归原版基线，commit `0093060`）；7 包 `-race` 全绿、独立只读 Subagent 审查 `APPROVED`（0 P0/P1/P2，12 份模板 100% 对齐母本零口语化改写），进入 Step 2。
- **2026-12-28**：完成 Step 2（落盘 `skills/keystone/`：`SKILL.md` + 3 份按需模板 + 2 份参考手册，零 Python 脚本，commit `dbbe9e7`）；独立只读 Subagent 审查抓出 1 处 P2（`keystone init --force` 跳过 `.gitignore` 与已有基线 Spec、硬拒普通文件 `CLAUDE.md`/`GEMINI.md` 的精确语义对齐 `scaffold.go`），已按建议修正并复核双轨守卫全绿，进入 Step 3。
- **2026-12-28**：完成 Step 3（全仓文档同步至 `keystone`/`serve`/`.keystone-site`/`skills/keystone/`；Mode C-2 将 `v0.1-m3-check-init-spec.md` 合入基线并原文迁 `docs/archive/`；编译 10.21 MiB 零 CGO 去符号表 `/tmp/keystone`，四平台 `go vet` + 7 包 `-race` 全绿；四仓双轨对拍含双 Stop Hook 0 error / 0 warning、外部 3 仓 66,978 项 SHA-256/权限/大小/mtime 0 改动；空白仓 `init → check → Python 守卫 → serve 11 路由 → build` 及 `.keystone-site` 覆写幂等全绿；`keystone dev` 退出 `2`；勾选基线 Spec DoD-6 并按 Mode C-1 原文归档本单）。
