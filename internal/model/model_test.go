package model

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// repo 在临时目录写入文件并返回限定在其中的 os.Root。
func repo(t *testing.T, files map[string]string) (*os.Root, string) {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return root, dir
}

func scan(t *testing.T, files map[string]string) *Site {
	t.Helper()
	root, _ := repo(t, files)
	site, err := Scan(root, "repo-dir")
	if err != nil {
		t.Fatal(err)
	}
	return site
}

func paths(docs []*Doc) string {
	var out []string
	for _, d := range docs {
		out = append(out, d.Path)
	}
	return strings.Join(out, " ")
}

func TestScanCollectsOnlyManagedDocs(t *testing.T) {
	root, dir := repo(t, map[string]string{
		"AGENTS.md": "# A", "README.md": "# Demo", "CHANGELOG.md": "# no", "src/x.md": "# no",
		"docs/CORE.md": "# C", "docs/.git/x.md": "# no", "docs/node_modules/x.md": "# no", "docs/ui/a.html": "<p>",
	})
	outside := filepath.Join(t.TempDir(), "secret.md")
	if err := os.WriteFile(outside, []byte("# secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	for link, target := range map[string]string{
		"CLAUDE.md": "AGENTS.md", "docs/escape.md": outside, "docs/up.md": "../../../etc/hosts", "docs/dead.md": "nope.md",
		"docs/outdir": filepath.Dir(outside), "docs/alias.md": "../CHANGELOG.md",
	} {
		if err := os.Symlink(target, filepath.Join(dir, link)); err != nil {
			t.Fatal(err)
		}
	}
	site, err := Scan(root, "x")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := paths(site.Docs), "README.md docs/alias.md AGENTS.md docs/CORE.md"; got != want {
		t.Errorf("docs = %s\nwant   %s", got, want)
	}
}

func TestScanToleratesSparseRepos(t *testing.T) {
	if site := scan(t, nil); len(site.Docs) != 0 || site.Name != "repo-dir" || site.Version != "" {
		t.Errorf("空仓库: %+v", site)
	}
	site := scan(t, map[string]string{"README.md": "没有标题", "docs/guide/start.md": "## 起步\n# 正题"})
	if site.Name != "repo-dir" || site.Doc("README.md").Title != "README" || site.Doc("docs/guide/start.md").Title != "正题" {
		t.Errorf("标题回退错误: %q %q", site.Name, site.Doc("docs/guide/start.md").Title)
	}
	if got := paths(site.In(Home)); got != "README.md docs/guide/start.md" {
		t.Errorf("未归类文档应列在驾驶舱末尾: %s", got)
	}
}

func TestScanFailsWhenManagedFileUnreadable(t *testing.T) {
	root, dir := repo(t, map[string]string{"docs/a.md": "# A"})
	if err := os.Chmod(filepath.Join(dir, "docs/a.md"), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(filepath.Join(dir, "docs/a.md")); err == nil {
		t.Skip("当前用户不受文件权限限制")
	}
	if _, err := Scan(root, "x"); err == nil {
		t.Error("受管文件读不出来时必须报错，不能静默缺页")
	}
}

func TestTitle(t *testing.T) {
	for _, c := range []struct{ raw, want string }{
		{"## 二级\n# [`context_infra`](x.md) **说明** #\n", "context_infra 说明"},
		{"```sh\n# 注释\n```\n### 三级", "三级"},
		{"~~~\n```\n# 注释\n~~~\n# 真标题", "真标题"},
		{"正文", "note"},
		{"---\ntitle: \"前言标题\"\ntags: [a]\n---\n# H1", "前言标题"},
		{"---\r\nowner: me\r\n---\r\n# H1\r\n", "H1"},
		{"---\n正文\n---\n# H1", "H1"},
		{"---\nkey: 未闭合\n# H1", "H1"},
	} {
		if d := newDoc("docs/note.md", c.raw); d.Title != c.want {
			t.Errorf("%q: title = %q, want %q", c.raw, d.Title, c.want)
		}
	}
}

func TestFrontmatterIsStrippedFromBodyButKeptInRaw(t *testing.T) {
	raw := "---\ntitle: T\n---\n正文\n"
	if d := newDoc("docs/a.md", raw); d.Body != "正文\n" || d.Raw != raw {
		t.Errorf("body = %q raw = %q", d.Body, d.Raw)
	}
	if raw := "---\n\n分割线开头\n\n---\n"; newDoc("docs/a.md", raw).Body != raw {
		t.Error("以分割线开头的正文被误当作 Frontmatter")
	}
}

func TestSections(t *testing.T) {
	for name, want := range map[string]Section{
		"AGENTS.md": Core, "docs/CORE.md": Core, "README.md": Home, "docs/PROGRESS.md": Home, "docs/TREE.md": Home, "docs/other/x.md": Home,
		"docs/IDEAS.md": Ideas, "docs/tasks/a.md": Tasks, "docs/specs/a.md": Specs, "docs/ARCHITECTURE.md": Arch, "docs/INTERFACE_CONTRACTS.md": Arch,
		"docs/adr/0001-a.md": ADR, "docs/adr/README.md": ADR, "docs/runbook/a.md": Ops,
		"docs/archive/a.md": Cold, "docs/research/a.md": Cold, "docs/product-research/a.md": Cold, "docs/references/a.md": Cold,
	} {
		if got := newDoc(name, "# x").Section; got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
}

func TestColdOnlyByDirectoryOrStatusHeader(t *testing.T) {
	pad := strings.Repeat("\n", 11)
	for _, c := range []struct {
		name, raw string
		cold      bool
	}{
		{"docs/specs/a.md", "# A\n> **文档状态**：`[历史归档 · v0.2]`", true},
		{"docs/specs/a.md", "# A\n- **状态**：[已合入 · 执行归档]", true},
		{"docs/adr/0008-a.md", "# A\n- **状态**：Superseded by [ADR-0009](0009-b.md)（保留）", true},
		{"docs/adr/0008-a.md", "# A\n- 状态：Superseded by ADR-0009", true},
		{"docs/specs/a.md", pad + "**状态**：[历史归档]", true},
		{"docs/specs/a.md", pad + "\n**状态**：[历史归档]", false},
		{"docs/adr/README.md", "# ADR\n> 旧 ADR 头部标明 `Superseded by ADR-XXXX`，状态值见下", false},
		{"docs/tasks/a.md", "# T\n> **文档状态**：`[活跃待验收]`（结项后改为 `[历史归档]` 并迁入 docs/archive/）", false},
		{"docs/specs/a.md", "# S\n> **文档状态**：`[现行基线]`，取代 [历史归档] 的旧版", false},
	} {
		if d := newDoc(c.name, c.raw); d.Cold != c.cold {
			t.Errorf("%s %q: cold = %v", c.name, c.raw, d.Cold)
		}
	}
}

func TestParseStatus(t *testing.T) {
	for _, c := range []struct {
		value, label, note string
		tone               Tone
	}{
		{"`[现行基线 · v0.1 · 已拍板]`", "现行基线", "v0.1 · 已拍板", Done},
		{"[增量现行 · 基于 v0.3]", "增量现行", "基于 v0.3", Progress},
		{"`[活跃待验收]`（四阶段已提交；结项后改 `[历史归档]`）", "活跃待验收", "", Attn},
		{"Accepted（v4 哨兵由 ADR-0012 演进）", "Accepted", "", Done},
		{"Superseded by [ADR-0009](0009-x.md)（保留原文）", "Superseded", "by ADR-0009", Over},
		{"[L0 必读 · 现行]", "L0 必读", "现行", Done},
		{"L1 · 驾驶舱", "L1", "驾驶舱", None},
		{"[技术调研]", "技术调研", "", None},
		{"go", "go", "", Done},
		{"golang 重写", "golang 重写", "", None},
		{"采用 go 实现", "采用 go 实现", "", None},
		{"UNDONE", "UNDONE", "", None},
		{"DONE 待验收", "DONE 待验收", "", Attn},
		{"已拍板，后已放弃", "已拍板，后已放弃", "", Over},
		{"IN_PROGRESS，部分 DONE", "IN_PROGRESS，部分 DONE", "", Progress},
		{"PENDING · 现行", "PENDING", "现行", Wait},
	} {
		got := parseStatus(new(Doc).plain(c.value))
		if got.Label != c.label || got.Note != c.note || got.Tone != c.tone {
			t.Errorf("%q: %q %q %s, want %q %q %s", c.value, got.Label, got.Note, got.Tone, c.label, c.note, c.tone)
		}
	}
}

func TestEveryContractWordMapsToItsTone(t *testing.T) {
	for tone, list := range map[Tone]string{
		Done:     "DONE Accepted 已采纳 go 现行基线 现行最新 底座现行 已拍板",
		Progress: "IN_PROGRESS assessing 增量现行 开发中",
		Attn:     "BLOCKED Proposed 活跃待验收 待审阅 待拍板 待验收",
		Wait:     "PENDING inbox",
		Over:     "ARCHIVED Superseded Rejected 已放弃 parked killed 历史归档 已合入 已结项",
	} {
		for _, w := range strings.Fields(list) {
			badge := new(Doc).cellStatus("**`" + w + "`** ✅")
			if got := parseStatus(w).Tone; got != tone || badge.Tone != tone || badge.Label != w {
				t.Errorf("%s: 状态行 %s，表格 %+v，应为 %s", w, got, badge, tone)
			}
		}
	}
}

func TestParseBadgeMatchesWholeCellOnly(t *testing.T) {
	for cell, note := range map[string]string{
		"Superseded by ADR-0009":              "by ADR-0009",
		"Superseded by [ADR-0009](0009-x.md)": "by ADR-0009",
		"Accepted（v4 哨兵部分由 ADR-0012 演进）":      "（v4 哨兵部分由 ADR-0012 演进）",
	} {
		if st := new(Doc).cellStatus(cell); st.Tone == None || st.Note != note {
			t.Errorf("%q: %+v", cell, st)
		}
	}
	for _, cell := range []string{"", "`go/parked/killed` 由人拍板", "人机可录 inbox", "DONE 之后", "L1 · 专题索引", "Go", "已完成 DONE"} {
		if st := new(Doc).cellStatus(cell); st.Tone != None {
			t.Errorf("%q 不应识别为徽章: %+v", cell, st)
		}
	}
}

func TestTreeOrderStatusAndSummary(t *testing.T) {
	site := scan(t, map[string]string{
		"README.md": "# R", "AGENTS.md": "# A", "docs/CORE.md": "# C", "docs/specs/b.md": "# B\n**状态**：[增量现行]", "docs/specs/a.md": "# A2",
		"docs/archive/x-log.md": "# X\n**文档状态**：[历史归档]", "docs/archive/y.md": "# Y", "docs/archive/v0.2-flow-spec.md": "# Z",
		"docs/TREE.md": "> **当前现行最新版本**：**`v0.3.7`**，取代 v0.2\n\n" +
			"```\n| `AGENTS.md` | 代码块里的假表 | x |\n| :-- | :-- | :-- |\n| `AGENTS.md` | 假 | 假 |\n```\n" +
			"| 路径 | 状态 | 摘要 |\n| :--- | :---: | :--- |\n" +
			"| `docs/specs/b.md` | 现行最新 | 看 `docs/**` 与 [规格](b.md) 的 **要点** a\\|b |\n| `docs/gone.md` | x | 不存在 |\n| `docs/specs/a.md` | 现行最新 | A |\n\n" +
			"| 路径 | 状态 | 摘要 |\n| --- | --- | --- |\n| [CORE.md](CORE.md) | L0 · 必读 | 宪章 |\n" +
			"| `docs/archive/x-log.md` | `[已结项 · Task]` | X |\n| `docs/archive/y.md` | `[历史归档 · Spec]` | Y |\n",
	})
	if got, want := paths(site.Docs), "docs/specs/b.md docs/specs/a.md docs/CORE.md docs/archive/x-log.md docs/archive/y.md README.md docs/TREE.md AGENTS.md docs/archive/v0.2-flow-spec.md"; got != want {
		t.Errorf("次序 = %s\nwant   %s", got, want)
	}
	if site.Version != "v0.3.7" {
		t.Errorf("version = %q", site.Version)
	}
	b := site.Doc("docs/specs/b.md")
	if b.Summary != "看 docs/** 与 规格 的 要点 a|b" {
		t.Errorf("summary = %q", b.Summary)
	}
	if got := b.StatusIn(Specs).Label; got != "增量现行" {
		t.Errorf("热区应优先文件头状态: %s", got)
	}
	x := site.Doc("docs/archive/x-log.md")
	if hot, cold := x.StatusIn(Tasks).Label, x.StatusIn(Cold).Label; hot != "历史归档" || cold != "已结项" {
		t.Errorf("归档页应优先 TREE 状态: %s %s", hot, cold)
	}
	if got := site.Doc("README.md").StatusIn(Home); got.Label != "—" || got.Tone != None {
		t.Errorf("无状态时应为 —: %+v", got)
	}
	if got := paths(site.ClosedTasks()); got != "docs/archive/x-log.md" {
		t.Errorf("已结项任务应排除 Spec 归档: %s", got)
	}
}

func TestADRListingDatesAndSuperseded(t *testing.T) {
	site := scan(t, map[string]string{
		"docs/adr/0001-a.md": "# ADR-0001\n- **日期**：2026-11-22（补充 2026-12-01）\n- **状态**：Accepted",
		"docs/adr/0002-b.md": "# ADR-0002\n- **状态**：Superseded by ADR-0003",
		"docs/adr/0003-c.md": "# ADR-0003\n- 日期：2026-12-16",
		"docs/adr/0004-d.md": "# ADR-0004",
		"docs/adr/README.md": "# 索引\n- **日期**：2020-01-01\n\n| 编号 | 标题 | 状态 | 日期 |\n| - | - | - | - |\n" +
			"| [ADR-0001](0001-a.md) | A | Accepted | 1999-01-01 |\n| [ADR-0002](0002-b.md) | B | Superseded by ADR-0003 | 2026-12-02 |\n",
	})
	var got []string
	for _, d := range site.In(ADR) {
		got = append(got, d.Number+"/"+d.Date)
	}
	if want := []string{"0004/", "0003/2026-12-16", "0002/2026-12-02", "0001/2026-11-22"}; !slices.Equal(got, want) {
		t.Errorf("adr = %v, want %v", got, want)
	}
	if got := paths(site.In(Cold)); got != "docs/adr/0002-b.md" {
		t.Errorf("被取代的 ADR 应同时列入归档: %s", got)
	}
	if d := site.Doc("docs/adr/README.md"); d.Cold || d.Date != "" {
		t.Errorf("索引页不应算归档或带日期: %+v", d)
	}
}

func TestHomeOrder(t *testing.T) {
	site := scan(t, map[string]string{"README.md": "", "docs/TREE.md": "", "docs/PROGRESS.md": "", "docs/zeta.md": "", "docs/alpha.md": ""})
	if got, want := paths(site.In(Home)), "docs/PROGRESS.md docs/TREE.md README.md docs/alpha.md docs/zeta.md"; got != want {
		t.Errorf("home = %s, want %s", got, want)
	}
}

func TestVersionFallsBackToProgress(t *testing.T) {
	site := scan(t, map[string]string{"docs/TREE.md": "# 无版本\nv9.9", "docs/PROGRESS.md": "提到 v8.8\n- **当前版本与运行态**：`v0.4.1`"})
	if site.Version != "v0.4.1" {
		t.Errorf("version = %q", site.Version)
	}
}

func TestCockpit(t *testing.T) {
	site := scan(t, map[string]string{"docs/PROGRESS.md": `# P
## 驾驶舱速览（10 秒看清全局）
- **当前版本与运行态**：` + "`v0.1`" + `
  续行
- **正在进行（AI 在干啥）**：M1
懒续行
- **等我介入（待拍板 / 待验收）**：
  1. 验收 [任务](tasks/a.md)
  2. 审阅

- **全景快捷入口**：[宪章](CORE.md)
- **其他：** 说明

> 额外提示

---

## 2. 里程碑总览（始终保留）

说明文字

| 阶段 | 状态 | 提交 | 摘要 |
| :--- | :---: | :--- | :--- |
| **M0**（` + "`a`" + `） | ` + "`DONE`" + ` ✅ | x | 完成 [归档](archive/a.md) |
| M1 | 说不清 | y | 进行 |

| 第二张 | 表 |
| - | - |
| 不取 | DONE |
`})
	o := site.Cockpit.Overview
	if o == nil || o.Note != "10 秒看清全局" || o.Rest != "> 额外提示" || len(o.Items) != 5 {
		t.Fatalf("overview = %+v", o)
	}
	want := []OverviewItem{
		{"当前版本与运行态", "version", "`v0.1`\n续行", false},
		{"正在进行（AI 在干啥）", "now", "M1\n懒续行", false},
		{"等我介入（待拍板 / 待验收）", "need", "1. 验收 [任务](tasks/a.md)\n2. 审阅", true},
		{"全景快捷入口", "links", "[宪章](CORE.md)", false},
		{"其他", "other", "说明", false},
	}
	if !slices.Equal(o.Items, want) {
		t.Errorf("items = %+v", o.Items)
	}
	m := site.Cockpit.Milestones
	if m == nil || m.Heading != "2. 里程碑总览（始终保留）" || len(m.Items) != 2 {
		t.Fatalf("milestones = %+v", m)
	}
	if it := m.Items[0]; it.Name != "M0（a）" || it.Status.Tone != Done || it.Note != "完成 [归档](archive/a.md)" {
		t.Errorf("首行 = %+v", it)
	}
	if it := m.Items[1]; it.Status.Tone != None {
		t.Errorf("认不出的状态应归入未标状态: %+v", it)
	}
	if c := scan(t, map[string]string{"docs/PROGRESS.md": "# P\n### 驾驶舱速览\n## 其他"}).Cockpit; c.Overview != nil || c.Milestones != nil {
		t.Errorf("没有对应 H2 时应为 nil: %+v", c)
	}
}

func TestNeedsAction(t *testing.T) {
	for body, want := range map[string]bool{
		"暂无阻塞项；下一节点为 x": false, "无": false, "**无**": false, " 「暂无」": false, "无需介入": false, "1. 暂无": false,
		"请验收 M1": true, "1. 验收": true, "3 项待拍板": true, "无法登录，需要授权": true, "无权限访问仓库": true, "目前暂无": true,
	} {
		if got := needsAction(new(Doc).plain(body)); got != want {
			t.Errorf("%q: %v", body, got)
		}
	}
}

func TestSnapshotTracksMetadataAndLeavesRepoUntouched(t *testing.T) {
	root, dir := repo(t, map[string]string{"README.md": "# R", "docs/a.md": "# A", "docs/ui/x.png": "x", "src/a.go": "x"})
	snap := func() string {
		s, err := Snapshot(root)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	base := snap()
	if snap() != base || strings.Count(base, "\n") != 3 {
		t.Fatalf("快照不稳定或范围不对:\n%s", base)
	}
	change := func(what string, f func() error) {
		t.Helper()
		if err := f(); err != nil {
			t.Fatal(err)
		}
		now := snap()
		if now == base {
			t.Errorf("%s 后快照未变", what)
		}
		base = now
	}
	a := filepath.Join(dir, "docs/a.md")
	change("改内容", func() error { return os.WriteFile(a, []byte("# AB"), 0o644) })
	change("改时间", func() error { return os.Chtimes(a, time.Time{}, time.Now().Add(time.Hour)) })
	change("新增", func() error { return os.WriteFile(filepath.Join(dir, "docs/b.md"), nil, 0o644) })
	change("删除图片", func() error { return os.Remove(filepath.Join(dir, "docs/ui/x.png")) })
	if err := os.WriteFile(filepath.Join(dir, "src/a.go"), []byte("yy"), 0o644); err != nil {
		t.Fatal(err)
	}
	if snap() != base {
		t.Error("扫描范围外的改动不应触发重建")
	}
	if _, err := Scan(root, "x"); err != nil {
		t.Fatal(err)
	}
	if snap() != base {
		t.Error("扫描改动了目标仓库")
	}
}
