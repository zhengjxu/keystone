package render

import (
	"encoding/json"
	"fmt"
	"maps"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// searchInNode 在 Node 中加载真实的索引与 app.js。检索写在 app.js 开头，其后的页面交互需要浏览器，在此会中止。
const searchInNode = `
const vm = require('vm'), [index, app, queries] = JSON.parse(require('fs').readFileSync(0, 'utf8'));
const page = vm.createContext({});
page.window = page;
vm.runInContext(index, page);
try { vm.runInContext(app, page); } catch (e) { if (!/document is not defined/.test(e.message)) throw e; }
const s = page.ciSearch, rows = s.load(page.ciIndex);
console.log(JSON.stringify(queries.map(q => {
  const r = s.find(rows, q);
  return {
    hits: r.hits.map(h => h.tier + ' ' + h.doc.path + (h.part.anchor ? '#' + h.part.anchor : '')), words: r.words, near: r.near,
    marked: r.hits.map(h => s.excerpt(h.part.text || '', r.words).map(x => x.hit ? '[' + x.text + ']' : x.text).join('')),
  };
})));`

type found struct {
	Hits   []string // “档位 路径#锚点”
	Words  []string
	Near   bool
	Marked []string // 各结果的摘录，命中处加方括号
}

// search 渲染 files，返回各次检索的结果。
func search(t *testing.T, files map[string]string, queries ...string) []found {
	t.Helper()
	out := build(t, files)
	var all []found
	node(t, searchInNode, &all, out[indexPath], out[assetDir+"app.js"], queries)
	return all
}

// node 在 Node.js 中运行 script，参数以 JSON 数组从标准输入给出，结果写入 result。
func node(t *testing.T, script string, result any, args ...any) {
	t.Helper()
	in, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("node", "-e", script)
	cmd.Stdin = strings.NewReader(string(in))
	body, err := cmd.Output()
	if err != nil {
		var detail []byte
		if e, ok := err.(*exec.ExitError); ok {
			detail = e.Stderr
		}
		t.Fatalf("检索测试需要 Node.js（只在测试时用，产物不依赖它）: %v\n%s", err, detail)
	}
	if err := json.Unmarshal(body, result); err != nil {
		t.Fatal(err)
	}
}

func TestSearchIndex(t *testing.T) {
	out := build(t, map[string]string{
		"docs/TREE.md": "# 树\n\n| 路径 | 状态 | 摘要 |\n| - | - | - |\n| `docs/specs/z.md` | 现行 | z |\n| `docs/adr/0001-a.md` | Superseded | a |\n",
		"docs/specs/z.md": "# 规格 `check`\n\n首段  `os.Root`\n第二行 &lt;b&gt; <b>\n\n#### 小节\n\n## 安装 & 运行\n\n- 甲\n- 乙\n\n```sh\ngo  test\n```\n\n### 安装 & 运行\n\n| 列 |\n| - |\n| v0.3.7 |\n\n" +
			"![图注](a.png) [链接](https://example.com) </script>\u2028\n\n## ！\n尾\n",
		"docs/adr/0001-a.md":   "# ADR-0001：甲\n**状态**：Superseded\n",
		"docs/research/a b.md": "无标题\n",
	})
	docs, err := readIndex(out[indexPath])
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	var order []string
	for _, d := range docs {
		order = append(order, d.Path)
		body, _ := json.Marshal(d)
		got[d.Path] = string(body)
	}
	if want := []string{"docs/specs/z.md", "docs/adr/0001-a.md", "docs/TREE.md", "docs/research/a b.md"}; !slices.Equal(order, want) {
		t.Errorf("收录次序 = %v，应为 %v", order, want)
	}
	for path, want := range map[string]string{
		"docs/specs/z.md": `{"page":"docs/specs/z.html","path":"docs/specs/z.md","title":"规格 check","tab":"规格","parts":[` +
			`{"text":"首段 os.Root 第二行 \u003cb\u003e \u003cb\u003e 小节"},` +
			`{"heading":"安装 \u0026 运行","anchor":"安装--运行","text":"甲 乙 go test"},` +
			`{"heading":"安装 \u0026 运行","anchor":"安装--运行-1","text":"列 v0.3.7 图注 链接 \u003c/script\u003e ！ 尾"}]}`,
		"docs/adr/0001-a.md":   `{"page":"docs/adr/0001-a.html","path":"docs/adr/0001-a.md","title":"ADR-0001：甲","tab":"决策","cold":true,"parts":[{"text":"状态：Superseded"}]}`,
		"docs/research/a b.md": `{"page":"docs/research/a%20b.html","path":"docs/research/a b.md","title":"a b","tab":"归档","cold":true,"parts":[{"text":"无标题"}]}`,
	} {
		if got[path] != want {
			t.Errorf("%s 的索引\n有 %s\n应为 %s", path, got[path], want)
		}
	}
}

// 守卫要能发现索引与文档对不上；文件名含特殊字符时不误报。
func TestIndexGuardCatchesViolations(t *testing.T) {
	good := build(t, map[string]string{"docs/a.md": "# 甲\n## 节\n", "docs/b#1 %41.md": "# 乙", "docs/c?.md": "# 丙"}) // build 已核对没有误报
	docs := []string{"docs/a.md", "docs/b#1 %41.md", "docs/c?.md"}
	for want, change := range map[string]func(all []indexed) []indexed{
		"收录的文档与扫描到的不一致":                    func([]indexed) []indexed { return []indexed{} },
		"有 [\"docs/a.md\" \"docs/c?.md\"]": func(all []indexed) []indexed { return slices.Delete(all, 1, 2) },
		"\"docs/a.md\" \"docs/a.md\"":      func(all []indexed) []indexed { return slices.Insert(all, 0, all[0]) },
		"有 [\"docs/b#1 %41.md\" \"docs/a":  func(all []indexed) []indexed { all[0], all[1] = all[1], all[0]; return all },
		"\"docs/b.html\" 不是 docs/a.html 的": func(all []indexed) []indexed { all[0].Page = "docs/b.html"; all[0].Parts = nil; return all },
		"docs/a.html 的规范编码":                func(all []indexed) []indexed { all[0].Page = "docs/%61.html"; return all },
		"\"docs/%zz.html\" 不是":             func(all []indexed) []indexed { all[0].Page = "docs/%zz.html"; return all },
		"\"docs/b#1 %41.html\" 不是":         func(all []indexed) []indexed { all[1].Page = "docs/b#1 %41.html"; return all },
		"docs/a.md 缺少首段":                   func(all []indexed) []indexed { all[0].Parts = nil; return all },
		"docs/a.md 缺少首段 ":                  func(all []indexed) []indexed { all[0].Parts = all[0].Parts[1:]; return all },
		"docs/a.md 第 1 段缺少标题或锚点":           func(all []indexed) []indexed { all[0].Parts[1].Anchor = ""; return all },
		"锚点不存在 → docs/a.html#无":            func(all []indexed) []indexed { all[0].Parts[1].Anchor = "无"; return all },
	} {
		all, err := readIndex(good[indexPath])
		if err != nil {
			t.Fatal(err)
		}
		out := maps.Clone(good)
		out[indexPath] = string((&builder{indexed: change(all)}).searchIndex())
		if got := siteProblems(out, docs); !slices.ContainsFunc(got, func(p string) bool { return strings.Contains(p, strings.TrimSpace(want)) }) {
			t.Errorf("应报告「%s」，实际 %q", want, got)
		}
	}
}

// 引用与列表里的标题也有锚点，各成一段；嵌套的文字只收一次。没有说明文字的外链图片按页面显示的地址收录。
func TestIndexFollowsTheRenderedPage(t *testing.T) {
	files := map[string]string{
		"docs/a.md":  "# 甲\n\n> 引前\n>\n> ## 同名\n>\n> 引文\n>\n> 1. 列项\n>\n>    ### 同名\n>\n>    项内\n\n- 项前\n\n  ## 同名\n\n  - 深层\n\n尾文\n",
		"docs/b.md":  "# 乙\n![](https://example.org/unique_asset.png) ![说明](https://example.org/hidden_one.png) [文字](https://example.org/hidden_two) ![](p.png) ![](gone.svg) [![](https://example.org/in_link.png)](a.md)\n\n## 图 ![](https://example.org/in_head.png)\n",
		"docs/p.png": "\x89PNG\r\n\x1a\n",
	}
	docs, err := readIndex(build(t, files)[indexPath])
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{
		`[{"text":"引前"},{"heading":"同名","anchor":"同名","text":"引文 列项"},{"heading":"同名","anchor":"同名-1","text":"项内 项前"},{"heading":"同名","anchor":"同名-2","text":"深层 尾文"}]`,
		`[{"text":"https://example.org/unique_asset.png 说明 文字 gone.svg https://example.org/in_link.png"},{"heading":"图 https://example.org/in_head.png","anchor":"图","text":""}]`,
	} {
		got, _ := json.Marshal(docs[i].Parts)
		if string(got) != strings.Replace(want, `,"text":""`, "", 1) {
			t.Errorf("%s 的各段\n有 %s\n应为 %s", docs[i].Path, got, want)
		}
	}
	all := search(t, files, "同名", "unique_asset.png", "hidden_one", "hidden_two", "p.png")
	for i, want := range [][]string{{"1 docs/a.md#同名"}, {"4 docs/b.md"}, nil, nil, nil} {
		if !slices.Equal(all[i].Hits, want) {
			t.Errorf("第 %d 个检索 = %q，应为 %q", i, all[i].Hits, want)
		}
	}
}

// 五档从高到低，同档热区在前，再按 TREE.md 次序；TREE.md 故意倒着列。
func TestSearchRanking(t *testing.T) {
	files := map[string]string{
		"docs/CORE.md": "# 宪章\nunchecked", "docs/ARCHITECTURE.md": "# 架构\n先 CHECK。", "docs/runbook/check-list.md": "# 清单", "docs/specs/b.md": "# Checker 设计",
		"docs/specs/a.md": "# 运行 `check` 命令", "docs/archive/old.md": "# check", "docs/archive/note.md": "# 旧\n见 check", "docs/specs/c.md": "# 丙\n节外\n\n## 用法\n先 check\n\n## 关于 check\n略\n\n### 再谈 check\n",
		"docs/TREE.md": "# 树\n\n| 路径 | 摘要 |\n| - | - |\n| `docs/archive/note.md` | - |\n| `docs/archive/old.md` | - |\n| `docs/CORE.md` | - |\n| `docs/ARCHITECTURE.md` | - |\n| `docs/runbook/check-list.md` | - |\n| `docs/specs/c.md` | - |\n| `docs/specs/b.md` | - |\n| `docs/specs/a.md` | - |\n",
	}
	all := []string{"1 docs/specs/c.md#关于-check", "1 docs/specs/a.md", "1 docs/archive/old.md", "2 docs/specs/b.md", "3 docs/runbook/check-list.md", "4 docs/ARCHITECTURE.md", "4 docs/archive/note.md", "5 docs/CORE.md"}
	queries := map[string][]string{
		"check": all, " CHECK　": all, "check check": all, // TREE.md 只写了路径，自身也会命中，下面去掉
		"check 命令": {"1 docs/specs/a.md"},
		"check 设计": {"2 docs/specs/b.md"},
		"节外 用法":    {"4 docs/specs/c.md#用法"}, // 各词可以落在不同章节，档位以最弱的为准
		"check 没有": {},
	}
	names := slices.Collect(maps.Keys(queries))
	for i, r := range search(t, files, names...) {
		hits := slices.DeleteFunc(r.Hits, func(h string) bool { return strings.HasSuffix(h, "docs/TREE.md") })
		if !slices.Equal(hits, queries[names[i]]) || r.Near {
			t.Errorf("搜索 %q = %q（近似 %v），应为 %q", names[i], hits, r.Near, queries[names[i]])
		}
	}
}

// 中文按原样匹配，全仓都没有时才拆成相邻两字；标识符与英文永不近似。
func TestSearchMatching(t *testing.T) {
	files := map[string]string{
		"docs/a.md": "# 甲\n每次都要核对投递回执，再做冷归档。", "docs/b.md": "# 乙\n投递之后，等待回执。", "docs/c.md": "# 丙\n见 ADR-0001 与 v0.3.7，用 os.Root 打开 _ci/app.js，参数 --out。",
		"docs/d.md": "# 丁\nADR-00012、v0.3.70、posXRoot", "docs/e.md": "# 戊\n重点在归档。先跑guard再说，guards 除外。",
		"docs/g.md": "# 庚\n去 𠮷野家 与 野家𡃁 吃饭", "docs/h.md": "# 辛\n野家，独立成词", "docs/i.md": "# 壬\nοδος 与 Σ", "docs/j.md": "# 癸\nοδοσήμανση",
	}
	cases := []struct {
		query string
		hits  []string
		words []string
		near  bool
	}{
		{"投递回执", []string{"5 docs/a.md"}, []string{"投递回执"}, false},
		{"冷归档", []string{"5 docs/a.md"}, []string{"冷归档"}, false},
		{"核对回执单", []string{"5 docs/a.md"}, []string{"核对", "对回", "回执", "执单"}, true},
		{"回执单", []string{"5 docs/a.md", "5 docs/b.md"}, []string{"回执", "执单"}, true},
		{"os.Root 回执单", nil, []string{"os.root", "回执", "执单"}, true},
		{"冷档", nil, []string{"冷档"}, false},
		{"回执单A", nil, []string{"回执单a"}, false},
		{"ADR-0001", []string{"4 docs/c.md", "5 docs/d.md"}, []string{"adr-0001"}, false},
		{"v0.3.7", []string{"4 docs/c.md", "5 docs/d.md"}, []string{"v0.3.7"}, false},
		{"v0.3", []string{"5 docs/c.md", "5 docs/d.md"}, []string{"v0.3"}, false},
		{"os.Root", []string{"4 docs/c.md"}, []string{"os.root"}, false},
		{"_ci/app.js", []string{"4 docs/c.md"}, []string{"_ci/app.js"}, false},
		{"guard", []string{"4 docs/e.md"}, []string{"guard"}, false}, // 中英文相接处也是词的边界
		{"--out", []string{"4 docs/c.md"}, []string{"--out"}, false},
		{"chekc", nil, []string{"chekc"}, false},
		{"constructor", nil, []string{"constructor"}, false},
		{"", nil, nil, false},
		{" 　\t", nil, nil, false},
		{"，。！？", nil, nil, false},
		{`\ ( [ * + ?`, nil, nil, false},
		{"</", nil, nil, false},
		{"野家", []string{"4 docs/h.md", "5 docs/g.md"}, []string{"野家"}, false}, // 𠮷、𡃁 也是汉字，与“野家”相接时不算整词
		{"𠮷野家", []string{"4 docs/g.md"}, []string{"𠮷野家"}, false},
		{"ΟΔΟΣ", []string{"4 docs/i.md", "5 docs/j.md"}, []string{"οδοσ"}, false}, // 词尾的 ς 与 σ 同一个字母
		{"οδός οδος", nil, []string{"οδόσ", "οδοσ"}, false},
		{"- os.Root", []string{"4 docs/c.md"}, []string{"os.root"}, false},
	}
	var queries []string
	for _, c := range cases {
		queries = append(queries, c.query)
	}
	for i, r := range search(t, files, queries...) {
		if c := cases[i]; !slices.Equal(r.Hits, c.hits) || !slices.Equal(r.Words, c.words) || r.Near != c.near {
			t.Errorf("搜索 %q = %q %q 近似 %v，应为 %q %q 近似 %v", c.query, r.Hits, r.Words, r.Near, c.hits, c.words, c.near)
		}
	}
}

// 近似匹配在标题、路径与各章节里分别凑半数，不能东拼西凑。
func TestSearchNearNeverMixesAreas(t *testing.T) {
	files := map[string]string{
		"docs/投递/回执.md": "# 路径各半\n无关",                   // 路径里“投递”“回执”都有
		"docs/回执.md":    "# 投递说明\n无关",                   // 标题与路径各占一个
		"docs/a.md":     "# 投递\n先说回执。\n\n## 其他\n丁戊\n",   // 标题与正文各占一个
		"docs/b.md":     "# 乙\n只有投递。\n\n## 后文\n只有回执。\n", // 分在两节
		"docs/c.md":     "# 丙\n无关\n\n## 投递\n以及回执。\n",    // 同一节的标题与正文
		"docs/d.md":     "# 丁\n无关\n\n## 节\n投递之后回执。\n",
	}
	files["docs/e.md"] = "# 投递与回执\n无关" // 标题里都有
	// 五字词拆成四对，须含两对；丙丁一类两字相接的写法各只算一对
	r := search(t, files, "投递丙回执")[0]
	if want := []string{"5 docs/c.md#投递", "5 docs/d.md#节", "5 docs/e.md", "5 docs/投递/回执.md"}; !r.Near || !slices.Equal(slices.Sorted(slices.Values(r.Hits)), want) {
		t.Errorf("近似命中 = %q（%v），应为 %q", r.Hits, r.Near, want)
	}
	// 六字词拆成五对，两对不足一半，三对才够
	for i, r := range search(t, map[string]string{"docs/a.md": "# 甲\n甲乙 丙丁", "docs/b.md": "# 乙\n甲乙 丙丁 戊己"}, "甲乙丙丁戊己", "甲乙丙丁") {
		if want := [][]string{{"5 docs/b.md"}, {"5 docs/a.md", "5 docs/b.md"}}[i]; !slices.Equal(r.Hits, want) {
			t.Errorf("近似命中 = %q，应为 %q", r.Hits, want)
		}
	}
}

// 不论关键词多长、前面有多少字，摘录里都要标出命中。
func TestExcerptAlwaysShowsTheHit(t *testing.T) {
	files, queries := map[string]string{}, []string{}
	for i, c := range []struct {
		before int
		word   string
	}{
		{200, strings.Repeat("a", 96)}, {200, strings.Repeat("b", 97)}, {200, strings.Repeat("c", 120)}, {200, strings.Repeat("d", 121)}, {200, strings.Repeat("e", 300)},
		{0, strings.Repeat("f", 121)}, {5, strings.Repeat("g", 121)}, {201, strings.Repeat("𠮷", 60)}, {200, strings.Repeat("𡃁", 61)}, {200, "h" + strings.Repeat("𡈽", 60)},
	} {
		files[fmt.Sprintf("docs/%d.md", i)] = "# 文\n" + strings.Repeat("P", c.before) + " " + c.word + " 后文" + strings.Repeat("Q", 200)
		queries = append(queries, c.word)
	}
	for i, r := range search(t, files, queries...) {
		if len(r.Marked) != 1 {
			t.Errorf("第 %d 个词命中 %d 篇", i, len(r.Marked))
			continue
		}
		m := regexp.MustCompile(`\[(.*?)\]`).FindStringSubmatch(r.Marked[0])
		if m == nil || !strings.HasPrefix(queries[i], m[1]) || len(m[1]) < min(len(queries[i]), 115) || !utf8.ValidString(r.Marked[0]) || strings.Contains(r.Marked[0], "\ufffd") {
			t.Errorf("第 %d 个词（%d 字节）摘录未标出命中: %q", i, len(queries[i]), r.Marked[0])
		}
	}
	cut := map[string]string{"docs/a.md": "# 甲\n" + strings.Repeat("P", 50) + "needleX " + strings.Repeat("后", 17) + " needle 尾"} // 片段起点落在前一处命中中间
	if m := search(t, cut, "needle")[0].Marked; len(m) != 1 || m[0] != "…[edle]X "+strings.Repeat("后", 17)+" [needle] 尾" {
		t.Errorf("片段边上的命中没有标出: %q", m)
	}
	if m := search(t, map[string]string{"docs/a.md": "# 甲\nİΟΔΟΣ οδος"}, "οδος")[0].Marked; len(m) != 1 || m[0] != "İ[ΟΔΟΣ] [οδος]" {
		t.Errorf("折叠大小写后高亮错位: %q", m)
	}
}

// 摘录停在命中处，原文一字不改；像 HTML 的内容始终是文字。
func TestSearchExcerpt(t *testing.T) {
	long := strings.Repeat("前", 200)
	files := map[string]string{
		"docs/a.md": "# 甲\n" + long + "İstanbul 找到 Check 与 checker，再 check" + strings.Repeat("后", 200),
		"docs/b.md": "# 乙\n`<img src=x onerror=alert(1)>` 与 `</script><script>alert(2)</script>`",
		"docs/c.md": "# 丙\n" + strings.Repeat("😀", 40) + "，表情。" + strings.Repeat("😀", 100),
	}
	all := search(t, files, "check 找到", "onerror", "</script>", "表情", "ISTANBUL")
	for i, want := range []string{
		"…" + strings.Repeat("前", 12) + "İstanbul [找到] [Check] 与 [check]er，再 [check]" + strings.Repeat("后", 73) + "…",
		"<img src=x [onerror]=alert(1)> 与 </script><script>alert(2)</script>",
		"…c=x onerror=alert(1)> 与 [</script>]<script>alert(2)[</script>]",
		"…" + strings.Repeat("😀", 12) + "，[表情]。" + strings.Repeat("😀", 47) + "…",
	} {
		if len(all[i].Marked) != 1 || all[i].Marked[0] != want {
			t.Errorf("摘录 %d\n有 %q\n应为 %q", i, all[i].Marked, want)
		}
	}
	if len(all[4].Hits) != 1 {
		t.Errorf("大小写折叠不应改变长度或丢失命中: %v", all[4])
	}
}

// pageInNode 让真实页面与 app.js 在 Node 中跑起来。只补上 app.js 用到的那部分 DOM：
// 结构从页面 HTML 解析，事件按先捕获、后冒泡派发，链接的默认动作记在 went。布局、滚动与样式不在此验证。
const pageInNode = `
const vm = require('vm'), [html, address, index, app] = JSON.parse(require('fs').readFileSync(0, 'utf8'));
const wrong = [];
function check(what, got, want) {
  if (JSON.stringify(got) !== JSON.stringify(want)) wrong.push(what + '：得到 ' + JSON.stringify(got) + '，应为 ' + JSON.stringify(want));
}

class Node {
  constructor(tag, attrs) {
    Object.assign(this, { tagName: tag.toUpperCase(), attrs: attrs, kids: [], hears: [], style: {}, value: '', hidden: 'hidden' in attrs });
    this.dataset = new Proxy(attrs, {
      get: (_, k) => attrs['data-' + k], set: (_, k, v) => { attrs['data-' + k] = String(v); return true; }, deleteProperty: (_, k) => delete attrs['data-' + k],
    });
    this.classList = { contains: c => this.className.split(' ').includes(c) };
  }
  get children() { return this.kids.filter(k => k.tagName); }
  get textContent() { return this.kids.map(k => k.tagName ? k.textContent : k.text).join(''); }
  set textContent(text) { this.kids = text ? [{ text: text }] : []; }
  get className() { return this.attrs.class || ''; }
  set className(v) { this.attrs.class = v; }
  get id() { return this.attrs.id || ''; }
  set id(v) { this.attrs.id = v; }
  get src() { return this.attrs.src; }
  get href() { return new URL(this.attrs.href, address).href; }
  set href(v) { this.attrs.href = v; }
  get hash() { return new URL(this.href).hash; }
  get pathname() { return new URL(this.href).pathname; }
  get isContentEditable() { return 'contenteditable' in this.attrs || Boolean(this.parent && this.parent.isContentEditable); }
  get isConnected() { return this === this.top() || Boolean(this.parent && this.parent.isConnected); }
  top() { return this.parent ? this.parent.top() : this; }
  getAttribute(k) { return k in this.attrs ? this.attrs[k] : null; }
  setAttribute(k, v) { this.attrs[k] = String(v); }
  removeAttribute(k) { delete this.attrs[k]; }
  hasAttribute(k) { return k in this.attrs; }
  appendChild(k) { k.parent = this; this.kids.push(k); return k; }
  // 选择器只支持 标签、.类、[属性]、[属性="值"] 的连写，以及后代与逗号
  is(one) {
    return one.match(/\[[^\]]*\]|\.?[\w-]+/g).every(s => {
      if (s[0] === '.') return this.classList.contains(s.slice(1));
      if (s[0] !== '[') return this.tagName === s.toUpperCase();
      const [, k, v] = s.match(/\[([\w-]+)(?:="(.*)")?\]/);
      return k in this.attrs && (v === undefined || this.attrs[k] === v);
    });
  }
  matches(all) {
    return all.split(',').some(line => {
      const [last, ...outer] = line.trim().split(/\s+/).reverse();
      let n = this;
      return this.is(last) && outer.every(s => { do n = n.parent; while (n && !n.is(s)); return n; });
    });
  }
  closest(s) { return this.matches(s) ? this : this.parent ? this.parent.closest(s) : null; }
  querySelectorAll(s) { return this.children.flatMap(k => (k.matches(s) ? [k] : []).concat(k.querySelectorAll(s))); }
  querySelector(s) { return this.querySelectorAll(s)[0] || null; }
  addEventListener(type, run, capture) { this.hears.push({ type, run, capture: capture === true }); }
  fire(type, more, bubbles) {
    const e = Object.assign({ type, target: this, held: false, preventDefault() { e.held = true; } }, more), path = [];
    for (let n = this; n; n = n.parent) path.push(n);
    const hear = capture => (n, i) => n.hears.forEach(h => { if (h.type === type && h.capture === capture && (capture || bubbles || n === this)) h.run(e); });
    path.slice().reverse().forEach(hear(true));
    path.forEach(hear(false));
    return !e.held;
  }
  click() { if (this.fire('click', {}, true) && 'href' in this.attrs) this.top().went = this.href; }
  focus() { this.top().activeElement = this; }
  select() { this.selected = true; }
  scrollIntoView() {}
}

function parse() {
  const doc = new Node('document', {});
  let at = doc;
  for (const [text, close, tag, attrs] of html.matchAll(/<!--[^]*?-->|<!doctype[^>]*>|<(\/?)([a-z][\w-]*)((?:"[^"]*"|[^">])*)>|[^<]+/gi)) {
    if (!tag) { if (text[0] !== '<') at.appendChild({ text }); continue; }
    if (close) { while (at.tagName !== tag.toUpperCase()) at = at.parent; at = at.parent; continue; }
    const el = at.appendChild(new Node(tag, Object.fromEntries(Array.from(attrs.matchAll(/([^\s=\/"]+)(?:="([^"]*)")?/g), m => [m[1], m[2] || '']))));
    if (!/\/$/.test(attrs) && !/^(meta|link|input|br|hr|img)$/i.test(tag)) at = el;
  }
  return doc;
}

// open 载入一次页面。索引脚本何时执行、何时来事件，由各用例决定
function open() {
  const doc = parse(), $ = s => doc.querySelector(s), wide = [];
  Object.assign(doc, {
    documentElement: $('html'), body: $('body'), activeElement: $('body'), currentScript: doc.querySelectorAll('script').find(s => /_ci\/app\.js$/.test(s.src)),
    createElement: tag => new Node(tag, {}), createTextNode: text => ({ text }),
  });
  const page = vm.createContext({
    document: doc, location: new URL(address), navigator: {}, URL, setTimeout, clearTimeout, requestAnimationFrame() {}, scrollY: 0, innerHeight: 800,
    matchMedia: () => ({ matches: false, addEventListener() {} }), addEventListener: (type, run) => wide.push({ type, run }),
    getComputedStyle: () => ({ scrollPaddingTop: '0', getPropertyValue: () => '' }),
  });
  page.window = page;
  vm.runInContext(app, page);
  const script = doc.querySelectorAll('script').find(s => /_ci\/search-index\.js$/.test(s.src));
  const field = $('.search input'), hits = () => doc.querySelectorAll('.hit');
  const p = {
    doc, $, field, hits, more: $('[data-action="more"]'),
    run: () => vm.runInContext(index, page), event: type => script.fire(type, {}, false),
    loaded: () => wide.forEach(h => { if (h.type === 'load') h.run({ type: 'load' }); }), // 整窗加载完
    key: (key, more) => doc.activeElement.fire('keydown', Object.assign({ key, metaKey: false, ctrlKey: false, altKey: false, shiftKey: false, isComposing: false }, more), true),
    type: (text, more) => { field.value = text; field.fire('input', Object.assign({ isComposing: false }, more), true); },
    note: () => $('.search-note').textContent, shown: () => doc.body.dataset.open || '',
    // 选中的是第几条：高亮、读屏指向与归档标一并核对
    picked: () => {
      const on = hits().filter(h => h.getAttribute('aria-selected') === 'true'), i = hits().indexOf(on[0]);
      if (on.length !== 1 || field.getAttribute('aria-activedescendant') !== on[0].id || on[0].id !== 'ci:hit-' + i) return '选中态不一致';
      const pill = on[0].querySelector('.pill');
      return i + 1 + (pill ? pill.textContent : '');
    },
  };
  doc.fire('DOMContentLoaded', {}, true);
  return p;
}
function ready(query) {
  const p = open();
  p.run();
  p.event('load');
  p.key('/');
  p.type(query);
  return p;
}
function press(p, key, times) { for (let i = 0; i < times; i++) p.key(key); }

// 分批列出：方向键
let p = ready('共有词');
check('先列一批', [p.note(), p.hits().length, p.more.hidden, p.more.textContent, p.picked()], ['找到 101 篇', 50, false, '显示更多（还有 51 篇）', '1']);
press(p, 'ArrowDown', 49);
check('到这批末尾还不续', [p.hits().length, p.picked()], [50, '50']);
press(p, 'ArrowDown', 1);
check('再往下续一批，直达第 51 条', [p.hits().length, p.more.hidden, p.more.textContent, p.picked()], [100, false, '显示更多（还有 1 篇）', '51归档']);
press(p, 'ArrowUp', 1);
check('可以往回', p.picked(), '50');
press(p, 'ArrowDown', 51);
check('直达第 101 条', [p.hits().length, p.more.hidden, p.picked()], [101, true, '101归档']);
press(p, 'ArrowDown', 1);
check('全部列出后回到第一条', [p.hits().length, p.picked()], [101, '1']);
press(p, 'ArrowUp', 1);
check('从第一条往上到末条', p.picked(), '101归档');
const site = 'http://site.test/sub/', last = site + 'docs/archive/a50.html';
check('第 51、101 条的地址', [p.hits()[50].href, p.hits()[100].href], [site + 'docs/archive/a00.html', last]);
check('回车不留给页面', p.key('Enter'), false);
check('回车打开选中的一条并收起浮层', [p.doc.went, p.shown()], [last, '']);

// 分批列出：点按钮
p = ready('共有词');
p.more.focus(); // 真实浏览器里点按钮会带走焦点
p.more.click();
check('点按钮直达第 51 条，焦点回到输入框', [p.hits().length, p.picked(), p.doc.activeElement === p.field], [100, '51归档', true]);
p.key('Enter');
check('回车打开第 51 条', p.doc.went, site + 'docs/archive/a00.html');
p = ready('共有词');
p.more.click();
p.more.click();
check('再点直达第 101 条', [p.hits().length, p.more.hidden, p.picked()], [101, true, '101归档']);
p.type('规格 07');
check('换词后重新列', [p.hits().length, p.more.hidden, p.picked()], [1, true, '1']);

// 索引加载事件
p = open();
p.key('/');
p.type('共有词');
check('索引未到：等待', [p.note(), p.hits().length], ['搜索数据加载中…', 0]);
p.run();
p.event('load');
check('索引到了就接着搜', [p.note(), p.hits().length, p.picked()], ['找到 101 篇', 50, '1']);
p = open();
p.run(); // 已执行，load 事件还没派发
p.key('/');
p.type('共有词');
press(p, 'ArrowDown', 1);
p.event('load');
p.loaded();
check('迟到的事件不动已选中的第 2 条', [p.hits().length, p.picked()], [50, '2']);
p = open();
p.key('/');
p.event('error');
check('等待中失败', p.note(), '搜索数据未能加载，请刷新页面重试');
p = open();
p.event('error');
p.key('/');
check('打开前已失败', p.note(), '搜索数据未能加载，请刷新页面重试');

// 别处正在输入时不抢按键
const combos = [['/', {}], ['k', { ctrlKey: true }], ['k', { metaKey: true }]];
for (const [tag, attrs] of [['input', {}], ['textarea', {}], ['div', { contenteditable: '' }]]) {
  p = ready('共有词');
  p.key('Escape');
  const el = p.doc.body.appendChild(new Node(tag, attrs));
  for (const at of [el].concat(tag === 'div' ? el.appendChild(new Node('b', {})) : [])) {
    for (const [key, more] of combos) {
      at.focus();
      check(tag + ' 里按 ' + key + JSON.stringify(more), [p.key(key, more), p.shown(), p.doc.activeElement === at], [true, '', true]);
    }
  }
}
for (const [key, more] of combos) {
  p = ready('');
  p.key('Escape');
  const link = p.$('.skip');
  link.focus();
  for (const typing of [{ isComposing: true }, { keyCode: 229 }]) check('选字时不唤起', [p.key(key, Object.assign({}, more, typing)), p.shown()], [true, '']);
  check('别处按 ' + key + ' 唤起', [p.key(key, more), p.shown(), p.doc.activeElement === p.field], [false, 'search', true]);
  p.key('Escape');
  check('Esc 收起，焦点回到原处', [p.shown(), p.doc.activeElement === link], ['', true]);
}
p = ready('共有词');
press(p, 'ArrowDown', 1);
for (const typing of [{ isComposing: true }, { keyCode: 229 }]) for (const key of ['ArrowDown', 'Enter', 'Escape']) p.key(key, typing);
p.type('共', { isComposing: true });
check('浮层里选字时，方向键、回车、Esc 都留给输入法', [p.shown(), p.picked(), p.doc.went, p.hits().length], ['search', '2', undefined, 50]);
check('浮层里 / 照常输入', p.key('/'), true);
p.field.selected = false;
check('浮层里 Ctrl+K 重选关键词', [p.key('k', { ctrlKey: true }), p.field.selected, p.shown()], [false, true, 'search']);
console.log(JSON.stringify(wrong));
`

func TestSearchDialog(t *testing.T) {
	files := map[string]string{}
	for i := range 50 {
		files[fmt.Sprintf("docs/specs/s%02d.md", i)] = fmt.Sprintf("# 规格 %02d\n共有词\n", i)
	}
	for i := range 51 {
		files[fmt.Sprintf("docs/archive/a%02d.md", i)] = fmt.Sprintf("# 旧文 %02d\n共有词\n", i)
	}
	out := build(t, files)
	var wrong []string
	node(t, pageInNode, &wrong, out["docs/specs/s00.html"], "http://site.test/sub/docs/specs/s00.html", out[indexPath], out[assetDir+"app.js"])
	for _, w := range wrong {
		t.Error(w)
	}
}
