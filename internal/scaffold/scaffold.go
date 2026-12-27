// Package scaffold 为目标仓库生成工程记忆骨架：受管文档、.gitignore 与两个指向 AGENTS.md 的软链。
package scaffold

import (
	"cmp"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	entryDoc = "AGENTS.md"
	ignore   = ".gitignore"
	specsDir = "docs/specs"
	baseline = specsDir + "/baseline.md" // 基线 Spec 的模板名，生成时换成带版本与项目名的文件名
)

var (
	//go:embed templates
	templates embed.FS

	files = []string{
		entryDoc, "README.md", ignore, "docs/CORE.md", "docs/PROGRESS.md", "docs/TREE.md", "docs/IDEAS.md", "docs/INTERFACE_CONTRACTS.md",
		"docs/ARCHITECTURE.md", "docs/adr/README.md", specsDir + "/README.md", baseline, "docs/runbook/acceptance.md",
	}
	links = []string{"CLAUDE.md", "GEMINI.md"}

	versionRe = regexp.MustCompile(`^v[0-9]+\.[0-9]+(?:\.[0-9]+)?$`)
	// 能用反引号登记到 docs/TREE.md 的文件名，与 check 的规则一致；含有 samples 的会被当成示意写法。
	listableRe = regexp.MustCompile(`^[\p{L}\p{N}_.+@~()（）·-]+\.md$`)
	samples    = []string{"...", "X.Y", "NNNN"}
)

// ErrOption 表示参数不合要求；Init 的其他错误是现场有冲突或写入失败。
var ErrOption = errors.New("参数有误")

// Options 是生成骨架的参数。
type Options struct {
	Name    string // 项目名，为空时用仓库的目录名
	Version string // 初始版本，为空时用 v0.1
	Force   bool   // 覆盖已有的骨架文档；CLAUDE.md、GEMINI.md、.gitignore 与已有的 Spec 除外
	Date    string // 初始化日期，为空时用当天
}

// Result 按顺序列出各文件的去向；中途出错时，前三项是已经完成的部分。
type Result struct {
	Created, Overwritten, Skipped []string
	Incomplete                    []string // 写到一半失败，内容可能不完整
}

// Init 在 root 里生成骨架。先整体检查，有任何冲突都不写入。
func Init(root *os.Root, opt Options) (Result, error) {
	dir, err := filepath.Abs(root.Name())
	if err == nil {
		dir, err = filepath.EvalSymlinks(dir)
	}
	if err != nil {
		return Result{}, err
	}
	if err := opt.complete(filepath.Base(dir)); err != nil {
		return Result{}, err
	}
	p := &plan{root: root, dir: dir}
	if err := p.prepare(opt); err != nil {
		return Result{}, err
	}
	return p.write()
}

// complete 补上默认值并检查各参数。
func (o *Options) complete(dirName string) error {
	hint := ""
	if o.Name == "" {
		o.Name, hint = dirName, "；这是仓库的目录名，请用 --name 另外指定"
	}
	o.Version = cmp.Or(o.Version, "v0.1")
	o.Date = cmp.Or(o.Date, time.Now().Format(time.DateOnly))
	bad := func(r rune) bool {
		return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || strings.ContainsRune("`|<>[]{}\\*#", r)
	}
	name := o.Name
	o.Name = strings.TrimSpace(name)
	if len(name) > 120 || o.Name == "" || !utf8.ValidString(name) || strings.ContainsFunc(name, bad) {
		return fmt.Errorf("%w: 项目名 %q 不可用，应为 1 到 120 字节，不含换行、控制字符与 ` | < > [ ] { } \\ * #%s", ErrOption, name, hint)
	}
	if !versionRe.MatchString(o.Version) || len(o.Version) > 32 { // 太长时 Spec 的文件名会超出系统上限
		return fmt.Errorf("%w: 版本 %q 应写成 v0.1 或 v0.1.0 的形式，不超过 32 字节", ErrOption, o.Version)
	}
	if _, err := time.Parse(time.DateOnly, o.Date); err != nil {
		return fmt.Errorf("%w: 日期 %q 应写成 2006-01-02 的形式", ErrOption, o.Date)
	}
	return nil
}

// slug 把项目名变成文件名的一部分：只留小写字母与数字，其余连成一个短横。
func slug(name string) string {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	return cmp.Or(strings.Join(words, "-"), "project")
}

// item 是骨架里的一项。
type item struct {
	path string
	keep bool        // 保持原样
	link bool        // 是软链
	was  fs.FileInfo // 原有的文件；为 nil 时新建
	text []byte
}

// plan 是一次生成：在目录 root（真实路径 dir）里依次写入 items。
type plan struct {
	root      *os.Root
	dir       string
	items     []item
	conflicts []string
}

func (p *plan) object(err error) {
	if !slices.Contains(p.conflicts, err.Error()) {
		p.conflicts = append(p.conflicts, err.Error())
	}
}

// prepare 检查现场并备好全部内容，只读不写；有冲突时一次列全。
func (p *plan) prepare(opt Options) error {
	spec := p.spec(opt)
	fill := strings.NewReplacer("{{NAME}}", opt.Name, "{{VERSION}}", opt.Version, "{{DATE}}", opt.Date,
		"{{SPEC}}", spec, "{{SPEC_LINK}}", strings.NewReplacer("(", "%28", ")", "%29").Replace(spec))
	for _, name := range files {
		it := item{path: name}
		if name == baseline {
			it.path = specsDir + "/" + spec
		}
		info, err := p.look(it.path)
		if err != nil {
			p.object(err)
		} else if info != nil && !info.Mode().IsRegular() {
			p.object(fmt.Errorf("%s 已存在，但不是普通文件；请先移走", it.path))
		}
		it.was = info
		it.keep = info != nil && (!opt.Force || name == ignore || name == baseline)
		text, err := templates.ReadFile("templates/" + strings.TrimPrefix(name, ".") + ".tmpl")
		if err != nil {
			return err
		}
		it.text = []byte(fill.Replace(string(text)))
		p.items = append(p.items, it)
	}
	for _, name := range links {
		info, err := p.look(name)
		if err == nil && info != nil {
			err = p.checkLink(name, info)
		}
		if err != nil {
			p.object(err)
		}
		p.items = append(p.items, item{path: name, link: true, keep: info != nil, was: info})
	}
	for _, it := range p.items {
		if it.was != nil && it.was.Mode().IsRegular() && !it.keep && (shared(it.was) || slices.ContainsFunc(p.items, func(other item) bool {
			return other.path != it.path && other.was != nil && os.SameFile(other.was, it.was)
		})) {
			p.object(fmt.Errorf("%s 与别的文件是硬链接，覆盖它会一并改掉那个文件；请先换成独立的副本", it.path))
		}
	}
	if n := len(p.conflicts); n > 0 {
		return fmt.Errorf("有 %d 处冲突，没有写入任何文件：\n  %s", n, strings.Join(p.conflicts, "\n  "))
	}
	return nil
}

// shared 判断文件是不是还有别的名字，也就是有硬链接。Windows 的文件信息里没有这个数，只能靠 os.SameFile 逐个比对。
func shared(info fs.FileInfo) bool {
	stat := reflect.Indirect(reflect.ValueOf(info.Sys()))
	if stat.Kind() != reflect.Struct {
		return false
	}
	names := stat.FieldByName("Nlink")
	return names.CanUint() && names.Uint() > 1
}

// spec 返回基线 Spec 的文件名。仓库里已有 Spec 时用已有的，不再生成，各文档的链接也指向它；已有的都没法登记时算作冲突。
func (p *plan) spec(opt Options) string {
	name := opt.Version + "-" + slug(opt.Name) + "-spec.md"
	mine, err := p.look(specsDir + "/" + name)
	if err != nil || mine != nil && !mine.Mode().IsRegular() {
		return name // 由 prepare 报告冲突
	}
	entries, err := fs.ReadDir(p.root.FS(), specsDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		p.object(fmt.Errorf("无法查看 %s: %w", specsDir, err))
	}
	if mine != nil { // 就用这一份。磁盘不分大小写时，它的真名可能与 name 不同，以目录里列出的为准
		entries = slices.DeleteFunc(entries, func(e fs.DirEntry) bool {
			info, err := p.look(specsDir + "/" + e.Name())
			return err != nil || !os.SameFile(info, mine)
		})
	}
	var unusable []error
	for _, e := range entries {
		old := e.Name()
		switch {
		case e.IsDir(), !strings.EqualFold(path.Ext(old), ".md"), strings.EqualFold(old, "README.md"):
		case !e.Type().IsRegular():
			unusable = append(unusable, fmt.Errorf("%s/%s 不是普通文件，不能当作已有的 Spec；请先移走", specsDir, old))
		case !listableRe.MatchString(old) || slices.ContainsFunc(samples, func(s string) bool { return strings.Contains(old, s) }):
			unusable = append(unusable, fmt.Errorf("%s/%s 的文件名没法登记到 docs/TREE.md；请改成以小写 .md 结尾，只用文字、数字与 _ . + @ ~ ( ) -，且不含 %s", specsDir, old, strings.Join(samples, "、")))
		default:
			return old
		}
	}
	for _, err := range unusable {
		p.object(err)
	}
	return name
}

// look 查看 name 处现有的东西，不跟随软链；没有时为 nil。它的上级目录必须是真正的目录。
func (p *plan) look(name string) (fs.FileInfo, error) {
	for i, r := range name + "/" {
		if r != '/' {
			continue
		}
		info, err := p.root.Lstat(name[:i])
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil, nil
		case err != nil:
			return nil, fmt.Errorf("无法查看 %s: %w", name[:i], err)
		case i == len(name):
			return info, nil
		case !info.IsDir():
			return nil, fmt.Errorf("%s 已存在，但不是真正的目录；请先移走", name[:i])
		}
	}
	return nil, nil
}

// checkLink 确认已有的 name 就是指向 AGENTS.md 的软链。它若是普通文件，里面可能有别人写的内容，任何时候都不覆盖。
func (p *plan) checkLink(name string, info fs.FileInfo) error {
	if info.Mode().IsRegular() {
		return fmt.Errorf("%s 是普通文件，加 --force 也不会覆盖；请先把内容并入 AGENTS.md，再移走它", name)
	}
	if info.Mode()&fs.ModeSymlink == 0 {
		return fmt.Errorf("%s 已存在，但不是指向 AGENTS.md 的软链；请先移走", name)
	}
	if target, err := os.Readlink(filepath.Join(p.dir, name)); err != nil {
		return err
	} else if target != entryDoc {
		return fmt.Errorf("%s 是指向 %s 的软链，应指向 AGENTS.md；请先移走", name, target)
	}
	return nil
}
