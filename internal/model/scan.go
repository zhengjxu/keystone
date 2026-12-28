// Package model 只读扫描目标仓库，产出原文与元数据；不含 HTML 或标题大纲，也不依赖 net/http。
package model

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"syscall"

	"github.com/yuin/goldmark/parser"
)

// Section 是固定 9 项的工程栏目。
type Section string

const (
	Home  Section = "home"
	Core  Section = "core"
	Ideas Section = "ideas"
	Tasks Section = "tasks"
	Specs Section = "specs"
	Arch  Section = "arch"
	ADR   Section = "adr"
	Ops   Section = "ops"
	Cold  Section = "cold"
)

// Sections 是顶栏顺序，也是无 TREE.md 时的排序权重。
var Sections = []Section{Home, Core, Ideas, Tasks, Specs, Arch, ADR, Ops, Cold}

// Doc 是一篇受管 Markdown 文档。
type Doc struct {
	Path    string  // 仓内相对路径，以 / 分隔
	Raw     string  // 源文件原文
	Body    string  // 去掉 YAML Frontmatter 后的正文
	Title   string  // 纯文本标题
	Summary string  // TREE.md 中的检索摘要，纯文本
	Section Section // 所属栏目；被取代的 ADR 仍属 ADR，同时 Cold 为 true
	Cold    bool
	Number  string // ADR 四位编号，其余为空
	Date    string // ADR 日期

	head, tree Status             // 文件头状态、TREE.md 状态列
	order      int                // TREE.md 出现次序
	refs       []parser.Reference // 引用式链接定义
	lines      []line             // 正文各行
}

// StatusIn 返回文档在指定栏目中展示的状态：归档页优先 TREE.md 状态列，其余优先文件头。
func (d *Doc) StatusIn(s Section) Status {
	order := []Status{d.head, d.tree}
	if s == Cold {
		slices.Reverse(order)
	}
	for _, st := range order {
		if st.Label != "" {
			return st
		}
	}
	return Status{Label: "—", Tone: None}
}

// Site 是一次扫描的完整结果。
type Site struct {
	Name    string
	Version string // 可能为空
	Docs    []*Doc // TREE.md 次序在前，未登记的按栏目权重与路径排在其后
	Cockpit Cockpit

	byPath map[string]*Doc
}

// Doc 按仓内相对路径取文档，不存在时返回 nil。
func (s *Site) Doc(name string) *Doc { return s.byPath[name] }

// In 返回栏目内的文档。ADR 按编号新的在前、未编号的随后，不含单列入口的索引页；驾驶舱固定以 PROGRESS、TREE、README 开头。
func (s *Site) In(sec Section) []*Doc {
	var out []*Doc
	for _, d := range s.Docs {
		if sec == Cold && d.Cold || d.Section == sec && d.Path != adrIndexPath {
			out = append(out, d)
		}
	}
	switch sec {
	case ADR:
		slices.SortStableFunc(out, func(a, b *Doc) int { return cmp.Compare(b.Number, a.Number) })
	case Home:
		front := []string{"README.md", treePath, progressPath}
		slices.SortStableFunc(out, func(a, b *Doc) int {
			return cmp.Compare(slices.Index(front, b.Path), slices.Index(front, a.Path))
		})
	}
	return out
}

// Decisions 返回带编号的决策，新的在前。
func (s *Site) Decisions() []*Doc {
	return slices.DeleteFunc(s.In(ADR), func(d *Doc) bool { return d.Number == "" })
}

// IdeaStatuses 逐行返回想法台账（「想法」与「状态」各占一列的表格）的状态；没有台账时为 nil。
func (s *Site) IdeaStatuses() []Status {
	ideas := s.Doc("docs/IDEAS.md")
	if ideas == nil {
		return nil
	}
	var out []Status
	for _, t := range ideas.tables(ideas.lines) {
		if status := t.columnBeside("状态", "想法"); status >= 0 {
			for _, row := range t.Rows {
				out = append(out, ideas.cellStatus(row[status]))
			}
		}
	}
	return out
}

// ClosedTasks 返回已结项任务：docs/archive/ 中状态不含 Spec 且文件名不以 -spec.md 结尾的文档。
func (s *Site) ClosedTasks() []*Doc {
	var out []*Doc
	for _, d := range s.Docs {
		if strings.HasPrefix(d.Path, "docs/archive/") && !strings.HasSuffix(d.Path, "-spec.md") &&
			!strings.Contains(d.head.text+d.tree.text, "Spec") {
			out = append(out, d)
		}
	}
	return out
}

const (
	progressPath = "docs/PROGRESS.md"
	treePath     = "docs/TREE.md"
	adrIndexPath = "docs/adr/README.md"
)

// Scan 只读扫描 AGENTS.md、README.md 与 docs/**。
func Scan(root *os.Root, repoName string) (*Site, error) {
	site := &Site{Name: repoName, byPath: map[string]*Doc{}}
	fsys := root.FS()
	err := walk(root, func(name string, _ fs.FileInfo) error {
		if path.Ext(name) != ".md" {
			return nil
		}
		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			return err
		}
		d := newDoc(name, strings.ToValidUTF8(string(raw), "\uFFFD"))
		site.Docs = append(site.Docs, d)
		site.byPath[name] = d
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("扫描仓库失败: %w", err)
	}
	if readme := site.Doc("README.md"); readme != nil {
		if h1 := readme.firstHeading(1); h1 != "" {
			site.Name = h1
		}
	}
	site.readTree()
	site.readADRDates()
	site.sort()
	if progress := site.Doc(progressPath); progress != nil {
		site.Cockpit = readCockpit(progress)
	}
	site.Version = site.version()
	return site, nil
}

// Snapshot 返回扫描范围内全部文件的元信息指纹，供轮询判断是否有改动。
func Snapshot(root *os.Root) (string, error) {
	var b strings.Builder
	err := walk(root, func(name string, info fs.FileInfo) error {
		fmt.Fprintf(&b, "%s\x00%d\x00%d\x00%o\n", name, info.Size(), info.ModTime().UnixNano(), info.Mode())
		return nil
	})
	return b.String(), err
}

// walk 依次访问扫描范围内的普通文件：根目录只看 AGENTS.md 与 README.md，docs/ 递归。
func walk(root *os.Root, visit func(string, fs.FileInfo) error) error {
	file := func(name string) error {
		info, err := stat(root, name)
		if err != nil || info == nil || !info.Mode().IsRegular() {
			return err
		}
		return visit(name, info)
	}
	for _, name := range []string{"AGENTS.md", "README.md"} {
		if err := file(name); err != nil {
			return err
		}
	}
	if docs, err := stat(root, "docs"); err != nil || docs == nil {
		return err
	}
	return fs.WalkDir(root.FS(), "docs", func(name string, d fs.DirEntry, err error) error {
		switch {
		case errors.Is(err, fs.ErrNotExist): // 遍历途中被删除
			return nil
		case err != nil:
			return err
		case !d.IsDir():
			return file(name)
		case name != "docs" && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules"):
			return fs.SkipDir
		}
		return nil
	})
}

// stat 对确认不存在的文件与指向仓外的软链返回 nil；权限与 I/O 错误照常上报，不能当作文件不存在。
func stat(root *os.Root, name string) (fs.FileInfo, error) {
	info, err := root.Stat(name)
	if Missing(err) || Outside(root, err) {
		return nil, nil
	}
	return info, err
}

// Missing 判断 err 是否说明该路径确实不存在：没有这个文件、上级不是目录、软链成环，或名称本身不合法。
func Missing(err error) bool {
	return slices.ContainsFunc([]error{fs.ErrNotExist, syscall.ENOTDIR, syscall.ELOOP, syscall.ENAMETOOLONG, syscall.EINVAL},
		func(absent error) bool { return errors.Is(err, absent) })
}

// Outside 判断 err 是否为 os.Root 拒绝越出仓库的访问。os 没有导出这个错误，用一次必然越界的访问取得它。
func Outside(root *os.Root, err error) bool {
	_, probe := root.Stat("..")
	var refused *fs.PathError
	return errors.As(probe, &refused) && !errors.Is(probe, fs.ErrClosed) && errors.Is(err, refused.Err)
}

var (
	adrNumberRe = regexp.MustCompile(`^docs/adr/(?:[Aa][Dd][Rr]-)?(\d{4})-`)
	coldDirRe   = regexp.MustCompile(`^docs/(archive|research|product-research|references)/`)
	dateRe      = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)
	dateLineRe  = regexp.MustCompile(`^[>\s]*(?:[-*+]\s+)?\**日期\**\s*[：:]\**\s*(\d{4}-\d{2}-\d{2})`)
	versionRe   = regexp.MustCompile(`v\d+(?:\.\d+)+`)
	treeFileRe  = regexp.MustCompile("`([^`]+\\.md)`|\\]\\(([^)#]+\\.md)")
)

func newDoc(name, raw string) *Doc {
	d := &Doc{Path: name, Raw: raw, order: -1}
	d.Title, d.Body = splitFrontmatter(raw)
	d.analyze()
	for _, level := range []int{1, 0} {
		if d.Title == "" {
			d.Title = d.firstHeading(level)
		}
	}
	if d.Title == "" {
		d.Title = strings.TrimSuffix(path.Base(name), ".md")
	}
	d.Cold = coldDirRe.MatchString(name)
	for i, l := range d.lines {
		if i == 12 {
			break
		}
		if l.code {
			continue
		}
		if value, ok := statusValue(l.text); ok && d.head.Label == "" {
			d.head = parseStatus(d.plain(value))
			d.Cold = d.Cold || coldStatusRe.MatchString(value)
		}
		if m := dateLineRe.FindStringSubmatch(l.text); m != nil && d.Date == "" {
			d.Date = m[1]
		}
	}
	if m := adrNumberRe.FindStringSubmatch(name); m != nil {
		d.Number = m[1]
	} else {
		d.Date = ""
	}
	d.Section = sectionOf(name, d.Cold)
	return d
}

func sectionOf(name string, cold bool) Section {
	switch {
	case strings.HasPrefix(name, "docs/adr/"):
		return ADR
	case cold:
		return Cold
	case name == "AGENTS.md", name == "docs/CORE.md":
		return Core
	case name == "docs/IDEAS.md":
		return Ideas
	case name == "docs/ARCHITECTURE.md", name == "docs/INTERFACE_CONTRACTS.md":
		return Arch
	case strings.HasPrefix(name, "docs/tasks/"):
		return Tasks
	case strings.HasPrefix(name, "docs/specs/"):
		return Specs
	case strings.HasPrefix(name, "docs/runbook/"):
		return Ops
	}
	return Home
}

// readTree 从 TREE.md 的表格取次序、状态与摘要；摘要是状态列以外的末列。
func (s *Site) readTree() {
	tree := s.Doc(treePath)
	if tree == nil {
		return
	}
	order := 0
	for _, t := range tree.tables(tree.lines) {
		status := t.column("状态")
		summary := t.lastExcept(status)
		for _, row := range t.Rows {
			m := treeFileRe.FindStringSubmatch(row[0])
			if m == nil {
				continue
			}
			name := m[1] + m[2]
			d := cmp.Or(s.Doc(name), s.Doc(path.Join("docs", name)))
			if d == nil || d.order >= 0 {
				continue
			}
			d.order = order
			order++
			if summary > 0 {
				d.Summary = tree.plain(row[summary])
			}
			if status > 0 {
				d.tree = parseStatus(tree.plain(row[status]))
			}
		}
	}
}

// readADRDates 为头部没有日期的 ADR 从索引表补日期。
func (s *Site) readADRDates() {
	index := s.Doc(adrIndexPath)
	if index == nil {
		return
	}
	for _, t := range index.tables(index.lines) {
		date := t.column("日期")
		if date < 0 {
			continue
		}
		for _, row := range t.Rows {
			m := treeFileRe.FindStringSubmatch(row[0])
			if m == nil {
				continue
			}
			if d := s.Doc(path.Join("docs/adr", m[1]+m[2])); d != nil && d.Number != "" && d.Date == "" {
				d.Date = dateRe.FindString(row[date])
			}
		}
	}
}

func (s *Site) sort() {
	slices.SortFunc(s.Docs, func(a, b *Doc) int {
		if (a.order < 0) != (b.order < 0) {
			return cmp.Compare(b.order, a.order)
		}
		return cmp.Or(
			cmp.Compare(a.order, b.order),
			cmp.Compare(slices.Index(Sections, a.Section), slices.Index(Sections, b.Section)),
			cmp.Compare(a.Path, b.Path),
		)
	})
}

func (s *Site) version() string {
	for _, from := range []struct{ path, mark string }{{treePath, "当前现行最新版本"}, {progressPath, "当前版本"}} {
		if d := s.Doc(from.path); d != nil {
			for _, l := range d.lines {
				if v := versionRe.FindString(l.text); v != "" && !l.code && strings.Contains(l.text, from.mark) {
					return v
				}
			}
		}
	}
	return ""
}
