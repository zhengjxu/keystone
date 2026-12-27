package model

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/yuin/goldmark/ast"
)

// Cockpit 是从 PROGRESS.md 抽取的首页内容，缺失的部分为 nil。
type Cockpit struct {
	Overview   *Overview
	Milestones *Milestones
}

// Overview 对应「驾驶舱速览」一节。Body 与 Rest 是从该节语法树上摘下的节点，渲染时须配合 Source。
type Overview struct {
	Note   string // 标题括号里的说明
	Source []byte // 该节的原文
	Items  []OverviewItem
	Rest   ast.Node // 其余内容，不得丢弃
}

// OverviewItem 是速览中的一项。
type OverviewItem struct {
	Label      string // 含括号说明的完整标签
	Kind       string // need / now / version / links / other
	Body       ast.Node
	NeedAction bool // 仅「等我介入」可能为 true
}

// Milestones 对应「里程碑总览」一节的第一张表。
type Milestones struct {
	Heading string // 纯文本
	Items   []Milestone
}

// Milestone 的 Note 保留 Markdown，链接仍可点。
type Milestone struct {
	Name   string
	Status Status
	Note   string
}

var (
	overviewRe = regexp.MustCompile(`^[\d.\s]*驾驶舱速览[^（]*(?:（(.*)）)?`)
	itemRe     = regexp.MustCompile(`^[-*+]\s+\*\*(.+?)(?:\*\*\s*[：:]|[：:]\s*\*\*)`)
	noActionRe = regexp.MustCompile(`^(?:暂无|无(?:[^法权]|$))`)
)

func readCockpit(progress *Doc) Cockpit {
	var c Cockpit
	if heading, body, ok := progress.section(overviewRe.MatchString); ok {
		var md strings.Builder
		for _, l := range body {
			md.WriteString(l.raw)
		}
		c.Overview = progress.readOverview(md.String())
		c.Overview.Note = overviewRe.FindStringSubmatch(heading)[1]
	}
	heading, body, ok := progress.section(func(h string) bool { return strings.Contains(h, "里程碑总览") })
	if found := progress.tables(body); ok && len(found) > 0 {
		t := found[0]
		status, name := t.column("状态"), 0 // 名称取首列，现状取末列，都要避开状态列
		note := t.lastExcept(status)
		if name == status && note > 0 {
			name++
		}
		c.Milestones = &Milestones{Heading: heading}
		for _, row := range t.Rows {
			m := Milestone{Name: progress.plain(row[name]), Status: Status{Label: "—", Tone: None}}
			if status >= 0 {
				m.Status = progress.cellStatus(row[status])
			}
			if note > name {
				m.Note = row[note]
			}
			c.Milestones.Items = append(c.Milestones.Items, m)
		}
	}
	return c
}

// readOverview 从这一节的语法树上摘取：带标签的列表项成为卡片，分隔线略去，其余的块原样归入 Rest。
// 整节只解析一次，卡片与补充内容都是原来的节点，因此与 PROGRESS 正文页逐字一致。
func (d *Doc) readOverview(md string) *Overview {
	o := &Overview{Source: slices.Clip([]byte(md)), Rest: ast.NewDocument()}
	for n, next := d.Parse(md).FirstChild(), ast.Node(nil); n != nil; n = next {
		next = n.NextSibling()
		if n.Kind() == ast.KindList {
			o.readList(n.(*ast.List))
		} else if n.Kind() != ast.KindThematicBreak {
			o.Rest.AppendChild(o.Rest, n)
		}
	}
	return o
}

// readList 摘走带标签的条目，剩下的在摘走处断开，各成一个列表。
func (o *Overview) readList(list *ast.List) {
	var rest *ast.List
	for n, next := list.FirstChild(), ast.Node(nil); n != nil; n = next {
		next = n.NextSibling()
		if item, ok := readItem(n, o.Source); ok {
			o.Items = append(o.Items, item)
			rest = nil
			continue
		}
		if rest == nil {
			rest = ast.NewList(list.Marker)
			rest.Start = list.Start
			o.Rest.AppendChild(o.Rest, rest)
		}
		rest.AppendChild(rest, n)
	}
}

// readItem 把「**标签**：内容」列表项拆成标签与内容。
func readItem(li ast.Node, source []byte) (item OverviewItem, ok bool) {
	start := bytes.LastIndexByte(source[:li.Pos()], '\n') + 1
	line, _, _ := bytes.Cut(source[start:], []byte("\n"))
	m, first := itemRe.FindSubmatchIndex(line), li.FirstChild()
	if m == nil || first.FirstChild() == nil || first.FirstChild().Type() != ast.TypeInline { // 首块是代码或表格
		return item, false
	}
	if trimBefore(first, source, start+m[1]) {
		li.RemoveChild(li, first)
	}
	label := string(line[m[2]:m[3]])
	item = OverviewItem{Label: label, Kind: overviewKind(label), Body: ast.NewDocument()}
	for n := li.FirstChild(); n != nil; n = li.FirstChild() {
		if n.Kind() == ast.KindTextBlock { // 紧凑列表里的文字块，离开列表后就是段落
			p := ast.NewParagraph()
			for c := n.FirstChild(); c != nil; c = n.FirstChild() {
				p.AppendChild(p, c)
			}
			li.RemoveChild(li, n)
			n = p
		}
		item.Body.AppendChild(item.Body, n)
	}
	item.NeedAction = item.Kind == "need" && needsAction(PlainText(item.Body, source))
	return item, true
}

// trimBefore 从 n 中去掉原文 cut 之前的行内内容及紧随其后的空白与换行，返回 n 是否已空。
func trimBefore(n ast.Node, source []byte, cut int) bool {
	if t, ok := n.(*ast.Text); ok {
		t.Segment.Start = min(max(t.Segment.Start, cut), t.Segment.Stop)
		t.Segment = t.Segment.TrimLeftSpace(source)
		return t.Segment.IsEmpty()
	}
	if n.Pos() >= cut {
		return false
	}
	for c := n.FirstChild(); c != nil && trimBefore(c, source, cut); c = n.FirstChild() {
		n.RemoveChild(n, c)
	}
	return n.FirstChild() == nil
}

func overviewKind(label string) string {
	name, _, _ := strings.Cut(label, "（")
	switch {
	case strings.HasPrefix(name, "等我介入"):
		return "need"
	case strings.HasPrefix(name, "正在进行"):
		return "now"
	case strings.HasSuffix(strings.TrimSpace(name), "快捷入口"):
		return "links"
	case strings.Contains(name, "版本"):
		return "version"
	}
	return "other"
}

// needsAction 去掉开头的空白、标点与序号后，以「暂无」或「无」开头即为无需介入；
// 「无法……」「无权……」说的是阻塞，仍要提醒。
func needsAction(text string) bool {
	text = strings.TrimLeftFunc(text, func(r rune) bool { return !unicode.IsLetter(r) })
	return !noActionRe.MatchString(text)
}
