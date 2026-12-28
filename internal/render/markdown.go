package render

import (
	"bytes"
	"fmt"
	"html"
	"html/template"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/renderer"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"

	"context-infra/internal/model"
)

// heading 是大纲中的一项。
type heading struct {
	Level    int
	ID, Text string
}

// article 把一页中的 Markdown 转成 HTML，并累积该页的大纲。
type article struct {
	*builder
	doc      *model.Doc // 源文档，相对链接与引用式链接以它为准
	page     string     // 输出页路径
	excerpt  bool       // 只摘录了源文档的片段：#锚点 指向源文档页，而不是本页
	outline  []heading
	parts    []*part             // 检索用的各段正文
	anchors  map[ast.Node]string // 大纲中各标题的锚点
	shown    map[ast.Node]string // 没有说明文字的图片在页面上显示的内容
	steps    int                 // 顶层列表的条目数
	diagrams bool                // 含有图表
	slugs    map[string]int
	anchor   string // 当前标题的锚点
	longCols []bool // 当前表格各列是否为长列
}

func (b *builder) article(doc *model.Doc, page string) *article {
	return &article{builder: b, doc: doc, page: page, slugs: map[string]int{}, parts: []*part{{}}, anchors: map[ast.Node]string{}, shown: map[ast.Node]string{}}
}

func (a *article) render(md string) template.HTML { return a.renderNode(a.doc.Parse(md), []byte(md)) }

func (a *article) renderNode(doc ast.Node, source []byte) template.HTML {
	a.steps = 0
	for n := doc.FirstChild(); n != nil; n = n.NextSibling() {
		if n.Kind() == ast.KindList {
			a.steps += n.ChildCount()
		}
	}
	var out bytes.Buffer
	r := renderer.NewRenderer(renderer.WithNodeRenderers(
		util.Prioritized(a, 0), // 数字小者优先
		util.Prioritized(gmhtml.NewRenderer(), 1000),
		util.Prioritized(extension.NewTableHTMLRenderer(), 1000),
		util.Prioritized(extension.NewStrikethroughHTMLRenderer(), 1000),
		util.Prioritized(extension.NewTaskCheckBoxHTMLRenderer(), 1000),
	))
	if err := r.Render(&out, source, doc); err != nil {
		panic(err) // 只写内存缓冲，节点渲染函数也不返回错误
	}
	a.collect(doc, source)
	return template.HTML(out.String())
}

// inline 在内容只有一个段落时去掉外层 <p>，用于卡片与清单。
func inline(out template.HTML) template.HTML {
	if body, ok := strings.CutPrefix(string(out), "<p>"); ok {
		if body, ok = strings.CutSuffix(body, "</p>\n"); ok && !strings.Contains(body, "<p>") {
			return template.HTML(body)
		}
	}
	return out
}

// RegisterFuncs 只接管需要改写的节点，其余沿用 Goldmark 默认输出。
// 速览的节点由各次渲染共享，这些函数只能读：状态记在 article 上，不写回节点。
func (a *article) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindHeading, a.heading)
	reg.Register(ast.KindCodeBlock, a.code)
	reg.Register(ast.KindFencedCodeBlock, a.code)
	reg.Register(ast.KindHTMLBlock, a.omit)
	reg.Register(ast.KindRawHTML, a.omit)
	reg.Register(ast.KindLink, a.link)
	reg.Register(ast.KindAutoLink, a.autoLink)
	reg.Register(ast.KindImage, a.image)
	reg.Register(east.KindTable, a.table)
	reg.Register(east.KindTableCell, a.cell)
}

func (a *article) heading(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*ast.Heading)
	if !entering {
		if a.anchor != "" && n.Level > 1 {
			fmt.Fprintf(w, `<a class="anchor" href="%s" aria-label="本节链接">#</a>`, esc(relative("", "", a.anchor)))
		}
		fmt.Fprintf(w, "</h%d>\n", n.Level)
		return ast.WalkContinue, nil
	}
	title := model.PlainText(n, source)
	a.anchor = a.slug(title)
	if a.anchor == "" { // 标题只有标点或 emoji，GitHub 同样不给锚点
		fmt.Fprintf(w, "<h%d>", n.Level)
		return ast.WalkContinue, nil
	}
	if n.Level == 2 || n.Level == 3 {
		a.outline = append(a.outline, heading{n.Level, a.anchor, title})
		a.anchors[n] = a.anchor
	}
	fmt.Fprintf(w, `<h%d id="%s">`, n.Level, esc(a.anchor))
	return ast.WalkContinue, nil
}

// slug 按契约 §3.2 生成锚点：小写，保留字母、数字、下划线与连字符，空白转 -，重名追加 -1、-2。
func (a *article) slug(title string) string {
	base := strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r) || r == '-':
			return '-'
		case unicode.In(r, unicode.L, unicode.M, unicode.Nd, unicode.Nl, unicode.Pc, unicode.Other_Alphabetic):
			return r
		}
		return -1
	}, strings.ToLower(title))
	id := base
	for id != "" {
		if _, used := a.slugs[id]; !used {
			a.slugs[id] = 0
			break
		}
		a.slugs[base]++
		id = fmt.Sprintf("%s-%d", base, a.slugs[base])
	}
	return id
}

func (a *article) code(w util.BufWriter, source []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	lang := ""
	if f, ok := n.(*ast.FencedCodeBlock); ok && f.Info != nil { // f.Language 会把结果缓存进节点
		lang, _, _ = strings.Cut(string(f.Info.Segment.Value(source)), " ")
	}
	body := esc(string(n.Lines().Value(source)))
	if strings.EqualFold(lang, "mermaid") {
		a.diagrams = true
		w.WriteString(`<figure class="diagram"><figcaption><span class="lang">图表</span>` + button("diagram-size", "size", "原始大小") + button("diagram-src", "code", "查看源码") +
			`</figcaption><p class="diagram-error" hidden></p><div class="diagram-view"></div><pre class="diagram-src" hidden>` + "\n" + body + "</pre></figure>\n")
	} else {
		if lang == "" {
			lang = "纯文本"
		}
		w.WriteString(`<figure class="code"><figcaption><span class="lang">` + esc(lang) + `</span>` + button("copy-code", "copy", "复制代码") +
			`</figcaption><pre><code>` + body + "</code></pre></figure>\n")
	}
	return ast.WalkSkipChildren, nil
}

// button 是代码块与图表标题栏里的按钮，由 app.js 按 data-action 响应。
func button(action, name, text string) string {
	return `<button type="button" class="btn" data-action="` + action + `">` + string(icon(name)) + `<span>` + text + `</span></button>`
}

func (a *article) table(w util.BufWriter, source []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		w.WriteString("</table></div>\n")
		return ast.WalkContinue, nil
	}
	a.longCols = make([]bool, len(n.(*east.Table).Alignments))
	for row := n.FirstChild().NextSibling(); row != nil; row = row.NextSibling() {
		col := 0
		for c := row.FirstChild(); c != nil; c = c.NextSibling() {
			a.longCols[col] = a.longCols[col] || utf8.RuneCountInString(model.PlainText(c, source)) > 22
			col++
		}
	}
	w.WriteString(`<div class="table" role="region" aria-label="表格" tabindex="0"><table>` + "\n")
	return ast.WalkContinue, nil
}

func (a *article) cell(w util.BufWriter, source []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	head := n.Parent().Kind() == east.KindTableHeader
	switch {
	case head && entering:
		w.WriteString(`<th scope="col">`)
	case head:
		w.WriteString("</th>\n")
	case !entering:
		w.WriteString("</td>\n")
	default:
		col, size := 0, "short"
		for p := n.PreviousSibling(); p != nil; p = p.PreviousSibling() {
			col++
		}
		if a.longCols[col] {
			size = "long"
		}
		fmt.Fprintf(w, `<td data-col="%s">`, size)
		if st, ok := model.Badge(n, source); ok { // 带链接的格子不算徽章，链接得以保留
			fmt.Fprintf(w, `<span class="pill" data-tone="%s">%s</span>`, st.Tone, esc(st.Label))
			if st.Note != "" {
				fmt.Fprintf(w, ` <span class="pill-note">%s</span>`, esc(st.Note))
			}
			return ast.WalkSkipChildren, nil
		}
	}
	return ast.WalkContinue, nil
}

func (a *article) omit(_ util.BufWriter, _ []byte, _ ast.Node, _ bool) (ast.WalkStatus, error) {
	return ast.WalkSkipChildren, nil
}

func esc(s string) string { return html.EscapeString(s) }
