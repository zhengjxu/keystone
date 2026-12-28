package model

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/yuin/goldmark/ast"
)

// Tone 是状态药丸的 6 种语气。
type Tone string

const (
	Done     Tone = "done"
	Progress Tone = "progress"
	Attn     Tone = "attn"
	Wait     Tone = "wait"
	Over     Tone = "over"
	None     Tone = "none"
)

// Status 是从源文档提取的状态，文案保持原样。
type Status struct {
	Label string // 药丸文字
	Note  string // 其余说明
	Tone  Tone

	text string // 完整状态文字
}

// words 是各语气的状态词，按冲突裁决顺序排列：over > attn > progress > done > wait。
var words = []struct {
	tone Tone
	list string
}{
	{Over, `历史归档|已合入|已结项|已放弃|\b(?:ARCHIVED|Superseded|Rejected|parked|killed)\b`},
	{Attn, `活跃待验收|待审阅|待拍板|待验收|\b(?:BLOCKED|Proposed)\b`},
	{Progress, `增量现行|开发中|\b(?:IN_PROGRESS|assessing)\b`},
	{Done, `现行基线|现行最新|底座现行|现行|已采纳|已拍板|\b(?:DONE|Accepted)\b|^go$`},
	{Wait, `\b(?:PENDING|inbox)\b`},
}

type rule struct {
	tone           Tone
	contain, whole *regexp.Regexp
}

var rules = func() (out []rule) {
	for _, w := range words {
		out = append(out, rule{
			w.tone,
			regexp.MustCompile(w.list),
			regexp.MustCompile(`^(` + strings.ReplaceAll(w.list, "^go$", "go") + `)( by ADR-\d{4})?(（.*）)?$`),
		})
	}
	return out
}()

// toneOf 先看药丸文字，再看整条状态。
func toneOf(texts ...string) Tone {
	for _, text := range texts {
		for _, r := range rules {
			if r.contain.MatchString(text) {
				return r.tone
			}
		}
	}
	return None
}

// Badge 识别整格状态词：除 emoji 外只允许尾随 by ADR-NNNN 或全角括号说明。单元格只能由文字、强调、
// 行内代码以及 also 中的节点组成；删除线等其余标记会改变语义，一律不算。
func Badge(cell ast.Node, source []byte, also ...ast.NodeKind) (Status, bool) {
	if !consistsOf(cell, append(also, ast.KindText, ast.KindEmphasis, ast.KindCodeSpan, ast.KindRawHTML)) {
		return Status{}, false
	}
	text := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.So, r) || r == '\uFE0F' {
			return -1
		}
		return r
	}, PlainText(cell, source)))
	for _, r := range rules {
		if m := r.whole.FindStringSubmatch(text); m != nil {
			return Status{Label: m[1], Note: strings.TrimSpace(m[2] + m[3]), Tone: r.tone, text: text}, true
		}
	}
	return Status{}, false
}

func consistsOf(n ast.Node, kinds []ast.NodeKind) bool {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if !slices.Contains(kinds, c.Kind()) || !consistsOf(c, kinds) {
			return false
		}
	}
	return true
}

// cellStatus 解析状态列中的一格，允许带链接；不是已知状态词时保留原文，语气为 none。
func (d *Doc) cellStatus(cell string) Status {
	if p := d.parse(inlineParser, cell).FirstChild(); p != nil {
		if st, ok := Badge(p, []byte(cell), ast.KindLink); ok {
			return st
		}
	}
	return Status{Label: cmp.Or(d.plain(cell), "—"), Tone: None}
}

var (
	statusLineRe = regexp.MustCompile(`^[>\s]*(?:[-*+]\s+)?(?:\*\*(?:文档)?状态(?:\*\*\s*[：:]|[：:]\s*\*\*)|(?:文档)?状态\s*[：:])\s*(.+)$`)
	coldStatusRe = regexp.MustCompile("^[`*]*(?:\\[历史归档|\\[已合入|Superseded)")
	supersededRe = regexp.MustCompile(`^(Superseded)\s+(by ADR-\d{4})`)
	bracketRe    = regexp.MustCompile(`^\[([^\]]+)\]`)
)

func statusValue(l string) (string, bool) {
	m := statusLineRe.FindStringSubmatch(l)
	if m == nil {
		return "", false
	}
	return strings.TrimSpace(m[1]), true
}

// parseStatus 解析去掉标记后的状态文字：有方括号取括号内，否则取全角括号前；首个 " · " 之前作药丸，其余作说明。
func parseStatus(text string) Status {
	if m := bracketRe.FindStringSubmatch(text); m != nil {
		text = m[1]
	} else {
		text, _, _ = strings.Cut(text, "（")
		text = strings.TrimSpace(text)
	}
	label, note, _ := strings.Cut(text, " · ")
	if m := supersededRe.FindStringSubmatch(text); m != nil {
		label, note = m[1], m[2]
	}
	return Status{Label: label, Note: note, Tone: toneOf(label, text), text: text}
}
