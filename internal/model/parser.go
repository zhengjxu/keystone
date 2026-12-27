package model

import (
	"html"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// 全站只有这一套 Markdown 规则：标题、状态与表格的提取和正文渲染都由它解析，显示才不会互相矛盾。
// 解析器逐项列出而不用默认组合，是为了去掉 HTMLBlock 与 RawHTML：原始 HTML 从未被识别，
// 自然按文字显示，仅 <br> 由 lineBreak 放行。
var (
	inlines = parser.WithInlineParsers(
		util.Prioritized(extension.NewTaskCheckBoxParser(), 0),
		util.Prioritized(parser.NewCodeSpanParser(), 100),
		util.Prioritized(parser.NewLinkParser(), 200),
		util.Prioritized(parser.NewAutoLinkParser(), 300),
		util.Prioritized(lineBreak{}, 400),
		util.Prioritized(emphasis{parser.NewEmphasisParser()}, 500),
		util.Prioritized(extension.NewStrikethroughParser(), 500),
		util.Prioritized(extension.NewLinkifyParser(), 999),
	)
	paragraphs = util.Prioritized(parser.NewParagraphParser(), 1000)

	fullParser = parser.NewParser(
		parser.WithBlockParsers(
			util.Prioritized(parser.NewSetextHeadingParser(), 100),
			util.Prioritized(parser.NewThematicBreakParser(), 200),
			util.Prioritized(parser.NewListParser(), 300),
			util.Prioritized(parser.NewListItemParser(), 400),
			util.Prioritized(parser.NewCodeBlockParser(), 500),
			util.Prioritized(parser.NewATXHeadingParser(), 600),
			util.Prioritized(parser.NewFencedCodeBlockParser(), 700),
			util.Prioritized(parser.NewBlockquoteParser(), 800),
			paragraphs,
		),
		inlines,
		parser.WithParagraphTransformers(
			util.Prioritized(parser.LinkReferenceParagraphTransformer, 100),
			util.Prioritized(extension.NewTableParagraphTransformer(), 200),
		),
		parser.WithASTTransformers(util.Prioritized(extension.NewTableASTTransformer(), 0)),
	)
	// inlineParser 把输入一律当作段落，用于标题、单元格等只含行内标记的片段。
	inlineParser = parser.NewParser(parser.WithBlockParsers(paragraphs), inlines)
)

// Parse 解析本文档的全文或片段；片段中的引用式链接按整篇文档的定义解析。
func (d *Doc) Parse(md string) ast.Node { return d.parse(fullParser, md) }

func (d *Doc) parse(p parser.Parser, md string) ast.Node {
	ctx := parser.NewContext()
	for _, ref := range d.refs {
		ctx.AddReference(ref)
	}
	return p.Parse(text.NewReader([]byte(md)), parser.WithContext(ctx))
}

// plain 返回行内片段去掉标记后的可见文字。
func (d *Doc) plain(md string) string { return PlainText(d.parse(inlineParser, md), []byte(md)) }

// PlainText 返回节点的可见文字，已还原反斜杠转义与 HTML 实体。
func PlainText(n ast.Node, source []byte) string { return ShownText(n, source, nil) }

// ShownText 与 PlainText 相同，但 shown 中的节点以给定文字代替。
func ShownText(n ast.Node, source []byte, shown map[ast.Node]string) string {
	var b strings.Builder
	var walk func(ast.Node)
	walk = func(n ast.Node) {
		if text, ok := shown[n]; ok {
			b.WriteString(text)
			return
		}
		switch n := n.(type) {
		case *ast.Text:
			if value := n.Segment.Value(source); n.Parent().Kind() == ast.KindCodeSpan {
				b.Write(value)
			} else {
				b.WriteString(Unescape(value))
			}
			if n.SoftLineBreak() || n.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String: // 只可能来自 lineBreak
			b.WriteByte(' ')
		case *ast.AutoLink:
			b.Write(n.Label(source))
		case *ast.FencedCodeBlock, *ast.CodeBlock: // 代码没有子节点，原文自带换行
			b.Write(n.Lines().Value(source))
		default:
			for c := n.FirstChild(); c != nil; c = c.NextSibling() {
				walk(c)
			}
			if n.Type() == ast.TypeBlock {
				b.WriteByte(' ')
			}
		}
	}
	walk(n)
	return strings.TrimSpace(b.String())
}

var escapeRe = regexp.MustCompile(`\\[[:punct:]]|&#?[0-9A-Za-z]+;`)

// Unescape 还原反斜杠转义与 HTML 实体。
func Unescape(s []byte) string {
	return escapeRe.ReplaceAllStringFunc(string(s), func(m string) string {
		if m[0] == '\\' {
			return m[1:]
		}
		return html.UnescapeString(m)
	})
}

// lineBreak 放行 <br> 与 <br/>。
type lineBreak struct{}

var brRe = regexp.MustCompile(`(?i)^<br\s*/?>`)

func (lineBreak) Trigger() []byte { return []byte{'<'} }

func (lineBreak) Parse(_ ast.Node, block text.Reader, _ parser.Context) ast.Node {
	line, _ := block.PeekLine()
	m := brRe.Find(line)
	if m == nil {
		return nil
	}
	block.Advance(len(m))
	br := ast.NewString([]byte("<br>"))
	br.SetCode(true) // 原样输出，不转义
	return br
}

// emphasis 放宽 CommonMark 对星号的边界规则，使 **“重点”**后文 这类紧贴中文标点的写法正常加粗。
// 只补 CommonMark 判为不可开或不可闭的一侧，且方向必须合理：开括号之后不能闭合，闭括号之前不能开启，
// 因此 **说明（**重点**）详情** 这类合法嵌套保持原样。它工作在行内解析阶段，代码不受影响。
type emphasis struct{ parser.InlineParser }

func (e emphasis) Parse(parent ast.Node, block text.Reader, pc parser.Context) ast.Node {
	before := block.PrecendingCharacter()
	line, _ := block.PeekLine()
	node := e.InlineParser.Parse(parent, block, pc)
	d, ok := node.(*parser.Delimiter)
	if !ok || d.Char != '*' {
		return node
	}
	after := ' '
	if rest := line[d.OriginalLength:]; len(rest) > 0 {
		after, _ = utf8.DecodeRune(rest)
	}
	if util.IsSpaceRune(before) || util.IsSpaceRune(after) {
		return d
	}
	// 外侧是中文即可放宽；外侧是英文或数字时（如 a*（注）），只有双星号才放宽，以免误伤字面星号
	bold := d.OriginalLength > 1
	if !unicode.In(after, unicode.Pe, unicode.Pf) && (isCJK(before) || bold && isCJK(after)) {
		d.CanOpen = true
	}
	if !unicode.In(before, unicode.Ps, unicode.Pi) && (isCJK(after) || bold && isCJK(before)) {
		d.CanClose = true
	}
	return d
}

func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) ||
		r >= 0x3000 && r <= 0x303F || r >= 0xFF00 && r <= 0xFFEF || strings.ContainsRune("“”‘’—…·", r)
}
