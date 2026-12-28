// Package guard 只读检查仓库是否守住文档契约：目录布局、TREE.md 双向同步、断链、篇幅预算，以及各处状态是否一致。
// 规则与 scripts/check-docs-and-layout.py（0ca0b64d 版）逐条对应，有意的差异见 docs/specs/v0.1-context-infra-spec.md F5 及 docs/archive/v0.1-m3-check-init-spec.md §4。
package guard

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// Finding 是一条违规或提醒。
type Finding struct {
	Rule    string // 规则名
	Path    string // 仓内相对路径
	Line    int    // 从 1 起；0 表示整个文件或目录
	Message string // 原因与改法
}

// Report 是一次检查的结果。
type Report struct{ Errors, Warnings []Finding }

// Check 检查 root 下的仓库，不写入任何内容。返回错误表示检查没能完成，此时结果不可用。
func Check(ctx context.Context, root *os.Root, cfg Config) (Report, error) {
	dir, err := locate(root)
	if err != nil {
		return Report{}, err
	}
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return Report{}, fmt.Errorf("读取仓库根目录失败: %w", err)
	}
	c := &checker{root: root, dir: dir, cfg: cfg, entries: entries, docs: map[string]*doc{}, walked: map[string][]string{}}
	c.checkHarness()
	c.checkLayout(ctx)
	c.checkTree()
	c.checkDocs()
	c.checkADRs()
	c.checkProgress(ctx)
	c.checkLifecycle()
	c.checkIdeas()
	c.checkTreeStatus()
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	return c.Report, nil
}

// locate 返回 root 所指目录的真实路径，供 git 与读取软链使用；路径上已不是当初打开的目录时报错。
func locate(root *os.Root) (string, error) {
	name, err := absolute(root.Name())
	if err != nil {
		return "", err
	}
	dir, _ := filepath.EvalSymlinks(name)
	opened, _ := root.Stat(".")
	found, _ := os.Stat(dir)
	if !os.SameFile(opened, found) {
		return "", fmt.Errorf("仓库目录 %s 无法访问，或已被移走、替换，请重试", root.Name())
	}
	return dir, nil
}

// absolute 把相对路径接在当前目录后面。不能用 filepath.Abs：它按文字消去 ..，跟在软链后面时会指到别处。
func absolute(name string) (string, error) {
	if filepath.IsAbs(name) {
		return name, nil
	}
	wd, err := os.Getwd()
	return wd + "/" + name, err
}

var (
	errOutside = errors.New("软链指向仓库外或用了绝对路径")
	errLoop    = errors.New("软链成环")
	errNotDir  = errors.New("路径中间有一段不是目录")
)

// realPath 从 dir 出发逐段解析 p：遇到软链先跟过去，再处理后面的 ..；软链成环时返回 errLoop。只看元信息。
// top 为空时与 Python 的 resolve() 一样不要求路径存在，“还没有的目录/..” 照样算数。
// top 不为空时与系统一样，走不通就停下；在那之前只要离开 top 或用到绝对路径，就返回 errOutside。
// seen 记下各软链的去处，还在解析的为空。
func realPath(top, dir, p string, seen map[string]string) (string, error) {
	if vol := filepath.VolumeName(p); filepath.IsAbs(p) {
		if top != "" {
			return "", errOutside
		}
		dir, p = vol+"/", p[len(vol):]
	}
	for _, name := range strings.Split(filepath.ToSlash(p), "/") {
		if top != "" { // 末尾的 / 与 /. 也要求前面是目录
			if info, err := os.Lstat(dir); err != nil {
				return "", errors.Unwrap(err) // 不带绝对路径
			} else if !info.IsDir() {
				return "", errNotDir
			}
		}
		dir = filepath.Join(dir, name)
		if rel, err := filepath.Rel(top, dir); top != "" && (err != nil || !filepath.IsLocal(rel)) {
			return "", errOutside
		}
		link, err := os.Readlink(dir)
		if err != nil {
			continue
		}
		real, done := seen[dir]
		if !done {
			seen[dir] = ""
			if real, err = realPath(top, filepath.Dir(dir), link, seen); err != nil {
				return "", err
			}
			seen[dir] = real
		}
		if real == "" {
			return "", errLoop
		}
		dir = real
	}
	return dir, nil
}

type checker struct {
	Report
	root    *os.Root
	dir     string // 仓库的真实路径
	cfg     Config
	entries []fs.DirEntry       // 根目录下的各项
	docs    map[string]*doc     // 读过的文档；读不了的为 nil，已报告过
	walked  map[string][]string // 遍历过的目录
	noGit   bool                // 已提醒过 git 不可用
}

func (c *checker) fail(rule, name string, line int, format string, args ...any) {
	c.Errors = append(c.Errors, Finding{rule, name, line, fmt.Sprintf(format, args...)})
}

func (c *checker) warn(rule, name, format string, args ...any) {
	c.Warnings = append(c.Warnings, Finding{rule, name, 0, fmt.Sprintf(format, args...)})
}

// real 返回 name 在仓内的真实路径；越出仓库或经过绝对路径的软链时返回 errOutside，与仓外有没有那个文件无关。
// 不能只靠 os.Root：它最多跟 8 跳软链，超过后分不清是链太长、成环，还是通到仓外。
func (c *checker) real(name string) (string, error) {
	real, err := realPath(c.dir, c.dir, name, map[string]string{})
	if err != nil {
		return "", err
	}
	real, err = filepath.Rel(c.dir, real)
	return filepath.ToSlash(real), err
}

// stat 跟随软链取得 name 的元信息；不出仓库，通到仓外时返回 errOutside。
func (c *checker) stat(name string) (fs.FileInfo, error) {
	real, err := c.real(name)
	if err != nil {
		return nil, err
	}
	return c.root.Stat(real)
}

// isDir 判断 name 是否为目录，或指向目录的软链；软链通到仓外时也只看这一点元信息，不进入。
func (c *checker) isDir(name string) bool {
	info, err := c.stat(name)
	if err == errOutside {
		info, err = os.Stat(c.dir + "/" + name)
	}
	return err == nil && info.IsDir()
}

// isRealDir 判断 name 是否为目录，且路径上没有软链；指向目录的软链可以登记，但不进入。
func (c *checker) isRealDir(name string) bool {
	info, err := c.root.Lstat(name)
	return err == nil && info.IsDir() && (name == "." || c.isRealDir(path.Dir(name)))
}

// isFile 判断 name 是否为文件；通到仓外的软链也算，留给 doc 报告。
func (c *checker) isFile(name string) bool {
	info, err := c.stat(name)
	return err == nil && info.Mode().IsRegular() || err == errOutside
}

// skipDir 判断名为 name 的目录是否不受管。
func (c *checker) skipDir(name string) bool {
	return strings.HasPrefix(name, ".") || slices.Contains(c.cfg.ignoredDirs, name)
}

// dirs 返回 dir 下受管的子目录名，指向目录的软链也算；dir 本身是软链时不进入，列不出来时报告。
func (c *checker) dirs(dir string) (names []string) {
	if !c.isRealDir(dir) {
		return nil
	}
	entries, err := fs.ReadDir(c.root.FS(), dir)
	if err != nil {
		c.fail("unreadable", dir, 0, "无法列出目录，它的子目录没有检查: %v", err)
	}
	for _, e := range entries {
		if !c.skipDir(e.Name()) && c.isDir(dir+"/"+e.Name()) {
			names = append(names, e.Name())
		}
	}
	return names
}

// walk 返回 base 目录下受管文件的路径，已排序；base 不是目录时为空。不进入软链目录，base 本身也一样。
func (c *checker) walk(base string) []string {
	files, done := c.walked[base]
	if done || !c.isRealDir(base) {
		return files
	}
	var visit func(dir string)
	visit = func(dir string) {
		entries, err := fs.ReadDir(c.root.FS(), dir)
		if err != nil {
			c.fail("unreadable", dir, 0, "无法列出目录，里面的内容没有检查: %v", err)
		}
		for _, e := range entries {
			name := path.Join(dir, e.Name())
			switch link := e.Type()&fs.ModeSymlink != 0; {
			case e.IsDir():
				if !c.skipDir(e.Name()) {
					visit(name)
				}
			case link && c.isDir(name):
			case strings.HasPrefix(e.Name(), ".") && !slices.Contains([]string{".gitignore", ".gitattributes", ".editorconfig", configName}, e.Name()):
			default:
				files = append(files, name)
				if base == "docs" && link {
					if _, err := c.real(name); err == errOutside {
						c.doc(name) // 只为报告，不会读到仓外
					}
				}
			}
		}
	}
	visit(base)
	slices.Sort(files)
	c.walked[base] = files
	return files
}

// doc 是一篇 Markdown 文档。
type doc struct {
	path  string
	text  string
	lines []string
	clean []line // 去掉 HTML 注释后的各行
}

// doc 读取仓内文档；读不了或不是 UTF-8 时报告一次并返回 nil。
func (c *checker) doc(name string) *doc {
	if d, done := c.docs[name]; done {
		return d
	}
	c.docs[name] = nil
	var raw []byte
	real, err := c.real(name)
	if err == nil {
		raw, err = readFile(c.root.FS(), real)
	}
	switch {
	case err == errOutside:
		c.fail("unreadable", name, 0, "软链指向仓库外或用了绝对路径，不会读取；请改成仓内相对软链，或把文件放进仓库")
	case err != nil:
		c.fail("unreadable", name, 0, "无法读取，内容没有检查: %v", err)
	case !utf8.Valid(raw):
		c.fail("encoding", name, 0, "不是 UTF-8 编码，内容没有检查；请另存为 UTF-8")
	default:
		lines := splitLines(string(raw))
		c.docs[name] = &doc{path: name, text: string(raw), lines: lines, clean: stripComments(lines)}
	}
	return c.docs[name]
}

// readFile 只读普通文件，管道之类会让读取一直等下去。
func readFile(fsys fs.FS, name string) ([]byte, error) {
	info, err := fs.Stat(fsys, name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("它不是普通文件")
	}
	return fs.ReadFile(fsys, name)
}
