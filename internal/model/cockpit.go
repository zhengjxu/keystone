package model

import (
	"regexp"
	"strings"
	"unicode"
)

// Cockpit 是从 PROGRESS.md 抽取的首页内容，缺失的部分为 nil。
type Cockpit struct {
	Overview   *Overview
	Milestones *Milestones
}

// Overview 对应「驾驶舱速览」一节。
type Overview struct {
	Note  string // 标题括号里的说明
	Items []OverviewItem
	Rest  string // 不属于「**标签**：内容」列表的其余 Markdown，不得丢弃
}

// OverviewItem 是速览中的一项。
type OverviewItem struct {
	Label      string // 含括号说明的完整标签
	Kind       string // need / now / version / links / other
	Body       string // Markdown
	NeedAction bool   // 仅「等我介入」可能为 true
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
	overviewRe  = regexp.MustCompile(`^[\d.\s]*驾驶舱速览[^（]*(?:（(.*)）)?`)
	itemRe      = regexp.MustCompile(`^[-*+]\s+\*\*(.+?)(?:\*\*\s*[：:]|[：:]\s*\*\*)\s*(.*)$`)
	blockRe     = regexp.MustCompile(`^(?:[-*+]\s|\d+[.)]\s|#{1,6}\s|>|\|)`)
	ruleRe      = regexp.MustCompile(`^ {0,3}(?:(?:-\s*){3,}|(?:\*\s*){3,}|(?:_\s*){3,})$`)
	noActionRe  = regexp.MustCompile(`^(?:暂无|无(?:[^法权]|$))`)
	indentation = regexp.MustCompile(`^(?: {1,2}|\t)`)
)

func readCockpit(progress *Doc) Cockpit {
	var c Cockpit
	if heading, body, ok := progress.section(overviewRe.MatchString); ok {
		c.Overview = progress.readOverview(body)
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

func (d *Doc) readOverview(body []line) *Overview {
	o := &Overview{}
	var rest []string
	inItem, afterBlank := false, false
	for _, l := range body {
		blank := strings.TrimSpace(l.text) == ""
		m := itemRe.FindStringSubmatch(l.text)
		switch {
		case m != nil && !l.code:
			o.Items = append(o.Items, OverviewItem{Label: m[1], Body: m[2]})
			inItem = true
		case inItem && (blank || indentation.MatchString(l.text) || !afterBlank && !blockRe.MatchString(l.text) && !ruleRe.MatchString(l.text)):
			o.Items[len(o.Items)-1].Body += "\n" + indentation.ReplaceAllString(l.text, "")
		case !ruleRe.MatchString(l.text):
			inItem = false
			rest = append(rest, l.text)
		}
		afterBlank = blank
	}
	o.Rest = strings.TrimSpace(strings.Join(rest, "\n"))
	for i := range o.Items {
		it := &o.Items[i]
		it.Body = strings.TrimSpace(it.Body)
		it.Kind = overviewKind(it.Label)
		it.NeedAction = it.Kind == "need" && needsAction(d.plain(it.Body))
	}
	return o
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
