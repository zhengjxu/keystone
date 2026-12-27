package guard

import (
	"context"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	progressDoc = "docs/PROGRESS.md"
	ideasDoc    = "docs/IDEAS.md"
)

// 英文里的 i 另写出 İ、ı，原因见 status.go。
var (
	handoffRe     = regexp.MustCompile(`(?i)交接|handoff`)
	gitShowRe     = regexp.MustCompile(`(?i)g[iİı]t` + space + `+show` + space + `+([0-9a-f]{7,40}):`)
	gitSampleRe   = regexp.MustCompile("(?i)`g[iİı]t" + space + "+show" + space + "+<sha>(?::[^`\n]+)?`")
	tokenRe       = regexp.MustCompile(`#?\w+`) // 带上 #，#1234567 是编号，不是提交
	shaRe         = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
	dateRe        = regexp.MustCompile(`^(?:19|20)\d\d(?:0[1-9]|1[0-2])(?:0[1-9]|[12]\d|3[01])$`)
	alphanumRe    = regexp.MustCompile(`^[0-9A-Za-z]+$`)
	ideaRe        = regexp.MustCompile(`(?i)^[iİı]DEA-\p{Nd}+$`)
	dottedI       = strings.NewReplacer("i", "[iİı]", "I", "[iİı]")
	migratableDir = []string{"tasks", "specs"} // 里面的文档结项后要移到 docs/archive/
)

// find 读取 name；没有这个文件，或者它在软链目录里时为 nil。
func (c *checker) find(name string) *doc {
	if !c.isRealDir(path.Dir(name)) || !c.isFile(name) {
		return nil
	}
	return c.doc(name)
}

// unmark 去掉单元格两端的反引号与星号。
func unmark(cell string) string { return strings.Trim(cell, "`* ") }

// checkADRs 核对 docs/adr/README.md 里的决策表：每篇 ADR 都登记，写了状态的与 ADR 开头一致。
func (c *checker) checkADRs() {
	index := c.find(adrIndex)
	if !c.cfg.adrSync || index == nil {
		return
	}
	type entry struct {
		line   int
		status string
	}
	listed, entries := map[string]bool{}, map[string]entry{} // 没有状态列的表格只算登记，不进 entries
	for _, t := range tables(index.clean) {
		col := t.column("状态", "status")
		for _, r := range t.rows {
			name := c.adrIn(index, r, col)
			if name == "" {
				continue
			}
			listed[name] = true
			if col < 0 {
				continue
			}
			if first, again := entries[name]; again {
				c.fail("adr-duplicate", adrIndex, r.line, "%s 已登记在第 %d 行，请合并成一行", name, first.line)
			} else {
				entries[name] = entry{r.line, r.cell(col)}
			}
		}
	}
	for _, name := range c.walk("docs/adr") {
		if strings.HasSuffix(name, ".md") && name != adrIndex && !listed[name] {
			file := strings.TrimPrefix(name, "docs/adr/")
			c.fail("adr-unlisted", name, 0, "没有登记到 docs/adr/README.md 的决策表，请加一行，链接写成 [%s](%s)", strings.TrimSuffix(file, ".md"), file)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(entries)) {
		d, e := c.find(name), entries[name]
		if d == nil {
			continue
		}
		switch superseded := adrSuperseded(e.status); {
		case superseded == c.archived(d):
		case superseded:
			c.fail("adr-status", adrIndex, e.line, "这里写着“%s”，但 %s 开头的状态仍是现行；请改成一致", clip(e.status), name)
		default:
			c.fail("adr-status", adrIndex, e.line, "%s 开头已写明被取代或归档，但这里写着“%s”；请改成一致", name, clip(e.status))
		}
	}
}

// adrIn 返回一行登记的 ADR，即状态列以外首个指向 docs/adr/ 的链接；没有时为空。
func (c *checker) adrIn(index *doc, r row, status int) string {
	for i, cell := range r.cells {
		if i == status {
			continue
		}
		for _, l := range links(cell) {
			name := c.target(index, l)
			if !l.nested && strings.HasSuffix(l.path(), ".md") && strings.HasPrefix(name, "docs/adr/") && name != adrIndex {
				return name
			}
		}
	}
	return ""
}

// checkProgress 检查看板：没有占位符，交接记录不超过上限，写下的提交都存在。
func (c *checker) checkProgress(ctx context.Context) {
	d := c.find(progressDoc)
	if d == nil {
		return
	}
	all := tables(d.clean)
	inTable, inHandoff := map[int]bool{}, map[int]bool{} // 行号
	for _, t := range all {
		for n := t.first; n <= t.last; n++ {
			inTable[n] = true
		}
	}
	placeholder := placeholderFinder(c.cfg.placeholders)
	var commits []commit
	level := 0 // 所在交接一节的标题级别，0 表示不在
	for i, l := range d.clean {
		if title := trim(l.text); strings.HasPrefix(title, "#") {
			if n := len(title) - len(strings.TrimLeft(title, "#")); handoffRe.MatchString(title) {
				level = n
			} else if n <= level {
				level = 0
			}
		}
		inHandoff[i+1] = level > 0
		for _, m := range gitShowRe.FindAllStringSubmatchIndex(l.text, -1) {
			if before, _ := utf8.DecodeLastRuneInString(l.text[:m[0]]); !isWord(before) {
				commits = append(commits, commit{i + 1, l.text[m[2]:m[3]]})
			}
		}
		if inTable[i+1] {
			continue
		}
		if p := placeholder(gitSampleRe.ReplaceAllString(l.text, "")); p != "" {
			c.fail("placeholder", progressDoc, i+1, "还留着占位符“%s”；请先提交，再填上真实的短 SHA", p)
		}
	}
	rows := 0
	for _, t := range all {
		col := t.column("提交", "commit")
		if col >= 0 && inHandoff[t.first] {
			rows += len(t.rows)
		}
		for _, r := range t.rows {
			for i, cell := range r.cells {
				text := unmark(cell)
				if i != col && !alone(cell) {
					text = inlineCodeRe.ReplaceAllString(cell, "")
				}
				if p := placeholder(text); p != "" {
					c.fail("placeholder", progressDoc, r.line, "单元格里还留着占位符“%s”；请填上真实的短 SHA，没有就写 —", p)
					break
				}
			}
			for _, s := range tokenRe.FindAllString(linkRe.ReplaceAllString(r.cell(col), "$1"), -1) {
				if shaRe.MatchString(s) && !dateRe.MatchString(s) {
					commits = append(commits, commit{r.line, s})
				}
			}
		}
	}
	if limit := c.cfg.handoffRows; limit > 0 && rows > limit {
		c.fail("handoff-rows", progressDoc, 0, "交接记录有 %d 行，上限 %d；请移走最早的几行", rows, limit)
	}
	if c.cfg.verifySHAs {
		c.checkCommits(ctx, commits)
	}
}

// commit 是看板里写下的一个提交。
type commit struct {
	line int
	sha  string
}

// checkCommits 核对写下的提交都在本仓库里，每个只在首次出现处报告。浅克隆里没有早先的提交，不核对。
func (c *checker) checkCommits(ctx context.Context, commits []commit) {
	seen := map[string]bool{}
	commits = slices.DeleteFunc(commits, func(m commit) bool {
		again := seen[m.sha]
		seen[m.sha] = true
		return again
	})
	if len(commits) == 0 {
		return
	}
	answer, ok := c.git(ctx, isShallow, "")
	shallow := ""
	if len(answer) == 1 {
		shallow = trim(answer[0])
	}
	if !ok || shallow == "true" {
		return
	}
	if shallow != "false" {
		c.gitFailed(fmt.Errorf("查询是否为浅克隆，应答 true 或 false，得到 %q", answer))
		return
	}
	var input strings.Builder
	for _, m := range commits {
		input.WriteString(m.sha + "^{commit}\n")
	}
	found, ok := c.git(ctx, findObjects, input.String())
	if !ok {
		return
	}
	if len(found) != len(commits) {
		c.gitFailed(fmt.Errorf("查询 %d 个提交，只得到 %d 条结果", len(commits), len(found)))
		return
	}
	for i, m := range commits {
		if !strings.Contains(found[i], " commit ") {
			c.fail("unknown-commit", progressDoc, m.line, "本仓库里没有提交 %s；请先提交，再填上真实的短 SHA", m.sha)
		}
	}
}

// placeholderFinder 返回的函数找出文字里的首个占位符，没有时为空。纯英文数字的要整词出现，不分大小写；含中文的要原样出现。
func placeholderFinder(all []string) func(text string) string {
	hits := map[string]func(string) bool{}
	for _, p := range all {
		expr := `(?i)(` + dottedI.Replace(regexp.QuoteMeta(p)) + `)`
		switch {
		case strings.ContainsFunc(p, func(r rune) bool { return r > unicode.MaxASCII }):
			hits[p] = func(text string) bool { return strings.Contains(text, p) }
		case alphanumRe.MatchString(p):
			re := regexp.MustCompile(expr)
			hits[p] = func(text string) bool { return has(re, text) }
		default:
			hits[p] = regexp.MustCompile(expr).MatchString
		}
	}
	return func(text string) string {
		for _, p := range all {
			if p != "" && hits[p](text) {
				return p
			}
		}
		return ""
	}
}

// alone 判断单元格里是否只有一段文字或一段行内代码，两端的星号不算。
func alone(cell string) bool {
	s := strings.TrimFunc(cell, func(r rune) bool { return r == '*' || isSpace(r) })
	n := backticks(s)
	inner, closed := strings.CutSuffix(s[n:], s[:n])
	return closed && !strings.Contains(inner, "`")
}

// checkLifecycle 检查 docs/tasks/ 与 docs/specs/：结项的要移走，将来会移走的不写同级链接。
func (c *checker) checkLifecycle() {
	for _, dir := range migratableDir {
		for _, name := range c.walk("docs/" + dir) {
			if !strings.HasSuffix(name, ".md") || name == specsIndex {
				continue
			}
			d := c.doc(name)
			if d == nil {
				continue
			}
			status := ""
			if all := d.statuses(); len(all) > 0 {
				status = all[0]
			}
			if c.cfg.archivePlacement {
				switch {
				case dir == "tasks" && settled(specExplicitRe, status):
					c.fail("archived-task", name, 0, "任务单已归档，请原文移到 docs/archive/，并更新指向它的链接与 docs/TREE.md")
				case dir == "specs" && settled(specMergedRe, status):
					c.fail("merged-spec", name, 0, "增量 Spec 已合入，请把原文移到 docs/archive/，并更新指向它的链接与 docs/TREE.md")
				}
			}
			if c.cfg.siblingLinks && (dir == "tasks" || specDelta(status)) {
				c.checkSiblings(d, dir)
			}
		}
	}
}

// checkSiblings 检查文档没有只写文件名的同级链接：移到 docs/archive/ 后会断。
func (c *checker) checkSiblings(d *doc, dir string) {
	for _, l := range d.links() {
		p := l.path()
		for strings.HasPrefix(p, "./") {
			p = p[2:]
		}
		if !l.nested && !l.external() && !strings.Contains(p, "/") && strings.HasSuffix(p, ".md") {
			c.fail("sibling-link", d.path, l.line, "链接 %s 在文档移到 docs/archive/ 后会断，请写成 ../%s/%s", l.target, dir, p)
		}
	}
}

// checkIdeas 检查想法列表：编号不重复，状态在允许的范围内。
func (c *checker) checkIdeas() {
	var allowed []string
	for _, s := range c.cfg.ideaStatuses {
		if s = trim(s); s != "" {
			allowed = append(allowed, s)
		}
	}
	d := c.find(ideasDoc)
	if allowed == nil || d == nil {
		return
	}
	first := map[string]int{}
	for _, t := range tables(d.clean) {
		col := t.column("状态", "status")
		for _, r := range t.rows {
			id := unmark(r.cells[0])
			if col < 0 || !ideaRe.MatchString(id) {
				continue
			}
			key := strings.ToUpper(id)
			if n, again := first[key]; again {
				c.fail("idea-duplicate", ideasDoc, r.line, "编号 %s 已用在第 %d 行，请换一个", id, n)
			} else {
				first[key] = r.line
			}
			status := unmark(r.cell(col))
			if !slices.ContainsFunc(allowed, func(s string) bool { return lower(s) == lower(status) }) {
				c.fail("idea-status", ideasDoc, r.line, "%s 的状态“%s”不在允许范围内，可用：%s", id, clip(status), strings.Join(allowed, "、"))
			}
		}
	}
}

// checkTreeStatus 检查 docs/TREE.md 里 ADR 与 Spec 的状态与文档开头一致。
func (c *checker) checkTreeStatus() {
	tree := c.find(treeDoc)
	if !c.cfg.treeStatus || tree == nil {
		return
	}
	for _, t := range tables(tree.clean) {
		col := t.column("状态", "status")
		for _, r := range t.rows {
			if col < 0 || col >= len(r.cells) {
				continue
			}
			for _, m := range tickedRe.FindAllStringSubmatch(r.cells[0], -1) {
				name, archived := trim(m[1]), adrSuperseded
				switch {
				case !strings.HasSuffix(name, ".md"), name == adrIndex, name == specsIndex:
					continue
				case strings.HasPrefix(name, "docs/specs/"):
					archived = specArchived
				case !strings.HasPrefix(name, "docs/adr/"):
					continue
				}
				d := c.find(name)
				if d == nil {
					continue
				}
				switch marked := archived(r.cells[col]); {
				case marked == c.archived(d):
				case marked:
					c.fail("tree-status", treeDoc, r.line, "这里把 %s 写成“%s”，但它开头的状态仍是现行；请改成一致", name, clip(r.cells[col]))
				default:
					c.fail("tree-status", treeDoc, r.line, "%s 开头已写明归档或被取代，但这里写着“%s”；请改成一致", name, clip(r.cells[col]))
				}
			}
		}
	}
}
