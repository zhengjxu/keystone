package model

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

var (
	headingRe   = regexp.MustCompile(`^ {0,3}(#{1,6})[ \t]+(.*?)(?:[ \t]+#+)?[ \t]*$`)
	delimiterRe = regexp.MustCompile(`^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$`)
	yamlKeyRe   = regexp.MustCompile(`^[A-Za-z_][\w-]*\s*:(?:\s|$)`)
	yamlLineRe  = regexp.MustCompile(`^(?:\s|-(?:\s|$)|[\]}]|.+?:(?:\s|$))`) // 缩进内容、列表项、收尾括号或键
	explainsRe  = regexp.MustCompile(`(?:说明|含义|释义|解释|定义)$`)
	noteRe      = regexp.MustCompile(`(?:\s*[（(](?:[^（）()]|[（(][^（）()]*[）)])*[）)])+$`) // 末尾括注，可嵌套一层
	yamlTitleRe = regexp.MustCompile(`^title\s*:\s*(.*?)\s*$`)
)

type line struct {
	raw  string // 含行尾换行符
	text string // 不含
	code bool   // 属于代码块
}

// analyze 整篇解析一次，取得引用式链接定义，并把正文拆成行、标出代码。标题、表格、状态与章节的提取都用这些行。
// 代码范围取自解析结果而不是逐行猜测，列表与引用里的围栏、缩进代码才能认全。
func (d *Doc) analyze() {
	ctx := parser.NewContext()
	root := fullParser.Parse(text.NewReader([]byte(d.Body)), parser.WithContext(ctx))
	d.refs = ctx.References()

	var starts []int // 各行在正文中的起点
	offset := 0
	for _, l := range strings.SplitAfter(d.Body, "\n") {
		d.lines = append(d.lines, line{raw: l, text: strings.TrimSuffix(strings.TrimSuffix(l, "\n"), "\r")})
		starts = append(starts, offset)
		offset += len(l)
	}
	mark := func(at int) {
		i, exact := slices.BinarySearch(starts, at)
		if !exact {
			i--
		}
		d.lines[i].code = true
	}
	ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if kind := n.Kind(); entering && (kind == ast.KindFencedCodeBlock || kind == ast.KindCodeBlock || kind == ast.KindHTMLBlock) {
			mark(n.Pos()) // 围栏的开头不在 Lines 之内
			for i := range n.Lines().Len() {
				mark(n.Lines().At(i).Start)
			}
		}
		return ast.WalkContinue, nil
	})
}

func (l line) heading() (level int, text string) {
	if m := headingRe.FindStringSubmatch(l.text); m != nil && !l.code {
		return len(m[1]), m[2]
	}
	return 0, ""
}

// firstHeading 返回首个指定级别标题的纯文本；level 为 0 时不限级别。
func (d *Doc) firstHeading(level int) string {
	for _, l := range d.lines {
		if n, h := l.heading(); n > 0 && (level == 0 || n == level) {
			if title := d.plain(h); title != "" {
				return title
			}
		}
	}
	return ""
}

// section 返回首个标题满足 match 的 H2 及其正文（到下一个 H1/H2 为止）。
func (d *Doc) section(match func(heading string) bool) (heading string, body []line, ok bool) {
	for _, l := range d.lines {
		n, h := l.heading()
		switch {
		case ok && (n == 1 || n == 2):
			return heading, body, true
		case ok:
			body = append(body, l)
		case n == 2:
			heading = d.plain(h)
			ok = match(heading)
		}
	}
	return heading, body, ok
}

// splitFrontmatter 剥离文首的 YAML Frontmatter 并取其 title。除空行与注释外，头部须以键开头、每行都像 YAML 且最终闭合，
// 否则视为以分割线开头的普通正文，一字不动。
func splitFrontmatter(raw string) (title, body string) {
	raw = strings.TrimPrefix(raw, "\uFEFF")
	lines := strings.Split(raw, "\n")
	if strings.TrimRight(lines[0], " \r") != "---" {
		return "", raw
	}
	keyed := false
	for i, l := range lines[1:] {
		l = strings.TrimRight(l, " \r")
		switch {
		case keyed && (l == "---" || l == "..."):
			return title, strings.Join(lines[i+2:], "\n")
		case strings.TrimSpace(l) == "" || strings.TrimSpace(l)[0] == '#':
			continue
		case !keyed && !yamlKeyRe.MatchString(l) || !yamlLineRe.MatchString(l):
			return "", raw
		}
		keyed = true
		if m := yamlTitleRe.FindStringSubmatch(l); m != nil {
			title = strings.Trim(m[1], `"'`)
		}
	}
	return "", raw
}

// table 是一张 GFM 表格：表头为纯文本，单元格保留行内 Markdown，每行的列数与表头一致。
type table struct {
	Header []string
	Rows   [][]string
}

// valueColumns 返回存放 name 取值的各列。表头去掉末尾括注后，字数越少即越接近 name，越靠前，字数相同则保持列序；
// 只在括注里提到 name 的排在最后，「状态说明」这类解释列不算。
func (t table) valueColumns(name string) []int {
	bare := func(i int) string { return noteRe.ReplaceAllString(t.Header[i], "") }
	var named, noted []int
	for i, h := range t.Header {
		switch {
		case !strings.Contains(h, name) || explainsRe.MatchString(bare(i)):
		case strings.Contains(bare(i), name):
			named = append(named, i)
		default:
			noted = append(noted, i)
		}
	}
	slices.SortStableFunc(named, func(a, b int) int {
		return cmp.Compare(utf8.RuneCountInString(bare(a)), utf8.RuneCountInString(bare(b)))
	})
	return append(named, noted...)
}

// column 返回存放 name 取值的列，没有时为 -1。
func (t table) column(name string) int { return append(t.valueColumns(name), -1)[0] }

// columnBeside 与 column 相同，但要求另有一列的表头包含 other；一列不能身兼两职，凑不齐时为 -1。
func (t table) columnBeside(name, other string) int {
	for _, i := range t.valueColumns(name) {
		for j, h := range t.Header {
			if j != i && strings.Contains(h, other) {
				return i
			}
		}
	}
	return -1
}

// lastExcept 返回除 used 以外的最后一列，没有时为 -1。
func (t table) lastExcept(used int) int {
	last := len(t.Header) - 1
	if last == used {
		last--
	}
	return last
}

// tables 依次返回各行中的表格，跳过代码。
func (d *Doc) tables(lines []line) []table {
	var out []table
	for i := 0; i+1 < len(lines); i++ {
		if lines[i].code || !strings.Contains(lines[i].text, "|") || !delimiterRe.MatchString(lines[i+1].text) {
			continue
		}
		t := table{Header: cells(lines[i].text)}
		if len(cells(lines[i+1].text)) != len(t.Header) {
			continue
		}
		for c, h := range t.Header {
			t.Header[c] = d.plain(h)
		}
		for i += 2; i < len(lines) && !lines[i].code && strings.Contains(lines[i].text, "|"); i++ {
			row := make([]string, len(t.Header))
			copy(row, cells(lines[i].text))
			t.Rows = append(t.Rows, row)
		}
		out = append(out, t)
	}
	return out
}

func cells(l string) []string {
	l = strings.TrimPrefix(strings.TrimSpace(l), "|")
	if strings.HasSuffix(l, "|") && !strings.HasSuffix(l, `\|`) {
		l = l[:len(l)-1]
	}
	const escaped = "\x00"
	parts := strings.Split(strings.ReplaceAll(l, `\|`, escaped), "|")
	for i, p := range parts {
		parts[i] = strings.TrimSpace(strings.ReplaceAll(p, escaped, "|"))
	}
	return parts
}
