package model

import (
	"bytes"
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
// 解析器逐项列出而不用默认组合，是为了去掉通用 HTMLBlock 与 RawHTML：其余原始 HTML 从未被识别，
// 自然按文字显示；仅 <br> 由 lineBreak 放行，<!-- ... --> 注释由 commentBlock/commentInline 识别后静默丢弃。
var (
	inlines = parser.WithInlineParsers(
		util.Prioritized(extension.NewTaskCheckBoxParser(), 0),
		util.Prioritized(parser.NewCodeSpanParser(), 100),
		util.Prioritized(parser.NewLinkParser(), 200),
		util.Prioritized(parser.NewAutoLinkParser(), 300),
		util.Prioritized(lineBreak{}, 400),
		util.Prioritized(commentInline{}, 401),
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
			util.Prioritized(commentBlock{}, 900),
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

var (
	openComment    = []byte("<!--")
	closeComment   = []byte("-->")
	emptyComment1  = []byte("<!-->")
	emptyComment2  = []byte("<!--->")
	commentMissKey = parser.NewContextKey()
)

// commentEnd 返回 s（以 <!-- 开头）中当前注释的结束偏移；本行未闭合时返回 -1。
func commentEnd(s []byte) int {
	switch {
	case bytes.HasPrefix(s, emptyComment1):
		return len(emptyComment1)
	case bytes.HasPrefix(s, emptyComment2):
		return len(emptyComment2)
	}
	if i := bytes.Index(s[len(openComment):], closeComment); i >= 0 {
		return len(openComment) + i + len(closeComment)
	}
	return -1
}

// commentLine 判断单行是否可开启块级 HTML 注释（0–3 空格后以 <!-- 开头，且闭合后行尾无其他可见字符）。
// closed 表示本行内注释均已闭合；ok 为 false 时交回段落由 commentInline 处理同行正文。
func commentLine(line []byte) (closed, ok bool) {
	s := line
	for range 3 {
		if len(s) == 0 || s[0] != ' ' {
			break
		}
		s = s[1:]
	}
	if !bytes.HasPrefix(s, openComment) {
		return false, false
	}
	for bytes.HasPrefix(s, openComment) {
		end := commentEnd(s)
		if end < 0 {
			return false, true
		}
		s = bytes.TrimLeft(s[end:], " \t")
	}
	return true, len(s) == 0 || s[0] == '\n' || s[0] == '\r'
}

// commentBlock 识别块级 <!-- ... --> 注释，产出仅用于静默剔除与跳过扫描的 HTMLBlock。
type commentBlock struct{}

func (commentBlock) Trigger() []byte                            { return []byte{'<'} }
func (commentBlock) CanInterruptParagraph() bool                { return true }
func (commentBlock) CanAcceptIndentedLine() bool                { return false }
func (commentBlock) Close(ast.Node, text.Reader, parser.Context) {}

func (commentBlock) Open(_ ast.Node, reader text.Reader, _ parser.Context) (ast.Node, parser.State) {
	line, segment := reader.PeekLine()
	if _, ok := commentLine(line); !ok {
		return nil, parser.NoChildren
	}
	node := ast.NewHTMLBlock(ast.HTMLBlockType2)
	node.Lines().Append(segment)
	reader.AdvanceToEOL()
	return node, parser.NoChildren
}

func (commentBlock) Continue(node ast.Node, reader text.Reader, _ parser.Context) parser.State {
	if lines := node.Lines(); lines.Len() == 1 {
		first := lines.At(0)
		if closed, _ := commentLine(first.Value(reader.Source())); closed {
			return parser.Close
		}
	}
	line, segment := reader.PeekLine()
	node.Lines().Append(segment)
	reader.AdvanceToEOL()
	if bytes.Contains(line, closeComment) {
		return parser.Close
	}
	return parser.Continue | parser.NoChildren
}

// commentInline 识别段落、标题与表格单元格内闭合的 <!-- ... --> 注释；未闭合时保持原样转义。
type commentInline struct{}

func (commentInline) Trigger() []byte { return []byte{'<'} }

func (commentInline) Parse(_ ast.Node, block text.Reader, pc parser.Context) ast.Node {
	line, segment := block.PeekLine()
	if !bytes.HasPrefix(line, openComment) {
		return nil
	}
	if end := commentEnd(line); end >= 0 {
		node := ast.NewRawHTML()
		node.Segments.Append(segment.WithStop(segment.Start + end))
		block.Advance(end)
		return node
	}
	if miss, _ := pc.Get(commentMissKey).(int); segment.Start < miss {
		return nil
	}
	savedLine, savedSegment := block.Position()
	node := ast.NewRawHTML()
	node.Segments.Append(segment)
	lastStop := segment.Stop
	for {
		block.AdvanceLine()
		line, segment = block.PeekLine()
		if line == nil {
			pc.Set(commentMissKey, lastStop)
			block.SetPosition(savedLine, savedSegment)
			return nil
		}
		if i := bytes.Index(line, closeComment); i >= 0 {
			end := i + len(closeComment)
			node.Segments.Append(segment.WithStop(segment.Start + end))
			block.Advance(end)
			return node
		}
		node.Segments.Append(segment)
		lastStop = segment.Stop
	}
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
