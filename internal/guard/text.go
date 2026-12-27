package guard

import (
	"encoding/hex"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 基线脚本用的是 Python 正则：\s、\w、\d、\b 按 Unicode 判断，Go 的只认 ASCII。以下是写进字符类里的等价写法。
const (
	spaces = `\t-\r\x1c-\x20\x{85}\x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}`
	words  = `\p{L}\p{N}_`
	space  = `[` + spaces + `]`
	word   = `[` + words + `]`
	// 词边界改写成会占用一个字符的形式，只适合判断有没有匹配。
	wordStart = `(?:^|[^` + words + `])`
	wordEnd   = `(?:$|[^` + words + `])`
)

func isSpace(r rune) bool { return unicode.IsSpace(r) || 0x1c <= r && r <= 0x1f }

func isWord(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) }

func trim(s string) string { return strings.TrimFunc(s, isSpace) }

// index 返回 re 首个匹配的位置，没有时为 -1。re 里的英文词放进第一个分组，前后须是词边界；Go 的 \b 只认 ASCII，这里按 Unicode 判断。
func index(re *regexp.Regexp, s string) int {
	for _, m := range re.FindAllStringSubmatchIndex(s, -1) {
		before, _ := utf8.DecodeLastRuneInString(s[:m[0]])
		after, _ := utf8.DecodeRuneInString(s[m[1]:])
		if m[2] < 0 || !isWord(before) && !isWord(after) {
			return m[0]
		}
	}
	return -1
}

func has(re *regexp.Regexp, s string) bool { return index(re, s) >= 0 }

// splitLines 与 Python 的 str.splitlines 一致，行号与行数预算都以它为准。
func splitLines(s string) (lines []string) {
	for s != "" {
		i := strings.IndexAny(s, "\n\v\f\r\x1c\x1d\x1e\u0085\u2028\u2029")
		if i < 0 {
			return append(lines, s)
		}
		lines = append(lines, s[:i])
		_, n := utf8.DecodeRuneInString(s[i:])
		if strings.HasPrefix(s[i:], "\r\n") {
			n = 2
		}
		s = s[i+n:]
	}
	return lines
}

// line 是去掉 HTML 注释后的一行；code 表示围栏及其内容，此时 text 为空。
type line struct {
	text string
	code bool
}

// fence 是所在代码围栏的开启标记，不在围栏里时为空。
type fence string

var fenceRe = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")

// next 读入下一行，返回它是否属于围栏，以及是否为开启或闭合的那一行。
// 按 CommonMark 配对：闭合标记与开启的字符相同且不更短，后面只有空白；反引号围栏的说明里不能再有反引号。
func (f *fence) next(l string) (inside, edge bool) {
	m := fenceRe.FindStringSubmatch(l)
	if *f == "" {
		if m == nil || m[1][0] == '`' && strings.Contains(m[2], "`") {
			return false, false
		}
		*f = fence(m[1])
		return true, true
	}
	if m != nil && strings.HasPrefix(m[1], string(*f)) && trim(m[2]) == "" {
		*f = ""
		return true, true
	}
	return true, false
}

// stripComments 去掉 HTML 注释，可跨行；行内代码与围栏里的不算注释。
func stripComments(lines []string) []line {
	out := make([]line, len(lines))
	var f fence
	comment := false
	for n, l := range lines {
		if !comment {
			if out[n].code, _ = f.next(l); out[n].code {
				continue
			}
		}
		var b strings.Builder
		ticks := 0 // 所在行内代码的反引号个数
		for l != "" {
			size := 1
			switch run := backticks(l); {
			case comment:
				_, rest, closed := strings.Cut(l, "-->")
				l, comment = rest, !closed
				continue
			case run > 0:
				size = run
				if ticks == 0 {
					ticks = run
				} else if ticks == run {
					ticks = 0
				}
			case ticks > 0:
			case strings.HasPrefix(l, "\\\\"), strings.HasPrefix(l, "\\`"):
				size = 2
			case strings.HasPrefix(l, "<!--"):
				l, comment = l[4:], true
				continue
			}
			b.WriteString(l[:size])
			l = l[size:]
		}
		out[n].text = b.String()
	}
	return out
}

// backticks 返回 s 开头连续反引号的个数。
func backticks(s string) int { return len(s) - len(strings.TrimLeft(s, "`")) }

// splitRow 把一行切成表格的单元格；不是表格行时为 nil。
func splitRow(l string) (cells []string) {
	l = trim(l)
	inner, bordered := strings.CutPrefix(l, "|")
	if body, ok := strings.CutSuffix(inner, "|"); ok && (len(body)-len(strings.TrimRight(body, `\`)))%2 == 0 {
		inner = body // 末尾的 | 没有被转义
	}
	var b strings.Builder
	ticks := 0
	for inner != "" {
		run, size := backticks(inner), 1
		switch {
		case run > 0:
			size = run
			if ticks == 0 {
				ticks = run
			} else if ticks == run {
				ticks = 0
			}
		case ticks > 0:
		case strings.HasPrefix(inner, `\\`):
			size = 2
		case strings.HasPrefix(inner, `\|`), strings.HasPrefix(inner, "\\`"):
			inner = inner[1:]
		case inner[0] == '|':
			cells = append(cells, trim(b.String()))
			b.Reset()
			inner = inner[1:]
			continue
		}
		b.WriteString(inner[:size])
		inner = inner[size:]
	}
	if cells == nil && !bordered {
		return nil
	}
	return append(cells, trim(b.String()))
}

// table 是一张表格，行号从 1 起。
type table struct {
	first, last int // 表头与末行的行号
	header      []string
	rows        []row
}

type row struct {
	line  int
	cells []string
}

// column 返回表头含有 zh 或 en 的首列，en 不分大小写；没有时为 -1。
func (t table) column(zh, en string) int {
	return slices.IndexFunc(t.header, func(h string) bool { return strings.Contains(h, zh) || strings.Contains(lower(h), en) })
}

// cell 返回第 i 列；没有这一列时为空。
func (r row) cell(i int) string {
	if i < 0 || i >= len(r.cells) {
		return ""
	}
	return r.cells[i]
}

var delimiterRe = regexp.MustCompile(`^:?-+:?$`)

func isDelimiter(cells []string) bool {
	for _, c := range cells {
		if !delimiterRe.MatchString(c) {
			return false
		}
	}
	return true
}

// tables 依次找出各张表格。
func tables(lines []line) (out []table) {
	cells := func(i int) []string {
		if i >= len(lines) || lines[i].code || strings.HasPrefix(trim(lines[i].text), "#") {
			return nil
		}
		return splitRow(lines[i].text)
	}
	for i := 0; i < len(lines); i++ {
		header, delimiter := cells(i), cells(i+1)
		if header == nil || len(header) != len(delimiter) || !isDelimiter(delimiter) {
			continue
		}
		t := table{first: i + 1, header: header}
		for i += 2; cells(i) != nil; i++ {
			t.rows = append(t.rows, row{i + 1, cells(i)})
		}
		t.last = i
		i--
		out = append(out, t)
	}
	return out
}

var (
	inlineCodeRe = regexp.MustCompile("``.*?``|`[^`\n]+`")
	// 链接文字与目标各允许一层嵌套的括号；分组依次为文字、<> 里的目标、普通目标。
	linkRe   = regexp.MustCompile(`!?\[((?:[^\[\]]|\[[^\[\]]*\])*)\]\(` + space + `*(?:<([^>\n]+)>|((?:[^()` + spaces + `]|\([^()` + spaces + `]*\))+))(?:` + space + `+(?:"[^"]*"|'[^']*'))?` + space + `*\)`)
	schemeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
)

type link struct {
	line   int // 只在 links 方法的结果里有
	target string
	nested bool // 写在另一个链接的文字里，如带链接的图片
}

// links 返回一段文字里的行内链接，不看代码。
func links(text string) (out []link) {
	for _, m := range linkRe.FindAllStringSubmatch(inlineCodeRe.ReplaceAllString(text, ""), -1) {
		out = append(out, link{target: m[2] + m[3]})
		for _, inner := range linkRe.FindAllStringSubmatch(m[1], -1) {
			out = append(out, link{target: inner[2] + inner[3], nested: true})
		}
	}
	return out
}

// links 返回文档里的行内链接。
func (d *doc) links() (out []link) {
	for i, l := range d.clean {
		for _, found := range links(l.text) {
			found.line = i + 1
			out = append(out, found)
		}
	}
	return out
}

// external 判断链接是否带有 https: 之类的协议，而不是本地路径。
func (l link) external() bool { return schemeRe.MatchString(l.target) }

// path 返回链接去掉锚点与查询并解码后的路径；页内锚点为空。
func (l link) path() string {
	p, _, _ := strings.Cut(l.target, "#")
	p, _, _ = strings.Cut(p, "?")
	return unquote(p)
}

// unquote 与 Python 的 urllib.parse.unquote 一致：解码 %XX，不成形的原样保留；解出的字节不是 UTF-8 时，每段残缺的编码换成一个 U+FFFD。
func unquote(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			if c, err := hex.DecodeString(s[i+1 : i+3]); err == nil {
				b.Write(c)
				i += 2
				continue
			}
		}
		b.WriteByte(s[i])
	}
	raw := b.String()
	b.Reset()
	for raw != "" {
		r, n := utf8.DecodeRuneInString(raw)
		for r == utf8.RuneError && n < len(raw) && !utf8.FullRuneInString(raw[:n+1]) {
			n++
		}
		b.WriteRune(r)
		raw = raw[n:]
	}
	return b.String()
}

// clip 截取 s 的前 60 个字，用于报错。
func clip(s string) string {
	if r := []rune(s); len(r) > 60 {
		return string(r[:60]) + "…"
	}
	return s
}

// lower 与 Python 的 str.lower() 一致：İ 变成 i 加一点，词尾的 Σ 变成 ς，其余同 unicode.ToLower。
func lower(s string) string {
	var out strings.Builder
	text := []rune(s)
	for i, r := range text {
		switch {
		case r == 'İ':
			out.WriteString("i\u0307")
		case r == 'Σ' && finalSigma(text, i):
			out.WriteRune('ς')
		default:
			out.WriteRune(unicode.ToLower(r))
		}
	}
	return out.String()
}

// finalSigma 判断 text[i] 是否在词尾：跳过撇号、重音之类的字符后，前面是分大小写的字母，后面不是（Unicode 的 Final_Sigma）。
func finalSigma(text []rune, i int) bool {
	before, after := i-1, i+1
	for before >= 0 && caseIgnorable(text[before]) {
		before--
	}
	for after < len(text) && caseIgnorable(text[after]) {
		after++
	}
	return before >= 0 && cased(text[before]) && (after == len(text) || !cased(text[after]))
}

func cased(r rune) bool {
	return unicode.In(r, unicode.Lu, unicode.Ll, unicode.Lt, unicode.Other_Lowercase, unicode.Other_Uppercase)
}

func caseIgnorable(r rune) bool {
	return unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf, unicode.Lm, unicode.Sk) || strings.ContainsRune("'.:\u00b7\u0387\u055f\u05f4\u2018\u2019\u2024\u2027\ufe13\ufe52\ufe55\uff07\uff0e\uff1a", r)
}
