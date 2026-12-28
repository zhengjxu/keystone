package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 读取失败不能被当成空仓库，否则空站会覆盖旧站。
func TestReadFailuresAreNeverMistakenForAnEmptyRepo(t *testing.T) {
	check := func(what string, root *os.Root) {
		t.Helper()
		if site, err := Scan(root, "x"); err == nil {
			t.Errorf("%s: Scan 应报错，却得到 %d 篇文档", what, len(site.Docs))
		}
		if snap, err := Snapshot(root); err == nil {
			t.Errorf("%s: Snapshot 应报错，却得到 %q", what, snap)
		}
	}
	files := map[string]string{"README.md": "# R", "docs/a.md": "# A"}
	closed, _ := repo(t, files)
	closed.Close()
	check("目录句柄已关闭", closed)

	if os.Getuid() == 0 {
		t.Skip("root 不受文件权限限制")
	}
	for _, dir := range []string{".", "docs"} {
		root, base := repo(t, files)
		locked := filepath.Join(base, dir)
		if err := os.Chmod(locked, 0); err != nil {
			t.Fatal(err)
		}
		check(dir+" 失去权限", root)
		if err := os.Chmod(locked, 0o755); err != nil {
			t.Fatal(err)
		}
		if site, err := Scan(root, "x"); err != nil || len(site.Docs) != 2 {
			t.Errorf("%s 恢复权限后应正常: %v", dir, err)
		}
	}
}

func TestOnlyDocsIsRecursive(t *testing.T) {
	root, dir := repo(t, map[string]string{"README.md/x.md": "# 目录冒充文件", "notes/y.md": "# 目录别名", "docs/a.md": "# A", "docs/sub/b.md": "# B"})
	if err := os.Symlink("notes", filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	site, err := Scan(root, "x")
	if err != nil {
		t.Fatal(err)
	}
	if got := paths(site.Docs); got != "docs/a.md docs/sub/b.md" {
		t.Errorf("docs = %s", got)
	}
	snap, err := Snapshot(root)
	if err != nil || strings.Contains(snap, "x.md") || strings.Contains(snap, "y.md") {
		t.Errorf("快照范围应与扫描一致: %q %v", snap, err)
	}

	root, _ = repo(t, map[string]string{"docs": "是文件不是目录"})
	if site, err := Scan(root, "x"); err != nil || len(site.Docs) != 0 {
		t.Errorf("docs 不是目录时应视为没有文档: %v", err)
	}

	outside := t.TempDir()
	root, dir = repo(t, map[string]string{"README.md": "# R"})
	if err := os.Symlink(outside, filepath.Join(dir, "docs")); err != nil {
		t.Fatal(err)
	}
	if site, err := Scan(root, "x"); err != nil || paths(site.Docs) != "README.md" {
		t.Errorf("docs 指向仓外时应忽略而不是报错: %v", err)
	}
}

func TestMetadataIgnoresCodeBlocks(t *testing.T) {
	site := scan(t, map[string]string{
		"docs/tasks/t.md":    "# T\n```md\n**状态**：[历史归档]\n```\n**状态**：[活跃待验收]",
		"docs/adr/0001-a.md": "# A\n~~~\n- **日期**：1999-01-01\n- **状态**：Superseded by ADR-0009\n~~~\n- **日期**：2026-12-01\n- **状态**：Accepted",
		"docs/adr/README.md": "# 索引\n```\n**状态**：[历史归档]\n```\n",
		"docs/TREE.md":       "```\n当前现行最新版本：v9.9\n```\n当前现行最新版本：v0.2",
	})
	if d := site.Doc("docs/tasks/t.md"); d.Cold || d.Section != Tasks || d.StatusIn(Tasks).Label != "活跃待验收" {
		t.Errorf("示例状态抢占了真实状态: %+v", d)
	}
	if d := site.Doc("docs/adr/0001-a.md"); d.Cold || d.Date != "2026-12-01" || d.StatusIn(ADR).Label != "Accepted" {
		t.Errorf("示例日期或状态抢占了真实值: %+v", d)
	}
	if site.Doc("docs/adr/README.md").Cold {
		t.Error("索引页的示例不应使其归档")
	}
	if site.Version != "v0.2" {
		t.Errorf("version = %s", site.Version)
	}
	if v := scan(t, map[string]string{"docs/PROGRESS.md": "```\n当前版本 v9.9\n```\n当前版本 v0.3"}).Version; v != "v0.3" {
		t.Errorf("PROGRESS version = %s", v)
	}
	// 代码行照样占行数：第 12 行有效，第 13 行无效
	fence := "```\n" + strings.Repeat("x\n", 8) + "```\n"
	if d := newDoc("docs/specs/a.md", "# A\n"+fence+"**状态**：[历史归档]"); !d.Cold {
		t.Error("第 12 行的状态应生效")
	}
	if d := newDoc("docs/specs/a.md", "# A\n\n"+fence+"**状态**：[历史归档]"); d.Cold {
		t.Error("第 13 行的状态不应生效")
	}
}

// 代码范围取自 Goldmark 的解析结果：列表、引用里的围栏与缩进代码同样不算正文。
func TestCodeInsideListsQuotesAndIndentsIsNotMetadata(t *testing.T) {
	for what, code := range map[string]string{
		"列表项开头的围栏": "- ~~~md\n  # 假\n  %s\n  ~~~\n",
		"列表项内的围栏":  "1. 步骤\n\n   ```md\n   # 假\n   %s\n   ```\n",
		"引用内的围栏":   "> ```\n> # 假\n> %s\n> ```\n",
		"缩进代码":     "\n    # 假\n    %s\n\n",
		"制表符缩进代码":  "\n\t%s\n\n",
		"列表内的缩进代码": "- 项\n\n      %s\n\n",
		"围栏的说明文字":  "~~~ %s\n~~~\n",
	} {
		fake := func(text string) string { return strings.ReplaceAll(code, "%s", text) }
		site := scan(t, map[string]string{
			"docs/tasks/t.md":    fake("**状态**：[历史归档]") + "\n**状态**：[活跃待验收]\n\n# 真",
			"docs/adr/0001-a.md": fake("**日期**：1999-01-01") + "\n**日期**：2026-12-01\n",
			"docs/TREE.md":       fake("当前现行最新版本：v9.9") + "\n当前现行最新版本：v0.2\n",
		})
		if d := site.Doc("docs/tasks/t.md"); d.Cold || d.Section != Tasks || d.StatusIn(Tasks).Label != "活跃待验收" || d.Title != "真" {
			t.Errorf("%s：Cold=%v Section=%s 状态=%q 标题=%q", what, d.Cold, d.Section, d.StatusIn(Tasks).Label, d.Title)
		}
		if d := site.Doc("docs/adr/0001-a.md"); d.Date != "2026-12-01" {
			t.Errorf("%s：日期 = %s", what, d.Date)
		}
		if site.Version != "v0.2" {
			t.Errorf("%s：版本 = %s", what, site.Version)
		}
	}

	// 物理行号不受代码块影响：真实状态在第 12 行有效，第 13 行无效
	list := "- ~~~md\n  **状态**：[现行]\n" + strings.Repeat("  x\n", 7) + "  ~~~\n\n" // 11 行
	if d := newDoc("docs/specs/a.md", list+"**状态**：[历史归档]"); !d.Cold {
		t.Error("第 12 行的状态应生效")
	}
	if d := newDoc("docs/specs/a.md", "\n"+list+"**状态**：[历史归档]"); d.Cold {
		t.Error("第 13 行的状态不应生效")
	}

	// 反过来，看着像代码其实不是的内容仍要认：段落的缩进续行、随列表项结束的未闭合围栏
	for _, md := range []string{"# T\n说明\n    **状态**：[历史归档]", "- ```\n  x\n\n**状态**：[历史归档]", "# T\r\n\r\n**状态**：[历史归档]\r\n"} {
		if d := newDoc("docs/specs/a.md", md); !d.Cold {
			t.Errorf("%q 的状态应生效", md)
		}
	}

	index := "- ~~~\n  | 文件 | 状态 | 摘要 |\n  | - | - | - |\n  | `docs/a.md` | [历史归档] | 假 |\n  ~~~\n\n| 文件 | 状态 | 摘要 |\n| - | - | - |\n| `docs/a.md` | [现行] | 真 |\n"
	if d := scan(t, map[string]string{"docs/TREE.md": index, "docs/a.md": "# A"}).Doc("docs/a.md"); d.Summary != "真" {
		t.Errorf("摘要取自代码中的表格: %q", d.Summary)
	}
}

func TestFrontmatterMayStartWithBlankOrCommentLines(t *testing.T) {
	for _, c := range []struct{ raw, title, body string }{
		{"---\n\n# 元信息\ntitle: T\n---\n# H1\n", "T", "# H1\n"},
		{"---\r\n# 元信息\r\n\r\ntitle: 'T'\r\n...\r\n# H1\r\n", "T", "# H1\r\n"},
		{"---\n# 真标题\n\n正文\n\n---\n尾", "真标题", "---\n# 真标题\n\n正文\n\n---\n尾"}, // 普通分割线
		{"---\n\n# 元信息\ntitle: T\n", "元信息", "---\n\n# 元信息\ntitle: T\n"},     // 未闭合
		{"---\n  # 元信息\n\t# 又一行\ntitle: T\n  # 尾注\n---\n# H1", "T", "# H1"},
		{"---\ntitle:\n---\n# H1", "H1", "# H1"},
		{"---\ntags:\n- a\n- b\ndesc: |\n  多行\n\n  文字\n作者: 甲\ntitle: T\n---\n# H1", "T", "# H1"},
		{"---\n# 项目\n\nhttps://example.org\n\n---\n尾", "项目", "---\n# 项目\n\nhttps://example.org\n\n---\n尾"}, // 网址不是键
		{"---\nNote: 说明\n\n一段正文\n\n---\n# 尾", "尾", "---\nNote: 说明\n\n一段正文\n\n---\n# 尾"},                    // 混有正文，不是映射
		{"---\nhttps://example.org 备注: 甲\n\n---\n# 尾", "尾", "---\nhttps://example.org 备注: 甲\n\n---\n# 尾"},
		{"# 甲 ##\r\n正文\r\n", "甲", "# 甲 ##\r\n正文\r\n"},
		{"---\n# 只有注释\n---\n正文", "只有注释", "---\n# 只有注释\n---\n正文"},
	} {
		if d := newDoc("docs/a.md", c.raw); d.Title != c.title || d.Body != c.body || d.Raw != c.raw {
			t.Errorf("%q\n title %q，应为 %q\n body  %q", c.raw, d.Title, c.title, d.Body)
		}
	}
}

func TestTitlesDropOnlyRealMarkup(t *testing.T) {
	for md, want := range map[string]string{
		"2 * 3": "2 * 3", "__名称__": "名称", "**粗** _斜_ *体*": "粗 斜 体", "snake_case_name": "snake_case_name",
		`\*星\* \_线\_`: "*星* _线_", "`a*b_c` 与 **`d`**": "a*b_c 与 d", "~~旧~~新": "旧新", "docs/** 与 **/*.md": "docs/** 与 **/*.md",
		"[链接](x.md) ![图](y.png) <https://e.com>": "链接 图 https://e.com", "A &amp; B &lt;br&gt;": "A & B <br>", "为**「护栏」**，": "为「护栏」，",
		"1. 编号": "1. 编号", "[甲][r]": "甲",
	} {
		if d := newDoc("docs/a.md", "# "+md+"\n\n[r]: x.md\n"); d.Title != want {
			t.Errorf("%q: title = %q, want %q", md, d.Title, want)
		}
	}
	if name := scan(t, map[string]string{"README.md": "# 2 * 3 __倍__"}).Name; name != "2 * 3 倍" {
		t.Errorf("项目名 = %q", name)
	}
}

func TestADRDateComesFromDateColumn(t *testing.T) {
	site := scan(t, map[string]string{
		"docs/adr/0001-a.md": "# A", "docs/adr/0002-b.md": "# B\n- **日期**：2026-05-05", "docs/adr/0003-c.md": "# C", "docs/adr/0004-d.md": "# D",
		"docs/adr/README.md": "| 编号 | 标题 | 日期 |\n| - | - | - |\n| [1](0001-a.md) | 复盘 2025-01-01 | 2026-12-01 |\n| [2](0002-b.md) | B | 2026-06-06 |\n\n" +
			"| 编号 | 决定日期 | 标题 |\n| - | - | - |\n| [3](0003-c.md) | 2026-12-03 | 复盘 2025-01-01 |\n\n" +
			"| 编号 | 标题 |\n| - | - |\n| [4](0004-d.md) | 复盘 2025-01-01 |\n",
	})
	for number, want := range map[string]string{"0001-a": "2026-12-01", "0002-b": "2026-05-05", "0003-c": "2026-12-03", "0004-d": ""} {
		if got := site.Doc("docs/adr/" + number + ".md").Date; got != want {
			t.Errorf("%s: 日期 %q，应为 %q", number, got, want)
		}
	}
}

func TestMilestoneToneComesFromStatusColumn(t *testing.T) {
	site := scan(t, map[string]string{"docs/PROGRESS.md": "## 里程碑总览\n\n| 名称 | 摘要 | 状态 |\n| - | - | - |\n" +
		"| DONE | 甲 | `BLOCKED` |\n| B | DONE | 未定 |\n| C | 丙 | |\n| D | 丁 | [DONE](x.md) |\n| E | 戊 | ~~DONE~~ |\n| F | [己](y.md) | **DONE** ✅ |\n"})
	want := []Tone{Attn, None, None, Done, None, Done}
	for i, it := range site.Cockpit.Milestones.Items {
		if it.Status.Tone != want[i] {
			t.Errorf("第 %d 行 %q: %s，应为 %s", i+1, it.Name, it.Status.Tone, want[i])
		}
	}
	if note := site.Cockpit.Milestones.Items[5].Note; note != "[己](y.md)" {
		t.Errorf("状态在末列时，现状应取前一列: %q", note)
	}
	site = scan(t, map[string]string{"docs/PROGRESS.md": "## 里程碑总览\n\n| 名称 | 状态说明 |\n| - | - |\n| 甲 | DONE |\n"})
	if it := site.Cockpit.Milestones.Items[0]; it.Status.Label != "—" || it.Note != "DONE" {
		t.Errorf("解释类的列不是状态列: %+v", it)
	}
	site = scan(t, map[string]string{"docs/PROGRESS.md": "## 里程碑总览\n\n| 状态 | 名称 |\n| - | - |\n| DONE | 甲 |\n"})
	if it := site.Cockpit.Milestones.Items[0]; it.Name != "甲" || it.Status.Tone != Done || it.Note != "" {
		t.Errorf("状态在首列时，名称应取次列: %+v", it)
	}
	site = scan(t, map[string]string{"docs/PROGRESS.md": "## 里程碑总览\n\n| 名称 | 说明 |\n| - | - |\n| A | DONE |\n"})
	if it := site.Cockpit.Milestones.Items[0]; it.Status.Tone != None || it.Status.Label != "—" || it.Note != "DONE" {
		t.Errorf("没有状态列时应归入未标状态: %+v", it)
	}
}

func TestTreeSummaryNeverComesFromStatusColumn(t *testing.T) {
	for table, want := range map[string]string{
		"| 路径 | 状态 | 摘要 |\n| - | - | - |\n| `docs/a.md` | 现行 | 甲 |":     "甲",
		"| 路径 | 摘要 | 状态 |\n| - | - | - |\n| `docs/a.md` | 甲 | 现行 |":     "甲",
		"| 路径 | 状态 |\n| - | - |\n| `docs/a.md` | 现行 |":                  "",
		"| 路径 | 摘要 |\n| - | - |\n| `docs/a.md` | 甲 |":                   "甲",
		"| 路径 | 状态说明 |\n| - | - |\n| `docs/a.md` | 甲 |":                 "甲",
		"| 路径 | **状态** | 摘要 |\n| - | - | - |\n| `docs/a.md` | 现行 | 甲 |": "甲",
		"| 路径 |\n| - |\n| `docs/a.md` |":                                "",
	} {
		d := scan(t, map[string]string{"docs/TREE.md": table, "docs/a.md": "# A"}).Doc("docs/a.md")
		if d.Summary != want || strings.Contains(table, "现行") && d.StatusIn(Home).Label != "现行" {
			t.Errorf("%s\n摘要 %q，应为 %q；状态 %q", table, d.Summary, want, d.StatusIn(Home).Label)
		}
	}
}

// 有多个状态列时，按字数取最接近「状态」的，字数相同取靠前的；末尾括注不计入字数。
func TestStatusColumnIsChosenByCharactersNotBytes(t *testing.T) {
	for header, row := range map[string]string{
		"里程碑 | 当前状态 | CI状态 | 说明":          "M1 | IN_PROGRESS | DONE | 甲",
		"里程碑 | 状态（见说明） | 原状态 | 说明":        "M1 | IN_PROGRESS | DONE | 甲",
		"里程碑 | 原状态 | 状态 (see notes) | 说明": "M1 | DONE | IN_PROGRESS | 甲",
		"里程碑 | 状态（见说明（旧））（二） | 原状态 | 说明":  "M1 | IN_PROGRESS | DONE | 甲",
		"里程碑（状态见右） | 状态 | 说明":             "M1 | IN_PROGRESS | 甲",
		"里程碑 | Status（状态） | 说明":           "M1 | IN_PROGRESS | 甲",
		"里程碑 | （状态） | 说明":                 "M1 | IN_PROGRESS | 甲",
	} {
		rule := strings.Repeat(" - |", strings.Count(header, "|")+1)
		site := scan(t, map[string]string{"docs/PROGRESS.md": "## 里程碑总览\n\n| " + header + " |\n|" + rule + "\n| " + row + " |\n"})
		if it := site.Cockpit.Milestones.Items[0]; it.Name != "M1" || it.Status.Tone != Progress || it.Note != "甲" {
			t.Errorf("%s：%+v", header, it)
		}
	}
}

func TestHTMLCommentsIgnoredByScan(t *testing.T) {
	site := scan(t, map[string]string{
		"README.md": "<!-- # 假项目名 -->\n# 真项目名 <!-- 附注 -->\n",
		"docs/TREE.md": "<!-- 当前现行最新版本：v9.9 -->\n> 当前现行最新版本：v0.1\n\n" +
			"| 路径 | 状态 | 摘要 |\n| - | - | - |\n| `docs/specs/a.md` | 现行 | 真摘要 <!-- 注 --> |\n\n" +
			"<!-- 模板示例表：\n| 路径 | 状态 | 摘要 |\n| - | - | - |\n| `docs/specs/a.md` | 历史归档 | 假摘要 |\n-->\n",
		"docs/specs/a.md": "<!--\n# 假标题\n**状态**：[历史归档]\n-->\n# 真规格 <!-- 标题注 -->\n",
		"docs/adr/README.md": "| 编号 | 标题 | 状态 | 日期 |\n| - | - | - | - |\n| *(待新增)* | — | — | — |\n" +
			"<!-- 例如：| [ADR-0001](0001-a.md) | 假 | Accepted | 2020-01-01 | -->\n",
		"docs/adr/0001-a.md": "# ADR-0001\n",
		"docs/PROGRESS.md": "## 里程碑总览\n\n| 名称 | 状态 | 说明 |\n| - | - | - |\n| M1 <!-- 注 --> | DONE <!-- 注 --> | 完成 |\n",
	})
	if site.Name != "真项目名" || site.Version != "v0.1" {
		t.Fatalf("site = %q %q", site.Name, site.Version)
	}
	spec := site.Doc("docs/specs/a.md")
	if spec.Title != "真规格" || spec.Cold || spec.Summary != "真摘要" || spec.StatusIn(Specs).Tone != Done {
		t.Errorf("spec 解析受注释污染: title=%q cold=%v summary=%q status=%+v", spec.Title, spec.Cold, spec.Summary, spec.StatusIn(Specs))
	}
	if adr := site.Doc("docs/adr/0001-a.md"); adr.Date != "" {
		t.Errorf("ADR 不应从注释示例行提取日期: %q", adr.Date)
	}
	if it := site.Cockpit.Milestones.Items[0]; it.Name != "M1" || it.Status.Tone != Done {
		t.Errorf("里程碑解析异常: %+v", it)
	}
}
