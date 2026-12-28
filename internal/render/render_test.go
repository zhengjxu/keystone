package render

import (
	"encoding/json"
	"fmt"
	"html"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"context-infra/internal/model"
)

// build 在临时仓库中写入文件并渲染整站。
func build(t *testing.T, files map[string]string) map[string]string {
	t.Helper()
	return buildDir(t, t.TempDir(), files, Options{})
}

func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func renderDir(t *testing.T, dir string, opts Options) (map[string]string, error) {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	site, err := model.Scan(root, "demo")
	if err != nil {
		t.Fatal(err)
	}
	pages, err := Render(site, root, opts)
	out := map[string]string{}
	for name, body := range pages {
		out[name] = string(body)
	}
	return out, err
}

func buildDir(t *testing.T, dir string, files map[string]string, opts Options) map[string]string {
	t.Helper()
	write(t, dir, files)
	out, err := renderDir(t, dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range siteProblems(out, scanned(t, dir)) { // 每次渲染都要满足的不变量
		t.Error(p)
	}
	return out
}

// scanned 返回扫描到的文档路径，次序即索引应有的次序。
func scanned(t *testing.T, dir string) (docs []string) {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	site, err := model.Scan(root, "demo")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range site.Docs {
		docs = append(docs, d.Path)
	}
	return docs
}

var (
	tagRe    = regexp.MustCompile(`<(/?)([a-zA-Z][a-zA-Z0-9]*)((?:[^<>"']|"[^"]*"|'[^']*')*)>`)
	attrRe   = regexp.MustCompile("^\\s+([^\\s\"'<>/=]+)(?:\\s*=\\s*(\"[^\"]*\"|'[^']*'|[^\\s\"'<>=`]+))?")
	strayRe  = regexp.MustCompile(`<.{0,20}`)
	voidTags = []string{"meta", "link", "br", "hr", "img", "input"}
	loadRe   = regexp.MustCompile(`(?i)url\(|@import|https?:|//[a-z0-9]`) // 样式里会触发加载的写法
)

// siteProblems 检查整站：标签配对、无嵌套链接、无站外资源与内联脚本、无样稿残留、id 不重复、资源与链接及锚点（含检索索引里的）0 断链，
// 且索引与扫描到的 docs 逐篇对应。
func siteProblems(out map[string]string, docs []string) (problems []string) {
	report := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	ids := map[string][]string{}
	type ref struct{ page, to, anchor string }
	var refs []ref
	for name, body := range out {
		if path.Ext(name) == ".css" && loadRe.MatchString(body) {
			report("%s: 样式不得加载其他资源 %q", name, loadRe.FindString(body))
		}
		if path.Ext(name) != ".html" {
			continue
		}
		if stray := strayRe.FindString(strings.TrimPrefix(tagRe.ReplaceAllString(body, ""), "<!DOCTYPE html>")); stray != "" { // 正文里的 < 都应已转义
			report("%s: 无法解析的标签 %q", name, stray)
		}
		var stack []string
		for _, m := range tagRe.FindAllStringSubmatchIndex(body, -1) {
			whole, tag, rest := body[m[0]:m[1]], strings.ToLower(body[m[4]:m[5]]), body[m[6]:m[7]]
			if m[2] != m[3] {
				if len(stack) == 0 || stack[len(stack)-1] != tag {
					report("%s: </%s> 不配对，未闭合的有 %v", name, tag, stack)
					return
				}
				stack = stack[:len(stack)-1]
				continue
			}
			if (tag == "a" || tag == "button") && (slices.Contains(stack, "a") || slices.Contains(stack, "button")) {
				report("%s: 链接或按钮互相嵌套: %s", name, whole)
			}
			if !slices.Contains(voidTags, tag) && !strings.HasSuffix(rest, "/") {
				stack = append(stack, tag)
			}
			attrs := map[string]string{}
			for a := attrRe.FindStringSubmatch(rest); a != nil; a = attrRe.FindStringSubmatch(rest) {
				rest = rest[len(a[0]):]
				key := strings.ToLower(a[1])
				if _, ok := attrs[key]; ok {
					report("%s: 属性重复 %s", name, whole)
				}
				value := a[2]
				if strings.HasPrefix(value, `"`) || strings.HasPrefix(value, "'") {
					value = value[1 : len(value)-1]
				}
				attrs[key] = html.UnescapeString(value)
				switch key {
				case "srcset", "poster", "data", "action", "formaction", "ping", "background", "xlink:href":
					report("%s: 不应出现资源属性 %s", name, whole)
				}
				if strings.HasPrefix(key, "on") || strings.HasPrefix(key, "data-proto") {
					report("%s: 不应出现属性 %s", name, whole)
				}
			}
			if rest = strings.TrimSpace(rest); rest != "" && rest != "/" {
				report("%s: 属性写法无法解析 %s", name, whole)
			}
			if loadRe.MatchString(attrs["style"]) || slices.Contains(strings.Fields(attrs["class"]), "proto") {
				report("%s: 样式或类名不当 %s", name, whole)
			}
			switch tag {
			case "script":
				if !regexp.MustCompile(`^(\.\./)*_ci/(app|mermaid\.min|search-index)\.js$`).MatchString(attrs["src"]) || !strings.HasPrefix(body[m[1]:], "</script>") {
					report("%s: 只允许引用框架脚本 %s", name, whole)
				}
			case "link":
				if attrs["rel"] != "stylesheet" || !regexp.MustCompile(`^(\.\./)*_ci/style\.css$`).MatchString(attrs["href"]) {
					report("%s: 只允许引用框架样式 %s", name, whole)
				}
			case "iframe", "object", "embed", "video", "audio", "source", "base", "form", "style":
				report("%s: 不应出现 %s", name, whole)
			}
			if id, ok := attrs["id"]; ok {
				if slices.Contains(ids[name], id) {
					report("%s: id %q 重复", name, id)
				}
				ids[name] = append(ids[name], id)
			}
			to := attrs["href"] + attrs["src"]
			if to == "" {
				continue
			}
			u, err := url.Parse(to)
			if err != nil {
				report("%s: 地址无法解析 %q", name, to)
				continue
			}
			if u.Scheme != "" {
				if tag != "a" || attrs["target"] != "_blank" || !slices.Contains([]string{"http", "https", "mailto"}, strings.ToLower(u.Scheme)) {
					report("%s: 外部地址用法不当 %s", name, whole)
				}
				continue
			}
			if strings.HasPrefix(to, "/") {
				report("%s: 必须用相对地址 %q", name, to)
			}
			target := name
			if u.Path != "" {
				target = path.Join(path.Dir(name), u.Path)
			}
			refs = append(refs, ref{name, target, u.Fragment})
		}
		if len(stack) > 0 {
			report("%s: 未闭合 %v", name, stack)
		}
	}
	entries, err := readIndex(out[indexPath])
	if err != nil {
		report("%s: %v", indexPath, err)
	}
	var listed []string
	for _, d := range entries {
		listed = append(listed, d.Path)
		page := strings.TrimSuffix(d.Path, ".md") + ".html"
		if back, err := url.Parse(d.Page); err != nil || back.Path != page || (&url.URL{Path: page}).String() != d.Page {
			report("%s: 地址 %q 不是 %s 的规范编码", indexPath, d.Page, page)
		}
		if len(d.Parts) == 0 || d.Parts[0].Heading != "" || d.Parts[0].Anchor != "" {
			report("%s: %s 缺少首段", indexPath, d.Path)
		}
		for i, p := range d.Parts {
			if i > 0 && (p.Heading == "" || p.Anchor == "") {
				report("%s: %s 第 %d 段缺少标题或锚点", indexPath, d.Path, i)
			}
			refs = append(refs, ref{indexPath, page, p.Anchor})
		}
	}
	if !slices.Equal(listed, docs) {
		report("%s: 收录的文档与扫描到的不一致\n有 %q\n应为 %q", indexPath, listed, docs)
	}
	for _, r := range refs {
		if _, ok := out[r.to]; !ok {
			report("%s: 断链 → %s", r.page, r.to)
		} else if r.anchor != "" && !slices.Contains(ids[r.to], r.anchor) {
			report("%s: 锚点不存在 → %s#%s", r.page, r.to, r.anchor)
		}
	}
	return problems
}

// readIndex 解析索引脚本：只能是一句赋值，且不含能提前结束脚本的字符。
func readIndex(script string) (docs []indexed, err error) {
	data, ok := strings.CutPrefix(script, "window.ciIndex = ")
	if !ok || !strings.HasPrefix(data, "[") || !strings.HasSuffix(data, ";\n") || strings.ContainsAny(data, "<>&\u2028\u2029") {
		return nil, fmt.Errorf("检索索引格式不当")
	}
	return docs, json.Unmarshal([]byte(strings.TrimSuffix(data, ";\n")), &docs)
}

var proseRe = regexp.MustCompile(`(?s)<article class="prose">\n(.*?)</article>`)

// prose 渲染单篇正文。
func prose(t *testing.T, md string) string {
	t.Helper()
	return proseRe.FindStringSubmatch(build(t, map[string]string{"docs/a.md": md})["docs/a.html"])[1]
}

// dom 把断言里的 {copy} 展开成对应的图标。
func dom(s string) string {
	return regexp.MustCompile(`\{([a-z]+)\}`).ReplaceAllString(s, `<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><use href="#i-:$1"/></svg>`)
}

func wants(t *testing.T, name, body string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if p = dom(p); !strings.Contains(body, p) {
			t.Errorf("%s 缺少 %s", name, p)
		}
	}
	if t.Failed() {
		t.Logf("%s:\n%s", name, body)
	}
}

func lacks(t *testing.T, name, body string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if strings.Contains(body, p) {
			t.Errorf("%s 不应出现 %s", name, p)
		}
	}
}

func TestAnchorsFollowGitHubRules(t *testing.T) {
	var md, want []string
	for _, c := range [][2]string{
		{"## 1. 里程碑总览（始终保留）", "1-里程碑总览始终保留"},
		{"## Hello, World! `foo_Bar` **x**", "hello-world-foo_bar-x"},
		{"## 重名", "重名"}, {"### 重名", "重名-1"}, {"## 重名", "重名-2"},
		{"## 重名-1", "重名-1-1"}, // 与自动编号相撞时继续避让
		{"## a  b — c", "a--b--c"},
		{"## 完成 ✅", "完成-"},
		{"## [链接](https://e.com) &amp; \\*星\\*", "链接--星"},
		{"## v0.3.7／ＡＢ①", "v037ａｂ"},
	} {
		md, want = append(md, c[0]), append(want, c[1])
	}
	body := prose(t, strings.Join(append(md, "## ✅"), "\n\n"))
	var got []string
	for _, m := range regexp.MustCompile(`<h\d id="([^"]*)"`).FindAllStringSubmatch(body, -1) {
		got = append(got, m[1])
	}
	if !slices.Equal(got, want) {
		t.Errorf("锚点\n got %q\nwant %q", got, want)
	}
	wants(t, "正文", body, `<h2>✅</h2>`, `<a class="anchor" href="#%E9%87%8D%E5%90%8D-2" aria-label="本节链接">#</a></h2>`)
	wants(t, "一级标题", prose(t, "# 甲"), `<h1 id="甲">甲</h1>`)
}

func TestOutlineHoldsH2AndH3Only(t *testing.T) {
	page := build(t, map[string]string{"docs/a.md": "# 一\n## 二 `x`\n### 三\n#### 四\n```\n## 假\n```\n"})["docs/a.html"]
	wants(t, "大纲", page, `<div class="shell" data-toc>`,
		`<a href="#%E4%BA%8C-x" data-level="2">二 x</a>`+"\n"+`<a href="#%E4%B8%89" data-level="3">三</a>`+"\n</nav>")
	lacks(t, "大纲", page, `data-level="1"`, `data-level="4"`)
	lacks(t, "无标题页", build(t, map[string]string{"docs/a.md": "正文"})["docs/a.html"], "data-toc", `class="toc"`)
}

func TestBoldNextToChinesePunctuation(t *testing.T) {
	for md, want := range map[string]string{
		"只回答**“做不做”**——一行":      "只回答<strong>“做不做”</strong>——一行",
		"为**「护栏」**，不构成":         "为<strong>「护栏」</strong>，不构成",
		"**已有会话（existing）**与 X": "<strong>已有会话（existing）</strong>与 X",
		"**“A”**：**“B”**后":      "<strong>“A”</strong>：<strong>“B”</strong>后",
		"见**`x`**后":             "见<strong><code>x</code></strong>后",
		"是*“斜体”*字":              "是<em>“斜体”</em>字",
		"***“都要”***字":           "<em><strong>“都要”</strong></em>字",
		"**普通** 与 **bold**.":    "<strong>普通</strong> 与 <strong>bold</strong>.",
		// 以下与 CommonMark 保持一致
		"a**\"b\"**c":   "a**&quot;b&quot;**c",
		"空格** 不加粗 **字":  "空格** 不加粗 **字",
		"2 * 3 * 4":     "2 * 3 * 4",
		"snake_“a”_b":   "snake_“a”_b",
		`\*\*“转义”\*\*字`: "**“转义”**字",
	} {
		if got := prose(t, md); got != "<p>"+want+"</p>\n" {
			t.Errorf("%q\n got %s\nwant %s", md, got, want)
		}
	}
}

func TestBoldFixNeverTouchesCode(t *testing.T) {
	body := prose(t, "行内 `**“原样”**后` 与\n\n```md\n**“围栏”**后 <br> <b>\n```\n\n    **“缩进”**后\n\n~~~\n```\n**“内层”**后\n~~~\n")
	wants(t, "代码", body, "<code>**“原样”**后</code>", "<pre><code>**“围栏”**后 &lt;br&gt; &lt;b&gt;\n</code></pre>",
		"<pre><code>**“缩进”**后\n</code></pre>", "<pre><code>```\n**“内层”**后\n</code></pre>")
	lacks(t, "代码", body, "<strong>")
}

func TestRawHTMLIsVisibleTextExceptBreaks(t *testing.T) {
	body := prose(t, "一<br>二<br/>三<BR />四<br class=x>\n\n组件 <App> 与 </App>\n\n<div onclick=\"x()\">\n<script>alert(1)</script>\n</div>\n\n<!-- 注释 -->\n\n"+
		"| a |\n| - |\n| x<br>y<img src=x onerror=alert(1)> |\n\n&lt;script&gt; <https://e.com/?a=1&b=2>")
	wants(t, "正文", body, "一<br>二<br>三<br>四&lt;br class=x&gt;", "组件 &lt;App&gt; 与 &lt;/App&gt;", "&lt;div onclick=&quot;x()&quot;&gt;",
		"&lt;script&gt;alert(1)&lt;/script&gt;", "x<br>y&lt;img src=x onerror=alert(1)&gt;", "<p>&lt;script&gt; <a",
		`href="https://e.com/?a=1&amp;b=2"`)
	lacks(t, "正文", body, "<script", "<App", "<div onclick", "<!--", "&lt;!--", "注释", "<img")
}

func TestHTMLCommentsAreSilentlyOmitted(t *testing.T) {
	out := build(t, map[string]string{
		"README.md": "<!-- 顶部说明 -->\n# 项目标题 <!-- 标题注 -->\n\n<!-- 一 --> <!-- 二 -->\n<!-->\n<!--->\n<!---->\n\n" +
			"<!-- 前注 --> 同行可见\n\n甲 <!-- 跨行\n隐藏 --> 乙\n\n" +
			"<!-- 多行块\n| 假表 | 状态 |\n| - | - |\n| 假行 | DONE |\n-->\n\n" +
			"| 名 | 状 |\n| - | - |\n| 实表 | DONE <!-- 格注 --> |\n<!-- 紧贴表尾 -->\n\n" +
			"行内 `<!-- 行内码 -->` 与 \\<!-- 转义注 --> 与 未闭 <!-- 保留未闭\n\n```html\n<!-- 围栏码 -->\n```\n\n    <!-- 缩进码 -->\n",
	})
	page := out["README.html"]
	article := strings.SplitN(strings.SplitN(page, `<article class="prose">`, 2)[1], "</article>", 2)[0]
	wants(t, "正文", article,
		`<h1 id="项目标题">项目标题`,
		"同行可见", "甲 ", " 乙",
		`<span class="pill" data-tone="done">DONE</span>`,
		"<code>&lt;!-- 行内码 --&gt;</code>",
		"&lt;!-- 转义注 --&gt;",
		"未闭 &lt;!-- 保留未闭",
		"<pre><code>&lt;!-- 围栏码 --&gt;\n</code></pre>",
		"<pre><code>&lt;!-- 缩进码 --&gt;\n</code></pre>",
	)
	lacks(t, "正文", article, "<p></p>", "<!--", "顶部说明", "标题注", "前注", "跨行", "隐藏", "多行块", "假表", "格注", "紧贴表尾")
	wants(t, "原文视图", page, "&lt;!-- 顶部说明 --&gt;")
	wants(t, "检索索引", out[indexPath], "项目标题", "同行可见", "实表", "保留未闭")
	lacks(t, "检索索引", out[indexPath], "顶部说明", "标题注", "前注", "跨行", "隐藏", "多行块", "假表", "格注", "紧贴表尾")
}

func TestUntrustedTextCannotBreakOutOfAttributesOrPage(t *testing.T) {
	evil := `"><script>alert(1)</script>`
	out := build(t, map[string]string{
		"README.md":              "# 项目" + evil,
		"docs/a.md":              "# 标题" + evil + "\n**状态**：[现" + evil + "]\n\n[x](b.md '\"><script>') ![\"><script>](https://e.com/x.png) [y](<z\"><script>.go>)\n\n```\"><script>\nx\n```\n",
		"docs/b.md":              "</pre></article><script>alert(1)</script>",
		"docs/<b>\"x\"&'y'.md":   "# 怪名",
		"docs/TREE.md":           "| 路径 | 摘要 |\n| - | - |\n| `docs/specs/s.md` | " + evil + " |",
		"docs/specs/s.md":        "# S",
		"docs/PROGRESS.md":       "## 驾驶舱速览（" + evil + "）\n- **" + evil + "**：" + evil + "\n## 里程碑总览\n| 名 | 状 |\n| - | - |\n| " + evil + " | " + evil + " |",
		"docs/adr/0001-<i>x.md":  "# ADR-0001",
		"docs/tasks/a b&c#d%.md": "# 任务",
	})
	for name, body := range out {
		lacks(t, name, body, "<script>", "<i>", "</pre></article><")
	}
}

func TestLinksAreSortedIntoSixKinds(t *testing.T) {
	dir := t.TempDir()
	secret := filepath.Join(t.TempDir(), "secret.png")
	if err := os.WriteFile(secret, []byte("机密"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "docs/ui"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(dir, "docs/ui/leak.png")); err != nil {
		t.Fatal(err)
	}
	const start = "docs/specs/start.md"
	cases := []struct{ md, want string }{
		// 1. 仓内文档
		{"[t](../b.md)", `<a href="../../docs/b.html">t</a>`},
		{"[t](../b.md#二节)", `<a href="../../docs/b.html#%E4%BA%8C%E8%8A%82">t</a>`},
		{"[t](../b.md#%E4%BA%8C%E8%8A%82)", `<a href="../../docs/b.html#%E4%BA%8C%E8%8A%82">t</a>`},
		{"[t](/README.md)", `<a href="../../README.html">t</a>`},
		{"[t](<../中文 名.md> \"提示\")", `<a href="../../docs/%E4%B8%AD%E6%96%87%20%E5%90%8D.html" title="提示">t</a>`},
		{"[t](../%E4%B8%AD%E6%96%87%20%E5%90%8D.md?plain=1)", `<a href="../../docs/%E4%B8%AD%E6%96%87%20%E5%90%8D.html">t</a>`},
		{"[t](#起点)", `<a href="#%E8%B5%B7%E7%82%B9">t</a>`},
		{"[t][r]\n\n[r]: ../b.md", `<a href="../../docs/b.html">t</a>`},
		// 2. 本地图片
		{"![图](../ui/a.png)", `<img src="../../docs/ui/a.png" alt="图" loading="lazy">`},
		{"[看图](../../logo.SVG)", `<a href="../../logo.SVG">看图</a>`},
		{"[![图](../ui/a.png)](../b.md)", `<a href="../../docs/b.html"><img src="../../docs/ui/a.png" alt="图" loading="lazy"></a>`},
		// 3、4. 原型、源码、目录与缺失文件
		{"[`原型`](../ui/p.html)", chip("docs/ui/p.html", "原型")},
		{"[t](../../src/main.go#L3)", chip("src/main.go", "t")},
		{"[t](../ui/)", chip("docs/ui", "t")},
		{"[t](../没有.md)", chip("docs/没有.md", "t")},
		{"[t](../b.md/x)", chip("docs/b.md/x", "t")},
		{"![图](../ui/没有.png)", chip("docs/ui/没有.png", "图")},
		// 5. 外部
		{"[t](https://e.com/a?b=1&c=2#d)", `<a href="https://e.com/a?b=1&amp;c=2#d" target="_blank" rel="noreferrer">t</a>`},
		{"[t](mailto:a@e.com)", `<a href="mailto:a@e.com" target="_blank" rel="noreferrer">t</a>`},
		{"见 https://e.com/x。", `见 <a href="https://e.com/x" target="_blank" rel="noreferrer">https://e.com/x</a>。`},
		{"<a@e.com>", `<a href="mailto:a@e.com" target="_blank" rel="noreferrer">a@e.com</a>`},
		{"![外图](https://e.com/x.png)", `<a href="https://e.com/x.png" target="_blank" rel="noreferrer">外图</a>`},
		{"![](https://e.com/x.png)", `<a href="https://e.com/x.png" target="_blank" rel="noreferrer">https://e.com/x.png</a>`},
		{"[![徽标](https://e.com/x.png)](https://e.com)", `<a href="https://e.com" target="_blank" rel="noreferrer">徽标</a>`},
		// 6. 越界与危险协议
		{"[t](../../../x.md)", denied("t")},
		{"[t](../%2e%2e/../x.md)", denied("t")},
		{"[t](/etc/passwd)", denied("t")},
		{"![漏](../ui/leak.png)", denied("漏")},
		{"[t](javascript:alert(1))", denied("t")},
		{"[t](JaVaScRiPt&#58;alert(1))", denied("t")},
		{"[t](data:text/html,x)", denied("t")},
		{"[t](file:///etc/passwd)", denied("t")},
	}
	files := map[string]string{
		"README.md": "# R", "docs/b.md": "# B\n## 二节", "docs/中文 名.md": "# N", "docs/ui/p.html": `<script src="https://cdn.e.com/x.js"></script>`,
		"docs/ui/a.png": pngData, "docs/ui/unused.png": pngData, "logo.SVG": "<svg/>", "src/main.go": "package main",
	}
	var md strings.Builder
	md.WriteString("# 起点\n\n")
	for _, c := range cases {
		md.WriteString(c.md + "\n\n")
	}
	files[start] = md.String()
	out := buildDir(t, dir, files, Options{})
	body := proseRe.FindStringSubmatch(out["docs/specs/start.html"])[1]
	got := regexp.MustCompile(`<p>(.*?)</p>`).FindAllStringSubmatch(body, -1) // 每个用例恰好一段
	if len(got) != len(cases) {
		t.Fatalf("应有 %d 段，实为 %d 段", len(cases), len(got))
	}
	for i, c := range cases {
		if want := dom(c.want); got[i][1] != want {
			t.Errorf("%s\n got %s\nwant %s", c.md, got[i][1], want)
		}
	}
	var assets []string
	for name, data := range out {
		if path.Ext(name) != ".html" && !strings.HasPrefix(name, "_ci/") {
			assets = append(assets, name)
		}
		lacks(t, name, data, "机密", "cdn.e.com")
	}
	slices.Sort(assets)
	if !slices.Equal(assets, []string{"docs/ui/a.png", "logo.SVG"}) || out["docs/ui/a.png"] != pngData {
		t.Errorf("只应携带被引用的图片: %v", assets)
	}
	if _, ok := out["docs/ui/p.html"]; ok {
		t.Error(".html 原型不得进入产物")
	}
}

const pngData = "\x89PNG\r\n\x1a\n内容"

func chip(p, text string) string {
	return `<button type="button" class="path-chip" data-copy="` + p + `" title="` + p + `（点击复制路径）">` + text + `{copy}</button>`
}

func denied(text string) string {
	return `<span class="path-denied" title="链接指向仓库之外或协议不受支持，已停用">` + text + `</span>`
}

func TestTableBadgesMatchWholeCells(t *testing.T) {
	long := strings.Repeat("长", 23)
	body := prose(t, "| 名 | 状态 | 说明 |\n| :-- | :-: | --- |\n"+
		"| a | **`DONE`** ✅ | "+long+" |\n| b | Superseded by ADR-0009 | 短 |\n| c | Accepted（部分 <演进>） | DONE 之后 |\n"+
		"| "+strings.Repeat("字", 22)+" | `go/parked` | x \\| y |\n| d | [DONE](https://e.com) |\n\nDONE\n\n- `DONE`\n")
	wants(t, "表格", body, `<div class="table" role="region" aria-label="表格" tabindex="0"><table>`, `<th scope="col">状态</th>`,
		`<td data-col="short"><span class="pill" data-tone="done">DONE</span></td>`,
		`<span class="pill" data-tone="over">Superseded</span> <span class="pill-note">by ADR-0009</span></td>`,
		`<span class="pill" data-tone="done">Accepted</span> <span class="pill-note">（部分 &lt;演进&gt;）</span></td>`,
		`<td data-col="long">`+long+`</td>`, `<td data-col="long">DONE 之后</td>`, `<td data-col="short">`+strings.Repeat("字", 22)+`</td>`,
		`<code>go/parked</code>`, `x | y`, `rel="noreferrer">DONE</a></td>`, "<p>DONE</p>", "<li><code>DONE</code></li>")
	if n := strings.Count(body, `class="pill"`); n != 3 {
		t.Errorf("徽章应为 3 个，实为 %d", n)
	}
}

func TestCodeMermaidAndGFM(t *testing.T) {
	body := prose(t, "```go title=x\nif a < b {}\n```\n\n```\n无语言\n```\n\n```mermaid\n\ngraph LR; A-->B\n```\n\n- [x] 完成\n- [ ] 未完\n\n~~删~~\n")
	wants(t, "正文", body, `<figure class="code"><figcaption><span class="lang">go</span><button type="button" class="btn" data-action="copy-code">{copy}<span>复制代码</span></button></figcaption><pre><code>if a &lt; b {}`,
		`<span class="lang">纯文本</span>`, `<figure class="diagram"><figcaption><span class="lang">图表</span><button type="button" class="btn" data-action="diagram-size">{size}<span>原始大小</span></button><button type="button" class="btn" data-action="diagram-src">{code}<span>查看源码</span></button></figcaption><p class="diagram-error" hidden></p><div class="diagram-view"></div>`, "<pre class=\"diagram-src\" hidden>\n\ngraph LR; A--&gt;B\n</pre></figure>",
		`<input checked="" disabled="" type="checkbox"> 完成`, `<input disabled="" type="checkbox"> 未完`, "<del>删</del>")
}

func TestDocumentPage(t *testing.T) {
	raw := "---\ntitle: 前言\n---\n\n# H\n</pre>&amp;\n"
	out := build(t, map[string]string{
		"docs/specs/s.md":   "# S\n> **文档状态**：`[现行基线 · v1]`",
		"docs/archive/a.md": raw,
	})
	wants(t, "规格", out["docs/specs/s.html"], `<div class="sheet-bar"><span class="pill" data-tone="done">现行基线</span><button type="button" class="path-copy" data-copy="docs/specs/s.md" title="复制路径">docs/specs/s.md{copy}</button><div class="sheet-tools"><div class="seg" role="group" aria-label="查看方式"><button type="button" data-action="view" value="read" aria-pressed="true">阅读</button><button type="button" data-action="view" value="raw" aria-pressed="false">原文</button></div><button type="button" class="btn" data-action="copy-raw">{copy}<span>复制原文</span></button></div></div>`)
	lacks(t, "规格", out["docs/specs/s.html"], "cold-note")
	wants(t, "归档", out["docs/archive/a.html"], `<title>前言 · demo</title>`, `<p class="cold-note">{cold}归档文档，仅供回溯，内容可能已过时</p>`)
	source := regexp.MustCompile(`(?s)<pre class="raw"[^>]*hidden>\n(.*?)</pre>`).FindStringSubmatch(out["docs/archive/a.html"])[1]
	if html.UnescapeString(source) != raw {
		t.Errorf("页内原文与源文件不一致: %q", source)
	}
}

func TestTabsAndOverviews(t *testing.T) {
	out := build(t, map[string]string{
		"README.md": "# 示例 `x`", "AGENTS.md": "# A", "docs/CORE.md": "# C", "docs/misc.md": "# 杂项",
		"docs/IDEAS.md":            "# 想法\n\n| 状态 | 想法 |\n| - | - |\n| `killed` | a |\n| `inbox` | b |\n| `go` | c |\n| `inbox` | d |\n",
		"docs/tasks/t.md":          "# 任务甲\n**状态**：[活跃待验收]",
		"docs/archive/old-task.md": "# 旧任务", "docs/archive/v1-spec.md": "# 旧规格",
		"docs/adr/0001-a.md": "# ADR-0001: 甲\n- **状态**：Superseded by ADR-0002\n- **日期**：2026-01-01", "docs/adr/0002-b.md": "# ADR-0002 乙", "docs/adr/README.md": "# 索引",
		"docs/TREE.md": "- 当前现行最新版本：`v1.2`\n\n| 路径 | 状态 | 摘要 |\n| - | - | - |\n| `docs/tasks/t.md` | x | 摘要<甲> |",
	})
	want := []string{"AGENTS.html", "README.html", "adr.html", "cold.html", "core.html", "docs/CORE.html", "docs/IDEAS.html", "docs/TREE.html",
		"docs/adr/0001-a.html", "docs/adr/0002-b.html", "docs/adr/README.html", "docs/archive/old-task.html", "docs/archive/v1-spec.html",
		"docs/misc.html", "docs/tasks/t.html", "index.html", "tasks.html"}
	var got []string
	for name := range out {
		if !strings.HasPrefix(name, "_ci/") {
			got = append(got, name)
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("路由\n got %v\nwant %v", got, want)
	}
	wants(t, "任务总览", out["tasks.html"],
		`<span class="brand-name">示例 x</span><span class="brand-version">v1.2</span>`,
		`<nav class="tabs" aria-label="栏目"><a class="tab" href="index.html">驾驶舱</a><a class="tab" href="core.html">宪章<span class="tab-count">2</span></a><a class="tab" href="docs/IDEAS.html">想法</a>`+
			`<a class="tab" href="tasks.html" aria-current="true">任务<span class="tab-count">1</span></a><a class="tab" href="adr.html">决策<span class="tab-count">2</span></a><a class="tab" href="cold.html">归档<span class="tab-count">3</span></a></nav>`,
		`<header class="lead"><span class="tile">{tasks}</span><div><h1>任务</h1><p>正在推进的任务单与验收进展</p>`,
		`共 <b>1</b> 篇</span><span class="pill" data-tone="attn">活跃待验收 <b>1</b></span>`,
		`<div class="board card" data-cols="doc">`,
		`<a class="row" href="docs/tasks/t.html"><span><span class="row-title">任务甲</span><span class="row-note">摘要&lt;甲&gt;</span><span class="row-path">docs/tasks/t.md</span></span>`,
		`<summary>{cold}已结项任务<span class="count">1</span>{chevron}</summary>`+"\n"+`<a class="row" href="docs/archive/old-task.html">`,
		`<a class="side-link" href="tasks.html" title="总览" aria-current="page">{grid}<span class="side-text">总览</span></a>`+"\n"+`<div class="side-sep"></div>`)
	lacks(t, "任务总览", out["tasks.html"], "v1-spec")
	adr := out["adr.html"]
	wants(t, "决策总览", adr, `data-cols="adr"`, `<span class="row-no">0002</span><span><span class="row-title">乙</span>`,
		`<span class="pill" data-tone="over">Superseded</span><span class="pill-note" title="by ADR-0002">by ADR-0002</span></span><span class="row-date">2026-01-01</span>`,
		`{adr}<span class="side-text">决策索引原文</span>`)
	if strings.Index(adr, ">0002<") > strings.Index(adr, ">0001<") {
		t.Error("决策应新的在前")
	}
	wants(t, "归档总览", out["cold.html"], `href="docs/adr/0001-a.html"`)
	wants(t, "想法", out["docs/IDEAS.html"], `<h1>想法</h1>`, `共 <b>4</b> 条</span><span class="pill" data-tone="wait">inbox <b>2</b></span><span class="pill" data-tone="done">go <b>1</b></span><span class="pill" data-tone="over">killed <b>1</b></span>`)
	wants(t, "杂项", out["docs/misc.html"], `aria-current="true">驾驶舱</a>`, `title="杂项`+"\n"+`docs/misc.md" aria-current="page">`)
}

func TestADRTabStaysWhenOnlyIndexExists(t *testing.T) {
	wants(t, "决策总览", build(t, map[string]string{"docs/adr/README.md": "# 索引"})["adr.html"], "暂无架构决策", "决策索引原文")
}

func TestHomeShowsOverviewMilestonesAndPanels(t *testing.T) {
	home := build(t, map[string]string{
		"docs/PROGRESS.md": "# 进度\n\n## 驾驶舱速览（10 秒看清）\n- **正在进行（AI）**：M1\n- **当前版本**：`v1`\n- **等我介入（待拍板）**：\n  1. 验收 [甲](tasks/a.md)\n  2. 看 [下节](#细节)\n     - 子项\n\n补充说明\n\n" +
			"## 2. 里程碑总览\n\n| 阶段 | 状态 | 摘要 |\n| - | - | - |\n| **M0** | `DONE` | [报告](archive/r.md) |\n| M1 | `IN_PROGRESS` | 进行 |\n| M2 | ? | 1. 未知 |\n\n## 细节\n",
		"docs/tasks/a.md": "# 甲", "docs/archive/r.md": "# R",
		"docs/adr/0001-a.md": "# ADR-0001: 一", "docs/adr/0002-a.md": "# ADR-0002: 二", "docs/adr/0003-a.md": "# ADR-0003: 三", "docs/adr/0004-a.md": "# ADR-0004: 四",
	})["index.html"]
	wants(t, "首页", home, `<h1>驾驶舱速览</h1><p>10 秒看清</p>`, `<a class="more lead-side" href="docs/PROGRESS.html">查看完整进度{arrow}</a>`,
		`data-kind="need" data-need="yes"><h2 class="glance-head" title="等我介入（待拍板）"><span class="tile" data-tone="attn">{hand}</span>等我介入<span class="count">2</span></h2>`,
		`<a href="docs/tasks/a.html">甲</a>`, `<a href="docs/PROGRESS.html#%E7%BB%86%E8%8A%82">下节</a>`, `<div class="glance-body">M1</div>`, "<p>补充说明</p>",
		`<div class="panel-head">{flag}<h2>里程碑</h2><span class="count">3</span><a class="more" href="docs/PROGRESS.html#2-%E9%87%8C%E7%A8%8B%E7%A2%91%E6%80%BB%E8%A7%88">完整表格{arrow}</a>`,
		`<details><summary><span class="pill" data-tone="done">已完成 <b>1</b></span>{chevron}</summary>`, `<span class="stage-name">M0</span><span class="stage-note"><a href="docs/archive/r.html">报告</a></span>`,
		`{specs}<h2>现行规格</h2><span class="count">0</span></div>`+"\n"+`<p class="panel-empty">暂无现行规格</p>`, `{adr}<h2>最近决策</h2><span class="count">4</span><a class="more" href="adr.html">全部{arrow}</a>`)
	lacks(t, "首页", home, "ADR-0001", "已归档")
	var last int
	for _, mark := range []string{`data-kind="need"`, `data-kind="version"`, `data-kind="now"`, `进行中 <b>1</b>`, `未标状态 <b>1</b>`, `已完成 <b>1</b>`, "活跃任务", "ADR-0004", "ADR-0003", "ADR-0002"} {
		at := strings.Index(home, mark)
		if at < last {
			t.Errorf("%s 次序不对", mark)
		}
		last = at
	}
}

func TestHomeCalmWhenNothingNeedsAction(t *testing.T) {
	home := build(t, map[string]string{"docs/PROGRESS.md": "## 驾驶舱速览\n- **等我介入**：暂无；下一步 x"})["index.html"]
	wants(t, "首页", home, `data-need="no"><h2 class="glance-head" title="等我介入"><span class="tile" data-tone="done">{check}</span>等我介入</h2>`)
	lacks(t, "首页", home, "里程碑")
}

func TestHomeFallsBack(t *testing.T) {
	whole := build(t, map[string]string{"docs/PROGRESS.md": "# 进度全文\n## 段\n[跳](#段)", "README.md": "# R"})["index.html"]
	wants(t, "整篇进度", whole, "进度全文", `<a href="#%E6%AE%B5">跳</a>`, "暂无活跃任务", "data-toc")

	readme := build(t, map[string]string{"README.md": "# 简介全文\n[甲](docs/specs/a.md)", "docs/specs/a.md": "# 甲", "docs/CORE.md": "# 宪"})["index.html"]
	wants(t, "README", readme, `<h1 id="简介全文">`, `<a href="docs/specs/a.html">甲</a>`, "<h2>宪章</h2>", "<h2>规格</h2>")
	lacks(t, "README", readme, "暂无", "查看完整进度")

	empty := build(t, nil)
	if names := slices.Sorted(maps.Keys(empty)); !slices.Equal(names, []string{"_ci/app.js", "_ci/search-index.js", "_ci/style.css", "index.html"}) {
		t.Errorf("空仓库应只有首页与框架资产: %v", names)
	}
	wants(t, "空仓库", empty["index.html"], "<title>驾驶舱 · demo</title>")
}
