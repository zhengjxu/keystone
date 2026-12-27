package render

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"html"
	"maps"
	"os"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"context-infra/internal/assets"
	"context-infra/internal/model"
)

// 与 npm 上 mermaid@11.17.2 的 dist/mermaid.min.js 逐字节一致。
const mermaidSHA256 = "WB7X10vZBI0OOpE2OSfXLvIpQtdyJUayf3zCnjU5Drg="

const mermaidDoc = "# 图\n\n```mermaid\ngraph LR; A-->B\n```\n"

// 图表组件有 3.5 MB：没有图的仓库不带它，没有图的页面不加载它。
func TestMermaidIsLoadedOnlyWhereNeeded(t *testing.T) {
	loads := func(page string) bool { return strings.Contains(page, "mermaid.min.js") }

	none := build(t, map[string]string{"docs/specs/a.md": "# A\n\n```js\nmermaid\n```\n"})
	for name, page := range none {
		if strings.Contains(name, "mermaid") || strings.HasSuffix(name, ".html") && loads(page) {
			t.Errorf("没有图的仓库不应带图表组件: %s", name)
		}
	}

	some := build(t, map[string]string{"docs/specs/a.md": mermaidDoc, "docs/specs/b.md": "# B", "docs/PROGRESS.md": "# 进度"})
	sum := sha256.Sum256([]byte(some["_ci/mermaid.min.js"]))
	if got := base64.StdEncoding.EncodeToString(sum[:]); got != mermaidSHA256 || !strings.Contains(some["_ci/mermaid.LICENSE"], "The MIT License (MIT)") {
		t.Errorf("有图的仓库应附带核对过的图表组件及其许可证，SHA-256 = %s", got)
	}
	for name, page := range some {
		if strings.HasSuffix(name, ".html") && loads(page) != (name == "docs/specs/a.html") {
			t.Errorf("%s 加载图表组件 = %v", name, loads(page))
		}
	}
	wants(t, "含图页面", some["docs/specs/a.html"], `<link rel="stylesheet" href="../../_ci/style.css">`+"\n"+`<script src="../../_ci/mermaid.min.js"></script>`+"\n"+`<script src="../../_ci/app.js"></script>`+"\n"+`<script src="../../_ci/search-index.js" async></script>`+"\n</head>")

	for what, files := range map[string]map[string]string{
		"速览补充说明": {"docs/PROGRESS.md": "## 驾驶舱速览\n- **当前版本**：v1\n\n补充\n\n```mermaid\ngraph LR; A-->B\n```\n"},
		"整篇回退":   {"docs/PROGRESS.md": mermaidDoc},
	} {
		if out := build(t, files); !loads(out["index.html"]) || out["_ci/mermaid.min.js"] == "" {
			t.Errorf("首页因%s含图，也要加载图表组件", what)
		}
	}
}

// 摘录速览时，代码与图表源码里的分隔线、列表样的行都要原样保留；代码之外的分隔线不显示。
func TestOverviewKeepsCodeVerbatim(t *testing.T) {
	const chart, code = "---\ntitle: 流程\n---\ngraph LR; A-->B\n", "a: 1\n---\n- **标签**：值\n\n***\nb: 2\n"
	const chartHTML, codeHTML = "<pre class=\"diagram-src\" hidden>\n---\ntitle: 流程\n---\ngraph LR; A--&gt;B\n</pre>", "<pre><code>" + code + "</code></pre>"
	fence := func(indent string) string {
		text := "```mermaid\n" + chart + "```\n\n~~~yaml\n" + code + "~~~\n"
		return indent + strings.ReplaceAll(strings.TrimSuffix(text, "\n"), "\n", "\n"+indent) + "\n"
	}
	for what, body := range map[string]string{
		"单独成段":   "- **当前版本**：v1\n\n---\n\n" + fence("") + "\n---\n",
		"紧跟在列表后": "- **当前版本**：v1\n" + fence("") + "\n***\n",
		"属于某一项":  "- **当前版本**：v1\n\n" + fence("  "),
		"没有列表项":  fence("") + "\n---\n",
		"整体缩进一格": "- **当前版本**：v1\n\n" + fence(" "),
		"只缩进围栏":  "- **当前版本**：v1\n\n ```mermaid\n" + chart + " ```\n\n ~~~yaml\n" + code + " ~~~\n",
		"紧跟且缩进":  "- **当前版本**：v1\n" + fence(" "),
		"开头就缩进":  fence("  ") + "\n- **当前版本**：v1\n",
		"段落后缩进":  "- **当前版本**：v1\n\n补充\n\n" + fence("   "),
		"用制表符缩进": "- **当前版本**：v1\n\n" + fence("\t"),
		"属于子列表":  "- **当前版本**：\n  1. 甲\n\n" + fence("     "),
		"属于普通条目": "- 没有标签\n\n" + fence("  ") + "\n- **当前版本**：v1\n",
	} {
		out := build(t, map[string]string{"docs/PROGRESS.md": "## 驾驶舱速览\n" + body})
		for _, name := range []string{"index.html", "docs/PROGRESS.html"} {
			wants(t, what+" "+name, out[name], chartHTML, codeHTML)
		}
		if shown := strings.NewReplacer(chartHTML, "", codeHTML, "").Replace(out["index.html"]); regexp.MustCompile("graph LR|a: 1|b: 2|~~~|```").MatchString(shown) {
			t.Errorf("%s: 代码漏到了代码块之外", what)
		}
		lacks(t, what, out["index.html"], "<hr")
	}
}

// 条目里的代码只去掉列表结构的缩进，正文开头与行中的制表符都不能换成空格，否则复制出的 Makefile 无法使用。
func TestOverviewKeepsTabsInCode(t *testing.T) {
	const makefile = "build:\n\techo ok\nx\ty\n"
	for md, want := range map[string]string{
		"- **正在进行**：试跑\n\n      build:\n      \techo ok\n      x\ty\n":                  makefile,
		"- **正在进行**：\n  1. 甲\n\n         build:\n         \techo ok\n         x\ty\n":   makefile,
		"- **正在进行**：试跑\n\n\t\tbuild:\n\t\t\techo ok\n\t\tx\ty\n":                        "  build:\n  \techo ok\n  x\ty\n",
		"- **正在进行**：试跑\n\n  > ```\n  > build:\n  > \techo ok\n  > x\ty\n  > ```\n":      makefile,
		"- **正在进行**：试跑\n\n  ```\n  build:\n  \techo ok\n  x\ty\n  ```\n":                makefile,
		"- **正在进行**：试跑\n\n\t```\n\tbuild:\n\t\techo ok\n\tx\ty\n\t```\n":                makefile,
		"- **正在进行**：试跑\n\n    ```\n  \tbuild:\n    \techo ok\n\tx\ty\n    ```\n":        makefile, // 空格与制表符混用
		"- **正在进行**：试跑\n\n  \t~~~makefile\n   build:\n   \techo ok\n   x\ty\n  \t~~~\n": makefile,
	} {
		out := build(t, map[string]string{"docs/PROGRESS.md": "## 驾驶舱速览\n" + md})
		for _, name := range []string{"index.html", "docs/PROGRESS.html"} {
			wants(t, fmt.Sprintf("%s %q", name, md), out[name], "<pre><code>"+want+"</code></pre>")
		}
	}
}

// 求助内容写在代码块里时，首页同样要提醒，代码逐字保留。
func TestNeedCardReadsCode(t *testing.T) {
	const code = "<pre><code>无法登录 &amp;amp; 请授权\n</code></pre>"
	for _, md := range []string{
		"\n  ~~~text\n  无法登录 &amp; 请授权\n  ~~~\n  暂无替代方案\n",
		"\n\n      无法登录 &amp; 请授权\n\n  暂无替代方案\n",
	} {
		out := build(t, map[string]string{"docs/PROGRESS.md": "## 驾驶舱速览\n- **等我介入**：" + md})
		wants(t, md, out["index.html"], `data-kind="need" data-need="yes"`, code)
		wants(t, md, out["docs/PROGRESS.html"], code)
	}
}

// 速览的语法节点由同一个 Site 共享，渲染只能读不能写；须配合 -race 运行。
func TestRenderSharesSiteAcrossGoroutines(t *testing.T) {
	const body = "\n\n  ### 小节\n\n  ```go\n  x\n  ```\n\n  | 甲 | 乙 |\n  | - | -: |\n  | [丙](CORE.md) | ![丁](x.png) |\n\n"
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"docs/CORE.md":     mermaidDoc,
		"docs/PROGRESS.md": "## 驾驶舱速览\n- **等我介入**：甲" + body + "- 乙" + body + "### 补充\n\n~~~mermaid\ngraph LR\n~~~\n\n## 里程碑总览\n\n| 名称 | 状态 |\n| - | - |\n| M1 | DONE |\n",
	})
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	site, err := model.Scan(root, "demo")
	if err != nil {
		t.Fatal(err)
	}
	var pages [4]map[string][]byte
	var wg sync.WaitGroup
	for i := range pages {
		wg.Add(1)
		go func() {
			defer wg.Done()
			pages[i], _ = Render(site, root, Options{})
		}()
	}
	wg.Wait()
	wants(t, "首页", string(pages[0]["index.html"]), `<h3 id="小节">`, `<h3 id="小节-1">`, `<h3 id="补充">`, `<span class="lang">go</span>`)
	for i, p := range pages {
		if !reflect.DeepEqual(p, pages[0]) {
			t.Errorf("第 %d 次渲染的结果不同", i+1)
		}
	}
}

// 摘标签只动标签本身：后面的行内标记、链接与换行同正文页一样，标签后没有别的内容时不留空段落。
func TestOverviewDropsOnlyTheLabel(t *testing.T) {
	for md, want := range map[string]string{
		"- **标**：值":                     "值",
		"- **标**： **甲**`乙`":             "<strong>甲</strong><code>乙</code>",
		"- **标：**[甲](https://e.com)":    `<a href="https://e.com" target="_blank" rel="noreferrer">甲</a>`,
		"- **标**： https://e.com/a_b":    `<a href="https://e.com/a_b" target="_blank" rel="noreferrer">https://e.com/a_b</a>`,
		"- **标**：https://e.com":         "https://e.com", // 冒号后没有空格，正文页与 GitHub 同样不识别
		"- **标**：![图](https://e.com/x)": `<a href="https://e.com/x" target="_blank" rel="noreferrer">图</a>`,
		"- **`标` 甲**：值":                 "值",
		"- **标 **：值":                    "值", // 不成立的强调也算标签
		"- **甲**、**乙**：值":               "值",
		"- **标**：甲  \n  乙\\\n  丙":       "甲<br>\n乙<br>\n丙",
		"- **标**：  \n  甲\n  乙":          "甲\n乙",
		"- **标：**\r\n  甲\r\n":           "甲",
		"- **标**：<br>甲<br>乙":            "甲<br>乙",
		"- **标**：值\n  - 甲":              "<p>值</p>\n<ul>\n<li>甲</li>\n</ul>\n",
		"- **标**：\n\n  1. 甲\n":          "<ol>\n<li>甲</li>\n</ol>\n",
		"- **标**：":                      "",
		"- **甲 `乙**：丙` 丁**：值":           "<strong><code>丙</code> 丁</strong>：值", // 标签的结尾落在代码中间，其余内容仍在
	} {
		home := build(t, map[string]string{"docs/PROGRESS.md": "## 驾驶舱速览\n" + md})["index.html"]
		_, home, _ = strings.Cut(home, `<div class="glance-body">`)
		if got, _, _ := strings.Cut(home, "</div></section>"); got != want {
			t.Errorf("%q\n got %q\nwant %q", md, got, want)
		}
	}
}

// 摘录只去掉带标签的条目与分隔线，前后的内容各自成段，不会并到一起；首行缩进也要保留。
func TestOverviewKeepsBlocksApart(t *testing.T) {
	rest := func(md string) string {
		home := build(t, map[string]string{"docs/PROGRESS.md": "## 驾驶舱速览\n" + md})["index.html"]
		_, home, _ = strings.Cut(home, `<div class="prose">`)
		home, _, _ = strings.Cut(home, "</div>")
		return home
	}
	code := func(body string) string {
		return `<figure class="code"><figcaption><span class="lang">纯文本</span><button type="button" class="btn" data-action="copy-code">{copy}<span>复制代码</span></button></figcaption><pre><code>` + body + "</code></pre></figure>\n"
	}
	for md, want := range map[string]string{
		"甲\n***\n乙\n":                     "<p>甲</p>\n<p>乙</p>\n",
		"甲\n- **版本**：v1\n\n乙\n":           "<p>甲</p>\n<p>乙</p>\n",
		"- 甲\n\n---\n\n    乙\n":           "<ul>\n<li>甲</li>\n</ul>\n" + code("乙\n"),
		"    甲\n      乙\n\n- **版本**：v1\n": code("甲\n  乙\n"),
		"- 甲\n- **版本**：v1\n- 乙\n  1. 丙\n": "<ul>\n<li>甲</li>\n</ul>\n<ul>\n<li>乙\n<ol>\n<li>丙</li>\n</ol>\n</li>\n</ul>\n",
		"- **版本**：v1\n\n---\n":            "",
		"- 甲\n- 乙\n\n---\n":               "<ul>\n<li>甲</li>\n<li>乙</li>\n</ul>\n",
		"```\n甲\n":                        code("甲\n"),
		"3. 甲\n4. 乙\n":                    "<ol start=\"3\">\n<li>甲</li>\n<li>乙</li>\n</ol>\n",
	} {
		if got := strings.TrimPrefix(rest(md), "\n"); got != strings.ReplaceAll(want, "{copy}", string(icon("copy"))) {
			t.Errorf("%q 的补充内容\n got %q\nwant %q", md, got, want)
		}
	}
}

// 图表组件有 3.5 MB：同一次渲染只备一份，不随含图页数增加。
func TestMermaidIsCopiedOncePerRender(t *testing.T) {
	cost := func(pages int) uint64 {
		dir, files := t.TempDir(), map[string]string{}
		for i := range pages {
			files[fmt.Sprintf("docs/specs/%d.md", i)] = mermaidDoc
		}
		write(t, dir, files)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		if _, err := renderDir(t, dir, Options{}); err != nil {
			t.Fatal(err)
		}
		runtime.ReadMemStats(&after)
		return after.TotalAlloc - before.TotalAlloc
	}
	cost(1) // 首次还包括解压
	if one, many := cost(1), cost(6); many > one+3<<20 {
		t.Errorf("1 页含图分配 %d 字节，6 页分配 %d 字节", one, many)
	}
}

// 「等我介入」的编号与标题旁的数目都只数顶层条目，有序无序一视同仁。
func TestNeedCardNumbersEveryTopLevelItem(t *testing.T) {
	for md, want := range map[string]string{
		"\n  - 甲\n  - 乙": "2",
		"\n  1. 甲\n  2. 乙\n\n  另外\n\n  - 丙\n  - 丁": "4",
		"\n  - 甲\n    1. 子\n    2. 子\n  - 乙":       "2",
		"\n\t1. 甲\n\t\t- 子\n\t2. 乙":                "2",
	} {
		home := build(t, map[string]string{"docs/PROGRESS.md": "## 驾驶舱速览\n- **等我介入**：" + md + "\n"})["index.html"]
		wants(t, md, home, `data-need="yes"`, `等我介入<span class="count">`+want+`</span></h2>`)
	}
	style, err := assets.FS.ReadFile("style.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{".glance-body { counter-reset: n; }", ".glance-body > :is(ol, ul) > li { counter-increment: n;", ".glance-body > :is(ol, ul) > li::before { content: counter(n);"} {
		if !strings.Contains(string(style), `.glance-card[data-need="yes"] `+rule) {
			t.Errorf("样式缺少编号规则 %s", rule)
		}
	}
}

// 调用方改动拿到的产物，不得影响下一次渲染。
func TestRendersDoNotShareAssets(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{"README.md": mermaidDoc})
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	site, err := model.Scan(root, "demo")
	if err != nil {
		t.Fatal(err)
	}
	render := func() map[string][]byte {
		out, err := Render(site, root, Options{})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	first, want := render(), map[string]string{}
	for name, body := range first {
		want[name] = string(body)
		clear(body)
	}
	for name, body := range render() {
		if string(body) != want[name] {
			t.Errorf("%s 受到上次改动的影响", name)
		}
	}
	for _, name := range []string{"style.css", "app.js", "mermaid.min.js", "mermaid.LICENSE"} {
		if want[assetDir+name] == "" {
			t.Errorf("缺少 %s", name)
		}
	}
}

// 静态导出不得连接热更新；预览页的 CSP、标记与提示条三者齐备。
func TestOnlyDevPagesReloadThemselves(t *testing.T) {
	const base = `default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; base-uri 'none'; form-action 'none'`
	for dev, want := range map[bool]string{false: base, true: base + "; connect-src 'self'"} {
		out := buildDir(t, t.TempDir(), map[string]string{"docs/specs/a.md": mermaidDoc, "docs/IDEAS.md": "# I", "docs/PROGRESS.md": "# P"}, Options{Dev: dev})
		for name, page := range out {
			if !strings.HasSuffix(name, ".html") {
				continue
			}
			if got := html.UnescapeString(regexp.MustCompile(`Content-Security-Policy" content="([^"]*)"`).FindStringSubmatch(page)[1]); got != want {
				t.Errorf("Dev=%v %s: CSP = %s", dev, name, got)
			}
			if dev {
				wants(t, name, page, `<html lang="zh-CN" data-dev>`, `<div class="page-in">`+"\n"+`<div class="notice" role="alert" hidden>{alert}<span>文档重建失败，当前仍显示上一版本：<code></code></span></div>`)
			} else {
				wants(t, name, page, `<html lang="zh-CN">`)
				lacks(t, name, page, "data-dev", "notice", "connect-src")
			}
		}
	}
}

// 页面里的图标都要有定义，也不留没人用的定义；其 id 不得与标题锚点重名。
func TestIconsResolveAndNeverClashWithHeadings(t *testing.T) {
	symbolRe, useRe := regexp.MustCompile(`<symbol id="([^"]+)"`), regexp.MustCompile(`<use href="#([^"]+)"`)
	files := map[string]string{
		"docs/PROGRESS.md": "## 驾驶舱速览\n- **等我介入**：看\n- **当前版本**：v1\n- **正在进行**：x\n- **快捷入口**：y\n- **其他**：z\n\n## 里程碑总览\n\n| 名 | 状态 |\n| - | - |\n| M | DONE |\n",
		"docs/TREE.md":     "# 树", "README.md": "# R", "docs/CORE.md": "# C", "docs/ARCHITECTURE.md": "# A", "docs/IDEAS.md": "# I", "docs/adr/README.md": "# D",
		"docs/adr/0001-a.md": "# ADR-0001: a", "docs/runbook/r.md": "# R", "docs/tasks/t.md": "# T", "docs/archive/o.md": "# O", "docs/research/n.md": "# N\n[源](../../main.go)",
	}
	calm := map[string]string{"docs/PROGRESS.md": "## 驾驶舱速览\n- **等我介入**：暂无\n"}
	first := build(t, files)["index.html"]
	var headings strings.Builder
	for _, m := range symbolRe.FindAllStringSubmatch(first, -1) {
		headings.WriteString("## " + m[1] + "\n\n") // 以图标 id 作标题；siteProblems 核对 id 唯一
	}
	files["docs/specs/s.md"] = mermaidDoc + headings.String()

	used := map[string]bool{}
	for _, out := range []map[string]string{buildDir(t, t.TempDir(), files, Options{Dev: true}), build(t, calm)} {
		for name, page := range out {
			if !strings.HasSuffix(name, ".html") {
				continue
			}
			for _, m := range useRe.FindAllStringSubmatch(page, -1) {
				used[m[1]] = true
				if !strings.Contains(page, `<symbol id="`+m[1]+`"`) {
					t.Errorf("%s: 图标 %s 没有定义", name, m[1])
				}
			}
		}
	}
	for _, m := range symbolRe.FindAllStringSubmatch(first, -1) {
		if !used[m[1]] {
			t.Errorf("图标 %s 没有用到", m[1])
		}
	}
	if len(used) < 20 {
		t.Errorf("只用到 %d 个图标，断言可能已失效", len(used))
	}
}

// 拍板样稿的框架结构。
func TestFrameMatchesTheFrozenDesign(t *testing.T) {
	out := build(t, map[string]string{
		"docs/TREE.md": "# 树", "README.md": "# 示例", "docs/misc.md": "# 杂项", "docs/specs/a.md": "# A\n**状态**：[现行]\n\n## 节\n", "docs/adr/0001-a.md": "# ADR-0001: 甲",
		"docs/PROGRESS.md": "## 驾驶舱速览\n- **当前版本**：v1\n- **正在进行**：x\n- **快捷入口**：y\n- **其他**：z\n",
		"docs/IDEAS.md":    "# 收件箱\n**状态**：[现行]\n\n## 节\n",
	})
	home, spec := out["index.html"], out["docs/specs/a.html"]
	const (
		theme = `<button type="button" class="icon-btn" data-action="theme" aria-label="切换暗色" title="切换暗色"><svg class="i i-sun" viewBox="0 0 24 24" aria-hidden="true"><use href="#i-:sun"/></svg><svg class="i i-moon" viewBox="0 0 24 24" aria-hidden="true"><use href="#i-:moon"/></svg></button>`
		find  = `<button type="button" class="search-btn" data-drawer="search" aria-expanded="false" aria-haspopup="dialog" aria-keyshortcuts="/ Meta+K Control+K" aria-label="搜索" title="搜索（/、⌘K 或 Ctrl+K）">{search}<span>搜索</span><kbd>/</kbd></button>`
		side  = `<button type="button" class="icon-btn only-narrow" data-drawer="side" aria-expanded="false" aria-label="目录" title="目录">{menu}</button>`
		toc   = `<button type="button" class="icon-btn only-narrow" data-drawer="toc" aria-expanded="false" aria-label="大纲" title="大纲">{outline}</button>`
	)
	wants(t, "首页", home, "</nav>\n"+side+find+theme+"\n</div></header>", `<header class="lead"><span class="tile">{home}</span>`,
		`<a class="brand" href="index.html" title="示例"><svg class="brand-mark" viewBox="0 0 26 26" aria-hidden="true">`,
		`title="首页" aria-current="page">{home}<span`, `docs/PROGRESS.md">{activity}<span class="side-text">完整进度`, `docs/TREE.md">{grid}<span class="side-text">全仓索引`, `README.md">{specs}<span class="side-text">项目简介`,
		`docs/misc.md"><span class="side-dot" data-tone="none"></span><span class="side-text">杂项`,
		`<h2 class="glance-head" title="当前版本"><span class="tile" data-tone="none">{tag}</span>当前版本</h2>`, `<span class="tile" data-tone="progress">{activity}</span>正在进行</h2>`,
		`title="快捷入口">{link}快捷入口</h2>`, `<span class="tile" data-tone="none">{link}</span>其他</h2>`, `<div class="panel-head">{tasks}<h2>活跃任务</h2>`)
	wants(t, "规格", spec, "</nav>\n"+side+toc+find+theme, `<a class="brand" href="../../index.html" title="示例">`, `docs/specs/a.md" aria-current="page"><span class="side-dot" data-tone="done"></span>`)
	wants(t, "想法", out["docs/IDEAS.html"], `docs/IDEAS.md" aria-current="page">{ideas}<span class="side-text">想法收件箱`, `<span class="tile">{ideas}</span>`, `<div class="sheet-bar"><button`)
	const rowGo = `</span><svg class="i row-go" viewBox="0 0 24 24" aria-hidden="true"><use href="#i-:arrow"/></svg></a>`
	wants(t, "决策总览", out["adr.html"], `<span class="row-date">`+rowGo)
	wants(t, "规格总览", out["specs.html"], `现行</span>`+rowGo)
	lacks(t, "首页", home, `data-drawer="toc"`)
	for name, page := range out {
		if strings.HasSuffix(name, ".html") {
			lacks(t, name, page, "样稿")
			wants(t, name, page, `<div class="search card" role="dialog" aria-modal="true" aria-label="搜索">`, `_ci/search-index.js" async></script>`)
		}
	}
	wants(t, "空表", build(t, map[string]string{"docs/adr/README.md": "# 索引"})["adr.html"], `<p class="board-empty">暂无架构决策</p>`)
}

// 守卫自身要能发现问题，否则整站检查形同虚设。
func TestSiteGuardCatchesViolations(t *testing.T) {
	good := build(t, map[string]string{"docs/a.md": mermaidDoc})
	page := func(insert string) map[string]string {
		out := maps.Clone(good)
		out["docs/a.html"] = strings.Replace(out["docs/a.html"], "</main>", insert+"</main>", 1)
		return out
	}
	asset := func(name, body string) map[string]string {
		out := maps.Clone(good)
		out[name] += body
		return out
	}
	for want, out := range map[string]map[string]string{
		"只允许引用框架脚本 <script>":         page(`<script>alert(1)</script>`),
		"只允许引用框架脚本 <script src=\"h":  page(`<script src="https://cdn.example/x.js"></script>`),
		"只允许引用框架脚本 <script src=\"..": page(`<script src="../_ci/app.js">alert(1)</script>`),
		"只允许引用框架脚本 <script src='h":   page(`<script src='https://cdn.example/x.js'></script>`),
		"只允许引用框架脚本 <script src=h":    page(`<script src=https://cdn.example/x.js></script>`),
		"只允许引用框架脚本 <SCRIPT>":         page(`<SCRIPT>alert(1)</SCRIPT>`),
		"只允许引用框架脚本 <script SRC":      page(`<script SRC = "https://cdn.example/x.js"></script>`),
		"外部地址用法不当 <IMG":              page(`<IMG SRC = 'https://cdn.example/x.png'>`),
		"外部地址用法不当 <img\nsrc":         page("<img\nsrc\n=\nhttps://cdn.example/x.png>"),
		"不应出现属性 <p ON":               page(`<p ONCLICK=x></p>`),
		"不应出现 <IFRAME":               page(`<IFRAME src='a.html'></IFRAME>`),
		"样式或类名不当 <p STYLE":           page(`<p STYLE='background:URL(x.png)'></p>`),
		"属性写法无法解析 <p a=\"1\"b":       page(`<p a="1"b="2"></p>`),
		"属性写法无法解析 <p a=":             page(`<p a= ></p>`),
		"属性重复 <a href=\"a":           page(`<a href="a.html" HREF="https://cdn.example/">x</a>`),
		"无法解析的标签 \"<img src='a.html": page(`<img src='a.html`),
		"无法解析的标签 \"<!--":             page(`<!-- x -->`),
		"只允许引用框架样式":                  page(`<link rel="stylesheet" href="//cdn.example/x.css">`),
		"外部地址用法不当 <img":              page(`<img src="https://cdn.example/x.png">`),
		"外部地址用法不当 <a":                page(`<a href="https://example.com">x</a>`),
		"必须用相对地址":                    page(`<a href="/index.html">x</a>`),
		"不应出现资源属性":                   page(`<img src="a.html" srcset="https://cdn.example/x.png 2x">`),
		"不应出现 <iframe":               page(`<iframe src="a.html"></iframe>`),
		"不应出现 <style>":               page(`<style>a{}</style>`),
		"样式或类名不当 <p style":           page(`<p style="background:url(https://cdn.example/x.png)"></p>`),
		"样式或类名不当 <nav class=\"proto": page(`<nav class="proto"></nav>`),
		"不应出现属性 <a href=\"#\" data":  page(`<a href="#" data-proto-missing="x">x</a>`),
		"不应出现属性 <p on":               page(`<p onclick="x"></p>`),
		"断链":                         page(`<a href="none.html">x</a>`),
		"锚点不存在":                      page(`<a href="#none">x</a>`),
		"id \"x\" 重复":                page(`<p id="x"></p><p id="x"></p>`),
		"检索索引格式不当":                   asset(indexPath, "alert(1)"),
		"互相嵌套":                       page(`<a href="a.html"><button></button></a>`),
		"不配对":                        page(`<p></b>`),
		"样式不得加载其他资源 \"url(\"":        asset("_ci/style.css", `a{background:url(x.png)}`),
		"样式不得加载其他资源 \"@import\"":     asset("_ci/style.css", `@import "x.css";`),
	} {
		if got := siteProblems(out, []string{"docs/a.md"}); !slices.ContainsFunc(got, func(p string) bool { return strings.Contains(p, want) }) {
			t.Errorf("应报告「%s」，实际 %q", want, got)
		}
	}
}
