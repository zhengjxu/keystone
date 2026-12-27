package guard

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestSplitLines(t *testing.T) {
	got := splitLines("a\nb\r\nc\rd\ve\ff\x1cg\x1dh\x1ei\u0085j\u2028k\u2029l\n\n")
	if want := append(strings.Split("abcdefghijkl", ""), ""); !slices.Equal(got, want) {
		t.Errorf("得到 %q，应为 %q", got, want)
	}
	if got := splitLines(""); len(got) != 0 {
		t.Errorf("空文件没有行，得到 %q", got)
	}
}

func TestTrimAndClip(t *testing.T) {
	for _, s := range []string{"\x1ca", "a\x1f", "\u3000a\u0085", "\t a\u00a0"} {
		if got := trim(s); got != "a" {
			t.Errorf("%q: 得到 %q", s, got)
		}
	}
	sixty := strings.Repeat("长", 60)
	if clip(sixty) != sixty || clip(sixty+"x") != sixty+"…" {
		t.Error("超过 60 个字才截断")
	}
}

// Go 的 \b 只认 ASCII，紧挨中文时也算词边界；这里要和 Python 一样不算。
func TestIndexUsesUnicodeWords(t *testing.T) {
	re := regexp.MustCompile(`(?i)(Merged|Superseded)|已合入`)
	for s, want := range map[string]int{
		"merged": 0, "(Merged)": 1, "Merged中": -1, "中Merged": -1, "éMerged": -1, "Merged_x": -1, "Merged中 merged": 10, "未已合入中": 3, "": -1,
		"ſuperseded": 0, "aſuperseded": -1, "Superſeded": 0, "SupersededſMerged": -1,
	} {
		if got := index(re, s); got != want {
			t.Errorf("%q: 得到 %d，应为 %d", s, got, want)
		}
	}
}

func TestStripComments(t *testing.T) {
	for in, want := range map[string]string{
		"a <!-- b --> c":                   "a  c",
		"a <!-- b\nc --> d <!-- e":         "a | d ",
		"`<!--` a `` ` <!-- `` b":          "`<!--` a `` ` <!-- `` b",
		"\\`<!-- x -->`":                   "\\``",
		"\\\\`<!-- x -->`":                 "\\\\`<!-- x -->`",
		"```\n<!--\n```\na":                "码|码|码|a",
		"<!--\n```\n-->\na":                "|||a",
		"~~~ go\n<!-- x\n  ~~~\n<!--":      "码|码|码|",
		"````\n```\n~~~~\n``` \n`````\na":  "码|码|码|码|码|a",
		"~~~ a`b\n~~~ x\n~~~\u3000\na":     "码|码|码|a",
		"``` a`b\nc\n    ~~~\nd\n\t```\ne": "``` a`b|c|    ~~~|d|\t```|e",
	} {
		var got []string
		for _, l := range stripComments(splitLines(in)) {
			if l.code && l.text == "" {
				l.text = "码"
			}
			got = append(got, l.text)
		}
		if s := strings.Join(got, "|"); s != want {
			t.Errorf("%q: 得到 %q，应为 %q", in, s, want)
		}
	}
}

func TestTables(t *testing.T) {
	text := strings.Join([]string{
		"| a | b |", "| --- | :-: |", "| 1 | `x|y` |", "| 2 \\| 3 | z", "",
		"a | b", "-|-", "1 | 2", "# 标题 | x",
		"| 列数 | 不符 |", "| --- |", "| x | y |",
		"```", "| a |", "|---|", "```",
		"| 独 |", "|---|", "",
		"| 没有 |", "| 分隔行 |",
	}, "\n")
	var got []string
	for _, tab := range tables(stripComments(splitLines(text))) {
		got = append(got, fmt.Sprintf("%d-%d%s", tab.first, tab.last, tab.header))
		for _, r := range tab.rows {
			got = append(got, fmt.Sprintf("%d%q", r.line, r.cells))
		}
	}
	want := []string{"1-4[a b]", `3["1" "` + "`x|y`" + `"]`, `4["2 | 3" "z"]`, "6-8[a b]", `8["1" "2"]`, "17-18[独]"}
	if !slices.Equal(got, want) {
		t.Errorf("得到\n%s\n应为\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestSplitRow(t *testing.T) {
	for in, want := range map[string][]string{
		"正文": nil, "": nil, "|": {""}, "| a": {"a"}, "a |": nil, "a | b": {"a", "b"}, "| a || b |": {"a", "", "b"},
		`| a \|`: {"a |"}, `| a \\|`: {`a \\`}, "| `a|b` | ``c`|d`` |": {"`a|b`", "``c`|d``"}, "| \\`a | b\\` |": {"`a", "b`"},
	} {
		if got := splitRow(in); !slices.Equal(got, want) || (got == nil) != (want == nil) {
			t.Errorf("%q: 得到 %q，应为 %q", in, got, want)
		}
	}
}

// 七种源码写法各有该认出与不该认出的；词边界按 Unicode，空白也是。
func TestDeclarations(t *testing.T) {
	for i, c := range []struct{ yes, no []string }{
		{[]string{"public struct A", "  public\u3000enum B {", "@x public class C "}, []string{"public func a", "republic class A ", "中public class A ", "public class"}},
		{[]string{"CREATE TABLE a", "x;create  table(", "CREATE TABLE"}, []string{"CREATE TABLES", "CREATE TABLE表", "建表CREATE TABLE a", "RECREATE TABLE a"}},
		{[]string{"export interface A", "export type A = B"}, []string{"export const a", "reexport type A ", "export default class A"}},
		{[]string{"type Foo struct {", "\ttype 	A中 interface{"}, []string{"type foo struct {", "type Foo int", "// type Foo struct {", "type Foo struct"}},
		{[]string{"pub struct A;", "pub trait B "}, []string{"pub fn a", "pub(crate) struct A", "库pub struct A "}},
		{[]string{"@dataclass", "  @dataclass(frozen=True)"}, []string{"@dataclasses", "@dataclass类", "x @dataclass"}},
		{[]string{"class A(BaseModel):", "class A(x, TypedDict)", "class A中 (a.BaseModel)"}, []string{"class A(MyBaseModel):", "class a(BaseModel)", "class A(BaseModels)", "class A(中BaseModel)", "class A(x) BaseModel"}},
	} {
		for _, s := range c.yes {
			if !declarations[i].MatchString(s) {
				t.Errorf("第 %d 条应认出 %q", i+1, s)
			}
		}
		for _, s := range c.no {
			if declarations[i].MatchString(s) {
				t.Errorf("第 %d 条不该认出 %q", i+1, s)
			}
		}
	}
}

func TestStatuses(t *testing.T) {
	d := &doc{lines: splitLines("# T\n> **文档状态**：`[现行]`\n- 状态: a\n**Status:** b\nstatus ： c\n我的状态：d\n状态 x：e\n" + strings.Repeat("\n", 7) + "* 状态：第十五行\n状态：第十六行")}
	if got, want := d.statuses(), []string{"`[现行]`", "a", "** b", "c", "第十五行"}; !slices.Equal(got, want) {
		t.Errorf("得到 %q，应为 %q", got, want)
	}
}

func TestArchivedStatuses(t *testing.T) {
	for s, want := range map[string]bool{
		"Superseded by [ADR-0002](0002-b.md)": true, "`Superseded`": true, "已被 ADR-0002 取代": true, "已废弃": true, "**已取代**": false, "`[已取代]`": true, "ſuperseded": true, "aſuperseded": false,
		"Accepted": false, "Superseded中": false, "Accepted（取代 ADR-0001，原文已废弃）": false, "Accepted [Superseded](x.md)": false, "取代 ADR-0001": false, "已取代了 ADR-0001": false,
	} {
		if got := adrSuperseded(s); got != want {
			t.Errorf("ADR %q: 得到 %v", s, got)
		}
	}
	for s, want := range map[string]bool{
		"`[已合入 v0.1 · 历史归档]`": true, "[Merged] 现行规格见基线": true, "已归档": true, "已合入，不再现行": true, "[现行 · 历史归档]": true, "Archived": true, "ARCHİVED": true, "archıved": true, "[Actıve · Merged]": false, "actİve，Merged": false, "Merged，不再 active": true,
		"`[现行]` 部分已合入": false, "[草案] 已归档": false, "现行，增量已合入": false, "[现行 · 已合入 v1]": false, "Merged中": false, "草案（已归档）": false, "": false, "[已归档](x.md) 草案": false,
	} {
		if got := specArchived(s); got != want {
			t.Errorf("Spec %q: 得到 %v", s, got)
		}
	}
	if !has(specMergedRe, "已合入") || !has(specMergedRe, "Merged") || has(specMergedRe, "unmerged") || !has(specDeltaRe, "增量") || !has(specDeltaRe, "Delta spec") || has(specDeltaRe, "deltas") {
		t.Error("合入与增量的字样认错了")
	}
}

func TestArchivedPaths(t *testing.T) {
	c := &checker{cfg: defaults()}
	c.cfg.archivePrefixes = []string{"docs/archive", "docs/research/"}
	c.cfg.archivePaths = []string{"docs/CORE.md"}
	old := []string{"状态：Superseded"}
	for _, d := range []struct {
		doc
		want bool
	}{
		{doc{path: "docs/archive/a.md"}, true}, {doc{path: "docs/archived/a.md"}, false}, {doc{path: "docs/research/x/a.md"}, true}, {doc{path: "docs/CORE.md"}, true},
		{doc{path: "docs/adr/0001-a.md", lines: old}, true}, {doc{path: "docs/adr/0001-a.md", lines: append([]string{"状态：Accepted"}, old...)}, true}, {doc{path: adrIndex, lines: old}, false},
		{doc{path: "docs/specs/a.md", lines: old}, true}, {doc{path: "docs/specs/a.md", lines: append([]string{"状态：现行"}, old...)}, false}, {doc{path: "docs/specs/a.md"}, false}, {doc{path: specsIndex, lines: old}, false},
		{doc{path: "docs/tasks/a.md", lines: old}, false},
	} {
		if got := c.archived(&d.doc); got != d.want {
			t.Errorf("%s %q: 得到 %v", d.path, d.lines, got)
		}
	}
}

func TestLinkPath(t *testing.T) {
	for in, want := range map[string]string{
		"a.md#x?y": "a.md", "a.md?x#y": "a.md", "?x": "", "#x": "", "HTTPS://x/a%20b?c": "HTTPS://x/a b", "ftp://x": "ftp://x",
		"%FF%FF": "\uFFFD\uFFFD", "%E4%B8": "\uFFFD", "%E4%B8a": "\uFFFDa", "%E4中%AD": "\uFFFD中\uFFFD", "%ED%A0%80": "\uFFFD\uFFFD\uFFFD", "%F0%9F%98.md": "\uFFFD.md", "%EF%BF%BD%80": "\uFFFD\uFFFD",
		"a%20b%zz%4": "a b%zz%4", "%E4%B8%AD.md": "中.md", "a+b": "a+b",
	} {
		if got := (link{target: in}).path(); got != want {
			t.Errorf("%q: 得到 %q，应为 %q", in, got, want)
		}
	}
}

// 期望值取自 Python 的 str.lower()。
func TestLower(t *testing.T) {
	for in, want := range map[string]string{
		"": "", "Status 状态": "status 状态", "APİ": "api\u0307", "ıI": "ıi", "ẞǅ": "ßǆ",
		"ΚΌΣΜΟΣ ΚΌΣΜΟΣ": "κόσμος κόσμος", "ΣΆΒΒΑΤΟ": "σάββατο", "Σ": "σ", "1Σ": "1σ", "ΑΣ1": "ας1", "ΑΣΣ": "ασς", "aΣ中": "aς中", "中Σ": "中σ",
		"ΑΣ.": "ας.", "ΑΣ.Α": "ασ.α", "ΑΣ’ Α": "ας’ α", "Α\u0301Σ": "α\u0301ς", ".Σ": ".σ", "ªΣ": "ªς", "ʰΣ": "ʰσ", "ⓐΣ": "ⓐς", "ⒶΣ": "ⓐς", "ǅΣ": "ǆς",
	} {
		if got := lower(in); got != want {
			t.Errorf("%q: 得到 %q，应为 %q", in, got, want)
		}
	}
}
