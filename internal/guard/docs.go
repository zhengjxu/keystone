package guard

import (
	"cmp"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const treeDoc = "docs/TREE.md"

var (
	tickedRe    = regexp.MustCompile("`([^`\n]+)`")
	pathTokenRe = regexp.MustCompile(`^[` + words + `./+@~()（）·-]+$`)
	// 含有这些字样的是示意写法，不算登记。
	sampleMarks = []string{"<", ">", "*", "…", "...", "X.Y", "NNNN"}
)

// checkTree 双向核对 docs/TREE.md：登记的都存在，存在的都登记。
func (c *checker) checkTree() {
	if !c.isRealDir("docs") || !c.isFile(treeDoc) {
		c.fail("tree-missing", treeDoc, 0, "缺少全仓索引，请新建并登记全部文档、脚本与源码目录；docs/ 本身不能是软链")
		return
	}
	tree := c.doc(treeDoc)
	if tree == nil {
		return
	}
	var tops []string // 根目录下受管的目录
	for _, e := range c.entries {
		if !c.skipDir(e.Name()) && c.isDir(e.Name()) {
			tops = append(tops, e.Name())
		}
	}
	listed := c.listed(tree, tops)
	for _, name := range listed {
		if !c.exists(strings.TrimRight(name, "/")) {
			c.fail("tree-stale", name, 0, "登记在 docs/TREE.md，但不存在或无法访问；请删除或更正那一条")
		}
	}

	var files []string
	for _, e := range c.entries {
		if slices.Contains(append([]string{"README.md", entryDoc, ".gitignore", configName}, c.cfg.harnessLinks...), e.Name()) {
			files = append(files, e.Name())
		}
	}
	for _, name := range c.walk("docs") {
		if strings.HasSuffix(name, ".md") {
			files = append(files, name)
		}
	}
	for _, dir := range c.cfg.treeDirs {
		if slices.Contains(tops, dir) {
			files = append(files, c.walk(dir)...)
		}
	}
	slices.Sort(files)
	for _, name := range slices.Compact(files) {
		if !slices.Contains(listed, name) {
			c.fail("tree-unlisted", name, 0, "没有登记到 docs/TREE.md，请补上路径、状态与一句话摘要")
		}
	}

	var dirs []string
	if c.isDir("docs/ui") {
		dirs = append(dirs, "docs/ui")
	}
	for _, src := range c.cfg.sourceRoots {
		if !slices.Contains(tops, src) {
			continue
		}
		dirs = append(dirs, src)
		for _, sub := range c.dirs(src) {
			dirs = append(dirs, src+"/"+sub)
			if slices.Contains(c.cfg.twoLevelRoots, src) {
				for _, leaf := range c.dirs(src + "/" + sub) {
					dirs = append(dirs, src+"/"+sub+"/"+leaf)
				}
			}
		}
	}
	slices.Sort(dirs)
	for _, name := range slices.Compact(dirs) {
		if !slices.Contains(listed, name) && !slices.Contains(listed, name+"/") {
			c.fail("tree-unlisted-dir", name, 0, "目录没有登记到 docs/TREE.md，请补上职责说明")
		}
	}
}

// exists 判断登记的 name 在仓内是否存在，不去仓外查；name 本身是通到仓外的软链时，软链在就算。
func (c *checker) exists(name string) bool {
	parts := slices.DeleteFunc(strings.Split(name, "/"), func(s string) bool { return s == "" || s == "." }) // 与 Python 的 Path 一样
	_, err := c.stat(strings.Join(parts, "/"))
	if err != errOutside {
		return err == nil
	}
	last := len(parts) - 1
	dir, err := c.real(strings.Join(parts[:last], "/"))
	if err != nil {
		return false // 上级目录已在仓外
	}
	info, err := c.root.Lstat(path.Join(dir, parts[last]))
	return err == nil && info.Mode()&fs.ModeSymlink != 0
}

// listed 返回 TREE.md 里用反引号登记的路径，已排序去重。
func (c *checker) listed(tree *doc, tops []string) (names []string) {
	tops = slices.Concat(tops, c.cfg.sourceRoots, c.cfg.treeDirs, []string{"docs", ".agents", ".claude"})
	for _, l := range tree.clean {
		for _, m := range tickedRe.FindAllStringSubmatch(l.text, -1) {
			name := trim(m[1])
			if name == "" || strings.ContainsFunc(name, isSpace) || slices.ContainsFunc(sampleMarks, func(mark string) bool { return strings.Contains(name, mark) }) {
				continue
			}
			top, _, nested := strings.Cut(name, "/")
			if slices.Contains(c.cfg.rootFiles, name) ||
				nested && !strings.Contains(name, "//") && slices.Contains(tops, top) && pathTokenRe.MatchString(name) {
				names = append(names, name)
			}
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// checkDocs 逐篇检查链接、篇幅与不该出现的内容。
func (c *checker) checkDocs() {
	var names, specs []string
	for _, name := range []string{entryDoc, "README.md"} {
		if c.isFile(name) {
			names = append(names, name)
		}
	}
	for _, name := range c.walk("docs") {
		if strings.HasSuffix(name, ".md") {
			names = append(names, name)
		}
	}
	for _, name := range names {
		d := c.doc(name)
		if d == nil {
			continue
		}
		c.checkLinks(d)
		archived := c.archived(d)
		if !archived {
			c.checkBanned(d)
		}
		switch {
		case name == "README.md":
			c.checkBudget(d, c.cfg.readme, "README 只做简介与导航，逐个文件的说明放 docs/TREE.md")
			c.checkReadmeLinks(d)
		case name == entryDoc:
			c.checkBudget(d, c.cfg.agents, "只留契约指引与无法自动检查的判断，能写成测试或脚本的规则移过去")
		case name == "docs/CORE.md":
			c.checkBudget(d, c.cfg.core, "只写使命、原则与非目标；架构移到 docs/ARCHITECTURE.md，细节移到 docs/specs/")
		case name == progressDoc:
			c.checkBudget(d, c.cfg.progress, "把已完成的里程碑原文移到 docs/archive/，在总览表折成一行")
			c.checkLineBytes(d, c.cfg.progressLineBytes, "请拆成多行，或把明细移到 docs/tasks/、docs/archive/")
		case name == "docs/INTERFACE_CONTRACTS.md":
			c.checkLineBytes(d, c.cfg.contractsLineBytes, "不要把多段变更说明塞进一行，历史交给 git")
			c.checkContracts(d)
		case strings.HasPrefix(name, "docs/adr/") && name != adrIndex && !archived:
			if limit := c.cfg.adrBytes; limit > 0 && len(d.text) > limit {
				c.fail("adr-size", name, 0, "现行 ADR 有 %d 字节，上限 %d；只留背景、决策、否决方案与后果", len(d.text), limit)
			}
		case strings.HasPrefix(name, "docs/specs/") && name != specsIndex && !archived:
			specs = append(specs, name)
		}
	}
	if limit := c.cfg.maxSpecs; limit > 0 && len(specs) > limit {
		c.warn("active-specs", "docs/specs", "有 %d 份现行 Spec，超过 %d 份：%s；请把已验收的增量合入基线，原文移到 docs/archive/", len(specs), limit, strings.Join(specs, "、"))
	}
}

func (c *checker) checkLinks(d *doc) {
	for _, l := range d.links() {
		if p := l.path(); !l.external() && p != "" && !c.linkExists(d, p) {
			c.fail("broken-link", d.path, l.line, "链接 %s 的目标不存在或无法访问，请更正路径", l.target)
		}
	}
}

// linkExists 判断文档 d 里的链接目标是否存在。目标可以在仓库外，但只查有没有，不打开。
func (c *checker) linkExists(d *doc, target string) bool {
	real, err := c.resolve(d, target)
	if err == nil {
		_, err = os.Stat(real)
	}
	return err == nil
}

// resolve 返回文档 d 里的链接目标的真实路径，不要求它存在；软链成环时失败。
func (c *checker) resolve(d *doc, target string) (string, error) {
	if !strings.HasPrefix(target, "/") {
		target = c.dir + "/" + path.Dir(d.path) + "/" + target
	}
	return realPath("", "/", target, map[string]string{})
}

// target 返回文档 d 里的链接 l 指向的仓内路径，已跟随软链，不要求它存在；外链、页内锚点与仓外的为空。
func (c *checker) target(d *doc, l link) string {
	p := l.path()
	if l.external() || p == "" {
		return ""
	}
	real, _ := c.resolve(d, p) // 软链成环时为空
	name, inside := strings.CutPrefix(filepath.ToSlash(real), filepath.ToSlash(c.dir)+"/")
	if !inside {
		return ""
	}
	return name
}

func (c *checker) checkBanned(d *doc) {
	for _, b := range c.cfg.banned {
		if b.re.MatchString(d.text) {
			c.fail("banned-pattern", d.path, 0, "现行文档不许出现 %s：%s", b.re, cmp.Or(b.reason, "说法已过时"))
		}
	}
}

// checkBudget 检查行数与字节数。advice 说明超出后该怎么办。
func (c *checker) checkBudget(d *doc, b budget, advice string) {
	over, near := false, false
	var used []string
	for _, u := range []struct {
		n, limit int
		unit     string
	}{{len(d.lines), b.lines, "行"}, {len(d.text), b.bytes, "字节"}} {
		if u.limit <= 0 {
			continue
		}
		if u.n > u.limit {
			over = true
			c.fail("budget", d.path, 0, "有 %d %s，上限 %d；%s", u.n, u.unit, u.limit, advice)
		}
		near = near || u.n >= int(float64(u.limit)*b.warn)
		used = append(used, fmt.Sprintf("%d/%d %s", u.n, u.limit, u.unit))
	}
	if near && !over && 0 < b.warn && b.warn < 1 {
		c.warn("budget", d.path, "篇幅已接近上限（%s）；%s", strings.Join(used, "，"), advice)
	}
}

func (c *checker) checkLineBytes(d *doc, limit int, advice string) {
	for i, l := range d.lines {
		if limit > 0 && len(l) > limit {
			c.fail("line-bytes", d.path, i+1, "这一行有 %d 字节，上限 %d；%s", len(l), limit, advice)
		}
	}
}

func (c *checker) checkReadmeLinks(d *doc) {
	for _, l := range d.links() {
		target := c.target(d, l)
		if !l.nested && slices.ContainsFunc(c.cfg.readmeBanned, func(p string) bool { return strings.HasPrefix(target, asDir(p)) }) {
			c.fail("readme-link", d.path, l.line, "README 不直接链接 %s；请登记到 docs/TREE.md，README 只链接 docs/TREE.md", target)
		}
	}
}

// checkContracts 检查契约文档没有抄录源码，也没有变更台账。
func (c *checker) checkContracts(d *doc) {
	var f fence
	for i, l := range d.lines {
		text := trim(l)
		switch inside, edge := f.next(l); {
		case edge:
		case inside:
			if slices.ContainsFunc(c.cfg.contractsCode, func(re *regexp.Regexp) bool { return re.MatchString(l) }) {
				c.fail("contracts-code", d.path, i+1, "抄录了源码或建表语句（%s）；请改为写明权威源码的路径", clip(text))
			}
		case strings.HasPrefix(text, "#"):
			title := bareHeading(text)
			if slices.ContainsFunc(c.cfg.contractsHeadings, func(h string) bool { return bareHeading(h) != "" && strings.Contains(title, bareHeading(h)) }) {
				c.fail("contracts-heading", d.path, i+1, "标题“%s”是变更台账；请直接更新现行条款，历史交给 git", clip(text))
			}
		}
	}
}

func bareHeading(s string) string { return lower(trim(strings.TrimLeft(s, "#"))) }
