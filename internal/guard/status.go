package guard

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

const (
	adrIndex   = "docs/adr/README.md"
	specsIndex = "docs/specs/README.md"
	statusHead = 15 // 状态只在文档开头这么多行里找
)

// 判断时一律经 has 或 index，它们检查第一个分组里英文词的词边界。Python 忽略大小写时 İ、ı 也算 i，Go 不算，所以写明；ſ 两边都算 s。
var (
	statusLineRe    = regexp.MustCompile(`(?i)^` + space + `*(?:[>*-]` + space + `*)*(?:\*\*)?(?:文档状态|状态|Status)(?:\*\*)?` + space + `*[:：]` + space + `*(.+)$`)
	badgeRe         = regexp.MustCompile(`\[([^\]]+)\]`)
	noteRe          = regexp.MustCompile(`（[^）]*）|\([^)]*\)`)
	adrSupersededRe = regexp.MustCompile(`(?i)(Superseded)|已被.{0,30}取代|被.{0,30}取代|已废弃|历史归档|^[` + spaces + "`" + `*\[(（]*已取代(?:$|[` + spaces + "`" + `（(：:·|\]])`)
	specArchivedRe  = regexp.MustCompile(`(?i)历史归档|已归档|已合入|(Arch[iİı]ved|Superseded|Merged)`)
	specExplicitRe  = regexp.MustCompile(`(?i)历史归档|已归档|(Arch[iİı]ved|Superseded)`)
	specMergedRe    = regexp.MustCompile(`(?i)已合入|(Merged)`)
	specDeltaRe     = regexp.MustCompile(`(?i)增量|(Delta)`)
	specActiveRe    = regexp.MustCompile(`(?i)现行|活跃|(Act[iİı]ve)`)
)

// badge 返回首个方括号里的内容，链接文字不算；没有时为空。
func badge(s string) string {
	for _, m := range badgeRe.FindAllStringSubmatchIndex(s, -1) {
		if !strings.HasPrefix(s[m[1]:], "(") {
			return s[m[2]:m[3]]
		}
	}
	return ""
}

// bareStatus 去掉状态里的链接与括注。
func bareStatus(raw string) string {
	return noteRe.ReplaceAllString(linkRe.ReplaceAllString(raw, ""), "")
}

// statuses 返回文档开头各状态行的取值。
func (d *doc) statuses() (out []string) {
	for _, l := range d.lines[:min(statusHead, len(d.lines))] {
		if m := statusLineRe.FindStringSubmatch(l); m != nil {
			out = append(out, m[1])
		}
	}
	return out
}

func adrSuperseded(raw string) bool {
	return has(adrSupersededRe, trim(strings.ReplaceAll(bareStatus(raw), "`", "")))
}

// specArchived 判断 Spec 状态是否为已归档。有方括号标签时只看标签，不理会后面的说明。
func specArchived(raw string) bool {
	return settled(specArchivedRe, raw) || has(specExplicitRe, badge(bareStatus(raw)))
}

// settled 判断状态是否符合 done 而不是现行：有方括号标签时标签里不能又说现行，没有时看谁写在前面。
func settled(done *regexp.Regexp, raw string) bool {
	s := bareStatus(raw)
	if b := badge(s); b != "" {
		return has(done, b) && !has(specActiveRe, b)
	}
	return leads(done, specActiveRe, strings.ReplaceAll(s, "`", ""))
}

// specDelta 判断 Spec 是否为增量，同样以标签为准。
func specDelta(raw string) bool {
	s := bareStatus(raw)
	return has(specDeltaRe, cmp.Or(badge(s), strings.ReplaceAll(s, "`", "")))
}

// leads 判断 s 里有 a，且它出现在 b 之前。
func leads(a, b *regexp.Regexp, s string) bool {
	i, j := index(a, s), index(b, s)
	return i >= 0 && (j < 0 || i < j)
}

// archived 判断文档是否已归档：在归档目录里，或开头的状态如此说明。
func (c *checker) archived(d *doc) bool {
	switch statuses := d.statuses(); {
	case slices.ContainsFunc(c.cfg.archivePrefixes, func(p string) bool { return strings.HasPrefix(d.path, asDir(p)) }),
		slices.Contains(c.cfg.archivePaths, d.path):
		return true
	case d.path == adrIndex, d.path == specsIndex:
		return false
	case strings.HasPrefix(d.path, "docs/adr/"):
		return slices.ContainsFunc(statuses, adrSuperseded)
	case strings.HasPrefix(d.path, "docs/specs/"):
		return len(statuses) > 0 && specArchived(statuses[0])
	}
	return false
}

// asDir 补上目录末尾的 /，避免 docs/ab 被当成在 docs/a 里。
func asDir(p string) string {
	if strings.HasSuffix(p, "/") {
		return p
	}
	return p + "/"
}
