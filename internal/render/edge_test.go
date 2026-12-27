package render

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// 图片按实际内容放行：软链或改名都不能把原型页面带进产物。
func TestImagesAreCheckedByContent(t *testing.T) {
	const marker = "https://cdn.example/x.js"
	valid := map[string]string{
		"a.png": pngData, "b.JPG": "\xff\xd8\xff\xe0正文", "c.jpeg": "\xff\xd8\xff\xdb正文", "d.gif": "GIF89a正文", "e.webp": "RIFF\x10\x00\x00\x00WEBPVP8 ",
		"f.svg": "\ufeff<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<!DOCTYPE svg PUBLIC \"x\" \"y\">\n<!-- 注释 -->\n<svg xmlns=\"http://www.w3.org/2000/svg\"/>",
		"g.svg": "<svg xmlns=\"http://www.w3.org/2000/svg\"><style>a{}</style><svg><text>文字 &amp; 字</text></svg></svg>\n<!-- 尾注 -->\n",
	}
	fake := map[string]string{
		"page.html": `<!doctype html><script src="` + marker + `"></script>`,
		"fake.png":  "<html>" + marker, "fake.svg": "<!doctype html><html><svg/>" + marker, "html.svg": "<html><svg/>" + marker + "</html>", "raster.dat": pngData, "text.svg": "说明 " + marker, "empty.svg": "",
		"tail.svg": "<svg/><div>" + marker + "</div>", "text-tail.svg": "<svg></svg>" + marker, "two.svg": "<svg/><svg/>", "open.svg": "<svg><g></g>", "cross.svg": "<svg><g></svg></g>",
		"proto.html": "<svg/><div>" + marker + "</div>", "empty.gif": "", "short.webp": "RIFF",
	}
	dir := t.TempDir()
	files := map[string]string{}
	var md strings.Builder
	for _, group := range []map[string]string{valid, fake} {
		for name, data := range group {
			files["docs/ui/"+name] = data
			md.WriteString("![" + name + "](ui/" + name + ")\n\n")
		}
	}
	files["docs/a.md"] = md.String() + "![别名](ui/preview.png) [链接](ui/preview.png) ![原型](ui/preview.svg)"
	if err := os.MkdirAll(filepath.Join(dir, "docs/ui"), 0o755); err != nil {
		t.Fatal(err)
	}
	for alias, to := range map[string]string{"preview.png": "page.html", "preview.svg": "proto.html"} {
		if err := os.Symlink(to, filepath.Join(dir, "docs/ui", alias)); err != nil {
			t.Fatal(err)
		}
	}
	out := buildDir(t, dir, files, Options{})
	for name := range valid {
		if out["docs/ui/"+name] != valid[name] {
			t.Errorf("%s 是有效图片，应随站提供", name)
		}
		wants(t, "正文", out["docs/a.html"], `<img src="../docs/ui/`+name+`"`)
	}
	for name, data := range out {
		if path.Ext(name) != ".html" && !strings.HasPrefix(name, "_ci/") && valid[path.Base(name)] == "" {
			t.Errorf("伪图片 %s 进入了产物", name)
		}
		lacks(t, name, data, marker)
	}
	wants(t, "正文", out["docs/a.html"], chip("docs/ui/fake.png", "fake.png"), chip("docs/ui/preview.png", "别名"), chip("docs/ui/preview.png", "链接"), chip("docs/ui/preview.svg", "原型"))
}

// 图片可能存在却读不到时整站作废，由服务端保留旧版并重试，不发布缺图的页面。
func TestUnreadableImageFailsTheBuild(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root 不受文件权限限制")
	}
	for _, locked := range []string{"assets/a.png", "assets"} {
		for _, md := range []string{"![图](../assets/a.png)", "[图](../assets/a.png)", "![图](/assets/a.png)", "![图](../alias.png)"} {
			dir := t.TempDir()
			write(t, dir, map[string]string{"docs/a.md": md, "assets/a.png": pngData})
			if err := os.Symlink("assets/a.png", filepath.Join(dir, "alias.png")); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(filepath.Join(dir, locked), 0); err != nil {
				t.Fatal(err)
			}
			_, err := renderDir(t, dir, Options{})
			if err := os.Chmod(filepath.Join(dir, locked), 0o755); err != nil { // 否则临时目录无法清理
				t.Fatal(err)
			}
			if err == nil || !strings.Contains(err.Error(), "读取图片") || !strings.Contains(err.Error(), ".png") {
				t.Errorf("%s 不可访问，正文 %s：应报告读不出的图片，实为 %v", locked, md, err)
			}
		}
	}
}

// 确定不存在、越界或根本不是文件的图片地址只影响这一处显示，不能拖垮整站。
func TestImagesThatCannotExistOnlyDegrade(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"docs/a.md": "![缺](no.png) ![文件下](a.md/x.png) ![目录](dir.png) ![循环](loop.png) ![空字符](a%00.png) ![超长](" + strings.Repeat("长", 300) + ".png)\n\n" +
			"![越界](../../x.png) ![仓外](/Users/x/y.png) ![外链](out.png)",
		"docs/dir.png/x.txt": "",
	})
	for alias, to := range map[string]string{"loop.png": "loop.png", "out.png": t.TempDir()} {
		if err := os.Symlink(to, filepath.Join(dir, "docs", alias)); err != nil {
			t.Fatal(err)
		}
	}
	out, err := renderDir(t, dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	page := out["docs/a.html"]
	if chips, denied := strings.Count(page, `class="path-chip"`), strings.Count(page, `class="path-denied"`); chips != 6 || denied != 3 {
		t.Errorf("路径胶囊 %d 个（应为 6），停用 %d 个（应为 3）\n%s", chips, denied, page)
	}
}

// 仓内 a.html 原型与 a.md 生成的页面同名；无论谁先渲染，都不能把生成的页面当成图片或链接目标。
func TestPrototypeSharingAPageNameIsNeverServed(t *testing.T) {
	for _, order := range []string{"| `docs/a.md` | 甲 |\n| `docs/b.md` | 乙 |", "| `docs/b.md` | 乙 |\n| `docs/a.md` | 甲 |"} {
		out := build(t, map[string]string{
			"docs/TREE.md": "| 文件 | 摘要 |\n| - | - |\n" + order + "\n",
			"docs/a.md":    "# 甲", "docs/a.html": "<p>原型</p>", "docs/b.md": "[原型](a.html) ![图](a.html)",
		})
		wants(t, "正文", out["docs/b.html"], "<p>"+chip("docs/a.html", "原型")+" "+chip("docs/a.html", "图")+"</p>")
		lacks(t, "正文", out["docs/b.html"], "<img")
		lacks(t, "甲的页面", out["docs/a.html"], "<p>原型</p>")
	}
}

func TestUnnumberedADRStaysReachable(t *testing.T) {
	out := build(t, map[string]string{"docs/adr/notes.md": "# 讨论记录"}) // siteProblems 核对左栏不断链
	wants(t, "决策总览", out["adr.html"], `href="docs/adr/notes.html"`, `<span class="row-title">讨论记录</span>`)

	out = build(t, map[string]string{
		"docs/PROGRESS.md": "# P", "docs/adr/README.md": "# 索引", "docs/adr/notes.md": "# 讨论记录", "docs/adr/0001-a.md": "# ADR-0001: 甲\n**状态**：Superseded by ADR-0002", "docs/adr/0002-b.md": "# ADR-0002: 乙",
	})
	adr, home := out["adr.html"], out["index.html"]
	if strings.Count(adr, `<a class="row"`) != 3 || strings.Index(adr, ">讨论记录</span><span class=\"row-note\"") < strings.Index(adr, `>0001<`) {
		t.Error("未编号文档应排在编号决策之后")
	}
	lacks(t, "首页的最近决策", home, "讨论记录")
	wants(t, "首页", home, `<h2>最近决策</h2><span class="count">2</span>`)
	wants(t, "归档", out["cold.html"], `href="docs/adr/0001-a.html"`)
}

func TestMilestoneLinkTargetsTheRightHeading(t *testing.T) {
	out := build(t, map[string]string{"docs/PROGRESS.md": "## 驾驶舱速览\n- **正在进行**：x\n\n### 里程碑总览说明\n\n## 2. **里程碑总览**\n\n| 名 | 状态 |\n| - | - |\n| a | DONE |\n"})
	wants(t, "首页", out["index.html"], `href="docs/PROGRESS.html#2-%E9%87%8C%E7%A8%8B%E7%A2%91%E6%80%BB%E8%A7%88">完整表格{arrow}</a>`)
}

func TestMilestoneGroupsFoldOnlyFinishedOnes(t *testing.T) {
	home := build(t, map[string]string{"docs/PROGRESS.md": "## 驾驶舱速览\n- **正在进行**：x\n\n## 里程碑总览\n\n| 名 | 状态 | 说明 |\n| - | - | - |\n" +
		"| a | ARCHIVED | DONE |\n| DONE | BLOCKED | x |\n| c | 未定 | DONE |\n| d | PENDING | x |\n| e | DONE | x |\n| f | IN_PROGRESS | x |\n"})["index.html"]
	var got []string
	for _, m := range regexp.MustCompile(`<details( open)?><summary><span class="pill" data-tone="\w+">(\S+) <b>1</b>`).FindAllStringSubmatch(home, -1) {
		got = append(got, m[2]+m[1])
	}
	if want := []string{"需介入 open", "进行中 open", "待开始 open", "未标状态 open", "已完成", "已归档"}; !slices.Equal(got, want) {
		t.Errorf("分组 = %q\nwant   %q", got, want)
	}
}

func TestMilestoneGroupFollowsTheFirstOfEquallyNamedColumns(t *testing.T) {
	home := build(t, map[string]string{"docs/PROGRESS.md": "## 驾驶舱速览\n- **正在进行**：x\n\n## 里程碑总览\n\n| 里程碑 | 当前状态 | CI状态 | 说明 |\n| - | - | - | - |\n| M1 | IN_PROGRESS | DONE | x |\n"})["index.html"]
	wants(t, "首页", home, `<details open><summary><span class="pill" data-tone="progress">进行中 <b>1</b>`)
	lacks(t, "首页", home, "已完成 <b>")
}

func TestIdeaTallyCountsLedgerRows(t *testing.T) {
	page := build(t, map[string]string{"docs/IDEAS.md": "| 状态 | 含义 |\n| - | - |\n| `inbox` | 待定 |\n| `killed` | 不做 |\n\n" +
		"| 想法状态 | 含义 |\n| - | - |\n| `inbox` | 待定 |\n| `killed` | 不做 |\n\n" +
		"| 编号 | 想法 / 遗留点 | 状态 |\n| - | - | - |\n| 1 | go | `inbox` |\n| 2 | 乙 | [inbox](a.md) |\n| 3 | 丙 | **killed** |\n| 4 | 丁 | 讨论中 |\n", "docs/a.md": "# A"})["docs/IDEAS.html"]
	wants(t, "想法", page, `共 <b>4</b> 条</span><span class="pill" data-tone="wait">inbox <b>2</b></span><span class="pill" data-tone="none">讨论中 <b>1</b></span><span class="pill" data-tone="over">killed <b>1</b></span></div>`,
		`<td data-col="short"><a href="../docs/a.html">inbox</a></td>`)
	lacks(t, "没有台账的想法页", build(t, map[string]string{"docs/IDEAS.md": "# 想法\n- 甲"})["docs/IDEAS.html"], `class="tally"`)
}

// 台账须有想法列与状态列各一：一列不能身兼两职，先后不影响计数；解释状态含义的列不是状态列，说明表因此不计入。
func TestIdeaTallyTellsLedgersFromLegends(t *testing.T) {
	const ledger = "| 编号 | 想法 | 状态 |\n| - | - | - |\n| 1 | 甲 | inbox |\n"
	tallied := func(what, md string) {
		t.Helper()
		page := build(t, map[string]string{"docs/IDEAS.md": md})["docs/IDEAS.html"]
		if !strings.Contains(page, `共 <b>1</b> 条</span><span class="pill" data-tone="wait">inbox <b>1</b></span></div>`) {
			t.Errorf("%s：应只统计 1 条 inbox，实为 %s", what, regexp.MustCompile(`(?s)<div class="tally">.*?</div>|$`).FindString(page))
		}
	}
	for _, header := range []string{
		"想法状态 | 含义", "想法状态 | 状态说明", "状态说明 | 想法状态", "想法状态 | 状态的含义", "想法状态 | 状态定义（示例）", "想法状态 | **状态解释**", "想法状态 | 状态说明（一）（二）", "状态 | 状态说明",
	} {
		legend := "| " + header + " |\n| - | - |\n| inbox | 待定 |\n| killed | 不做 |\n\n"
		if page := build(t, map[string]string{"docs/IDEAS.md": legend})["docs/IDEAS.html"]; strings.Contains(page, `class="tally"`) {
			t.Errorf("说明表 %s 不应显示计数条", header)
		}
		tallied("说明表 "+header+" 与台账并存", legend+ledger)
	}
	for header, row := range map[string]string{
		"想法状态 | 想法 / 遗留点": "inbox | 甲", "想法 / 遗留点 | 想法状态": "甲 | inbox",
		"状态 | 想法与状态说明": "inbox | killed", "想法与状态说明 | 状态": "killed | inbox", "想法与状态说明 | 处理状态": "甲 | inbox",
		"状态说明 | 想法 | 状态": "killed | 甲 | inbox", "想法状态 | 想法 | 处理状态": "inbox | 甲 | killed",
		"想法与状态 | 想法状态 | 想法": "killed | inbox | 甲", // 都含「状态」时取最接近的
		"想法与状态 | 当前的处理状态":   "killed | inbox",     // 最接近的只能当想法列，退到下一个
		"想法 | 当前状态 | PR状态":  "甲 | inbox | killed", "状态（见说明） | 原状态 | 想法": "inbox | killed | 甲",
		"**想法** | **状态**": "甲 | inbox", "状态（见说明） | 想法": "inbox | 甲",
	} {
		tallied("台账 "+header, "| "+header+" |\n|"+strings.Repeat(" - |", strings.Count(header, "|")+1)+"\n| "+row+" |\n")
	}
}

func TestHomeExcerptsKeepReferenceLinks(t *testing.T) {
	home := build(t, map[string]string{
		"docs/PROGRESS.md": "## 驾驶舱速览\n- **等我介入**：[验收][r]\n\n补充 [r]\n\n## 里程碑总览\n\n| 名 | 状态 | 说明 |\n| - | - | - |\n| [M1][r] | DONE | [报告][R] |\n\n## 尾\n\n[r]: tasks/a.md \"提示\"\n",
		"docs/tasks/a.md":  "# 甲",
	})["index.html"]
	wants(t, "首页", home, `<div class="glance-body"><a href="docs/tasks/a.html" title="提示">验收</a></div>`, `补充 <a href="docs/tasks/a.html" title="提示">r</a>`,
		`<span class="stage-name">M1</span><span class="stage-note"><a href="docs/tasks/a.html" title="提示">报告</a></span>`)
}

func TestHeadingNamedContentDoesNotClashWithTheFrame(t *testing.T) {
	page := build(t, map[string]string{"docs/a.md": "## Content\n## content\n"})["docs/a.html"] // siteProblems 核对 id 唯一
	wants(t, "页面", page, `<h2 id="content">`, `<h2 id="content-1">`, `<a href="#content" data-level="2">Content</a>`)
	skip := regexp.MustCompile(`<a class="skip" href="#([^"]+)"`).FindStringSubmatch(page)[1]
	wants(t, "跳到正文", page, `<main class="page" id="`+skip+`">`)
}

func TestAnchorsTurnEveryBlankIntoHyphen(t *testing.T) {
	out := build(t, map[string]string{
		"docs/a.md": "### 0A\u3000先冻结现状\n### 甲\t乙\n### 丙\u00a0丁\n",
		"docs/b.md": "[一](a.md#0a-先冻结现状) [二](a.md#甲-乙) [三](a.md#丙-丁)", // siteProblems 核对锚点存在
	})
	wants(t, "标题", out["docs/a.html"], `id="0a-先冻结现状"`, `id="甲-乙"`, `id="丙-丁"`)
}

func TestChineseBoldKeepsLegalNesting(t *testing.T) {
	for md, want := range map[string]string{
		"**说明（**重点**）详情**":                           "<strong>说明（<strong>重点</strong>）详情</strong>",
		"**他说“**重点**”而已**":                           "<strong>他说“<strong>重点</strong>”而已</strong>",
		"**见《*书名*》一节**":                              "<strong>见《<em>书名</em>》一节</strong>",
		"**标签：**正文里有**重点**。":                         "<strong>标签：</strong>正文里有<strong>重点</strong>。",
		"用**「方案」**Claude 做":                          "用<strong>「方案」</strong>Claude 做",
		"涨**5%**后":                                   "涨<strong>5%</strong>后",
		"甲**）乙**丙":                                   "甲**）乙**丙",
		"见 a*（旧）与 b*（新）":                             "见 a*（旧）与 b*（新）",
		"5*（3+4）*2":                                  "5*（3+4）*2",
		"**见 [甲](https://e.com/a*（旧）*b)**后":          `<strong>见 <a href="https://e.com/a*（旧）*b" target="_blank" rel="noreferrer">甲</a></strong>后`,
		"见 https://e.com/a*（旧）与 https://e.com/b*（新）": `见 <a href="https://e.com/a" target="_blank" rel="noreferrer">https://e.com/a</a>*（旧）与 <a href="https://e.com/b" target="_blank" rel="noreferrer">https://e.com/b</a>*（新）`,
	} {
		if got := prose(t, md); got != "<p>"+want+"</p>\n" {
			t.Errorf("%q\n got %s\nwant %s", md, got, want)
		}
	}
}

func TestBadgesIgnoreLiteralAndStruckText(t *testing.T) {
	body := prose(t, "| a | b |\n| - | - |\n| `DONE*` | ~~DONE~~ |\n| `**DONE**` | DONE\\* |\n| [DONE](https://e.com) | **DONE** |\n| ***`DONE`*** | DONE ✅ |\n")
	wants(t, "表格", body, "<code>DONE*</code>", "<del>DONE</del>", "<code>**DONE**</code>", ">DONE*</td>", `rel="noreferrer">DONE</a>`)
	if n := strings.Count(body, `<span class="pill" data-tone="done">DONE</span>`); n != 3 {
		t.Errorf("徽章应为 3 个，实为 %d\n%s", n, body)
	}
}

func TestBrandKeepsLiteralAsterisk(t *testing.T) {
	wants(t, "首页", build(t, map[string]string{"README.md": "# 2 * 3 __倍__"})["index.html"], `<span class="brand-name">2 * 3 倍</span>`)
}
