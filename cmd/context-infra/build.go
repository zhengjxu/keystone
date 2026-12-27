package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"context-infra/internal/model"
	"context-infra/internal/render"
)

// marker 是导出目录的标记文件：非空目录只有带着它才会被替换。
const marker = ".context-infra-site"

// refusal 是导出位置不合要求；其他错误是导出过程失败。
type refusal struct{ error }

func refuse(format string, args ...any) error { return refusal{fmt.Errorf(format, args...)} }

// 供测试在各阶段之间改动现场、模拟对换与删除失败。
var (
	stage    = func(string) {}
	exchange = renameSwap
	remove   = removeFile
)

var (
	errMoved   = refuse("它的上级目录在导出期间被换掉了")
	errChanged = refuse("它在导出期间被改动了")
)

func (c *command) build(args []string) int {
	repo := c.String("repo", ".", "目标仓库目录")
	out := c.String("out", "", "输出目录（必填）")
	if code, ok := c.parse(args); !ok {
		return code
	}
	if *out == "" {
		return c.fail(exitUsage, "build 必须指定 --out <目录>")
	}
	root, name, err := openRepo(*repo)
	if err != nil {
		return c.fail(exitFailure, "无法打开仓库目录: %v", err)
	}
	defer root.Close()
	site, err := model.Scan(root, name)
	if err != nil {
		return c.fail(exitFailure, "%v", err)
	}
	pages, err := render.Render(site, root, render.Options{})
	if err != nil {
		return c.fail(exitFailure, "%v", err)
	}
	stage("rendered")
	target, err := c.export(root, *repo, *out, pages)
	var refused refusal
	var stopped halted
	switch {
	case errors.As(err, &stopped):
		return c.fail(exitFailure, "导出到 %s 时停在中途: %v", *out, err)
	case errors.As(err, &refused):
		return c.fail(exitFailure, "拒绝导出到 %s: %v", *out, err)
	case errors.Is(err, context.Canceled): // 后面可能还附有没清理干净的说明
		return c.fail(exitFailure, "已取消，%s 保持原样%s", *out, strings.TrimPrefix(err.Error(), context.Canceled.Error()))
	case err != nil:
		return c.fail(exitFailure, "导出失败: %v", err)
	}
	fmt.Fprintf(c.stdout, "%s 的离线站已导出到 %s，双击其中的 index.html 即可打开\n", name, target)
	return exitOK
}

// release 是一次发布：在 dir 里让写好的 tmp 成为 name。
// 写入、替换与删除都相对目录句柄、只认单段名字；移动或删除之前先认出对象，认不出的留在原处并说明位置。
type release struct {
	source         fs.FileInfo // 实际扫描的仓库
	repo, out      string      // 用户给的写法
	target, parent string      // 目标及其上级目录的真实路径
	dir            *os.Root    // 上级目录
	name, tmp      string
	was            *claimed // 目标处原有的目录
	site           staged   // 写好的新站
}

// export 先在目标旁边写好整站，再原子对换，返回目标的真实路径。对换之前出错或取消，目标保持原样。
func (c *command) export(root *os.Root, repo, out string, pages map[string][]byte) (_ string, err error) {
	source, err := root.Stat(".")
	if err != nil {
		return "", err
	}
	target, existing, err := locateOut(source, out)
	if err == nil {
		err = checkRepo(source, repo, target, existing)
	}
	if err != nil {
		return "", err
	}
	if !canSwap {
		return "", unsupported(errors.ErrUnsupported)
	}
	r := &release{source: source, repo: repo, out: out, target: target, parent: filepath.Dir(target), name: filepath.Base(target), tmp: marker + "-" + rand.Text()}
	if existing == target {
		existing = r.parent
	}
	stage("located")

	base, err := os.OpenRoot(existing)
	if err != nil {
		return "", err
	}
	defer base.Close()
	if err := r.steady(base, existing); err != nil {
		return "", err
	}
	dir, made, err := r.makeDirs(base, existing)
	defer func() {
		if err != nil {
			if left := reclaim(made, r.source); left != nil {
				err = fmt.Errorf("%w；%v", err, left)
			}
		}
		for _, m := range made {
			m.outer.Close()
		}
	}()
	if err != nil {
		return "", err
	}
	defer dir.Close()
	r.dir = dir
	if r.was, err = claim(dir, r.name, source); err != nil {
		return "", err
	}
	if err = r.steady(dir, r.parent); err != nil {
		return "", err
	}

	r.site, err = writeSite(c.ctx, dir, r.tmp, source, pages)
	if err == nil {
		stage("written")
		err = r.publish(c.ctx)
	}
	if err != nil {
		var stopped halted
		if !errors.As(err, &stopped) {
			if left := r.discardNew(); left != nil {
				err = fmt.Errorf("%w；%v", err, left)
			}
		}
		return "", err
	}

	stage("cleaning")
	left := r.steady(dir, r.parent)
	if !r.site.at(dir, r.name, source) {
		return "", r.halt(errChanged) // 旧目录可能已是仅存的一份
	}
	if errors.Is(left, errMoved) {
		return "", r.halt(left)
	}
	if left == nil {
		left = r.discardOld()
	}
	if left != nil && r.was != nil {
		c.fail(exitOK, "新站点已生效，但原目录未能删净：%s（%v）", r.place(r.tmp), left)
	}
	return target, nil
}

// publish 让 tmp 成为 name。原先有目录时两者对换；换出来的若不再合格就换回去，若已不是原来那个目录就停下。
func (r *release) publish(ctx context.Context) error {
	stage("commit")
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := r.steady(r.dir, r.parent); err != nil {
		return err
	}
	if now, err := claim(r.dir, r.name, r.source); err != nil {
		return err
	} else if !r.was.same(now) {
		return errChanged
	}
	if !r.site.at(r.dir, r.tmp, r.source) {
		return refuse("写好的新站点在发布前被改动了")
	}
	move := func(from, to string) error {
		if r.was == nil {
			return renameNew(r.dir, from, to)
		}
		return exchange(r.dir, from, to)
	}
	if err := move(r.tmp, r.name); errors.Is(err, fs.ErrExist) {
		return errChanged
	} else if err != nil {
		return unsupported(err)
	}
	stage("swapped")
	err := r.steady(r.dir, r.parent)
	if old, e := claim(r.dir, r.tmp, r.source); err == nil && (e != nil || !r.was.same(old)) {
		err = errChanged
	}
	if !r.site.at(r.dir, r.name, r.source) {
		return r.halt(errChanged)
	}
	if err == nil {
		return nil
	}
	// 换回之前两头都要认得：旧目录里多了文件、少了标记都还是它，整个换掉了就不能再动
	if r.was != nil {
		if info, e := r.dir.Lstat(r.tmp); e != nil || !os.SameFile(info, r.was.info) {
			return r.halt(errChanged)
		}
	}
	if e := move(r.name, r.tmp); e != nil {
		return r.halt(fmt.Errorf("%w，又未能换回（%v）", err, e))
	}
	return err
}

// halted 表示停在了中途：两处都原样留着，不再移动或删除。
type halted struct{ error }

// halt 说明停下的原因，以及两处现在各是什么、在哪里。
func (r *release) halt(why error) error {
	var found []string
	for _, name := range []string{r.name, r.tmp} {
		info, err := r.dir.Lstat(name)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case os.SameFile(info, r.site.dir):
			name = "新站点：" + r.place(name)
		case r.was != nil && os.SameFile(info, r.was.info):
			name = "原有内容：" + r.place(name)
		default:
			name = "其他内容：" + r.place(name)
		}
		found = append(found, name)
	}
	return halted{fmt.Errorf("%v；没有删除任何内容。%s", why, strings.Join(found, "；"))}
}

// place 返回 dir 下 name 的路径；dir 已不在原处时，原路径下的是别的东西，不能照报。
func (r *release) place(name string) string {
	if sits(r.dir, r.parent) {
		return filepath.Join(r.parent, name)
	}
	return fmt.Sprintf("被挪走的原 %s 目录下的 %s", r.parent, name)
}

// steady 确认句柄 dir 仍在真实路径 at 处、用户给的 out 仍通向目标，否则为 errMoved；其他错误只关乎源仓库。
func (r *release) steady(dir *os.Root, at string) error {
	if !sits(dir, at) {
		return errMoved
	}
	again, existing, err := locateOut(r.source, r.out)
	if err != nil || again != r.target {
		return errMoved
	}
	return checkRepo(r.source, r.repo, again, existing)
}

func sits(dir *os.Root, at string) bool {
	held, err := dir.Stat(".")
	if err != nil {
		return false
	}
	now, err := os.Lstat(at)
	return err == nil && os.SameFile(now, held)
}

// discardNew 清掉没有发布成的新站。
func (r *release) discardNew() error {
	if _, err := r.dir.Lstat(r.tmp); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if !r.site.at(r.dir, r.tmp, r.source) {
		return fmt.Errorf("%s 无法确认是本次创建的临时目录，未做删除", r.place(r.tmp))
	}
	if err := discard(r.dir, r.tmp, r.site.dir, r.source); err != nil {
		return fmt.Errorf("临时目录未能删净：%s（%w）", r.place(r.tmp), err)
	}
	return nil
}

// discardOld 清掉换出来的旧目录。空目录只按空目录删，绝不连带后来放进去的文件。
func (r *release) discardOld() error {
	now, err := claim(r.dir, r.tmp, r.source)
	switch {
	case err != nil:
		return err
	case now == nil:
		return nil
	case !r.was.same(now):
		return errChanged
	case now.empty:
		return removeEmpty(r.dir, r.tmp, r.was.info, r.source)
	}
	return discard(r.dir, r.tmp, r.was.info, r.source)
}

func unsupported(err error) error {
	if errors.Is(err, errors.ErrUnsupported) {
		return fmt.Errorf("当前系统或磁盘不支持原子替换目录: %w", err)
	}
	return err
}

// locateOut 返回 out 的真实路径及其中已存在的最长一段，不合要求或在源仓库 source 里时拒绝。
func locateOut(source fs.FileInfo, out string) (target, existing string, err error) {
	target, existing, link, err := resolve(out)
	switch {
	case link:
		return "", "", refuse("它是符号链接")
	case err != nil:
		return "", "", refusal{err}
	case target == filepath.Dir(target):
		return "", "", refuse("它是文件系统的根目录")
	case within(existing, source):
		return "", "", refuse("它在源仓库里，源仓库只读")
	}
	return target, existing, nil
}

// checkRepo 确认 repo 仍是实际扫描的 source，且不在 target 里面。
func checkRepo(source fs.FileInfo, repo, target, existing string) error {
	home, _, _, _ := resolve(repo) // 出错时 home 为空，按不符处理
	if now, err := os.Stat(home); err != nil || !os.SameFile(now, source) {
		return refuse("--repo 在导出期间被挪走或改指了")
	}
	if existing == target {
		if info, err := os.Stat(target); err != nil || within(home, info) {
			return refuse("源仓库在它里面，会被一并清空")
		}
	}
	return nil
}

// resolve 按文件系统的规则逐段解析 path：先跟随软链，再处理它后面的 ..，不能像 filepath.Clean 那样先从文字上消掉。
// 返回真实路径、其中已存在的最长一段，以及最后一段是不是软链；尚不存在的部分原样接在后面。
func resolve(path string) (real, existing string, link bool, err error) {
	const sep = string(filepath.Separator)
	if !filepath.IsAbs(path) {
		wd, err := os.Getwd()
		if err != nil {
			return "", "", false, err
		}
		path = wd + sep + path
	}
	real = filepath.VolumeName(path) + sep
	parts := slices.DeleteFunc(strings.Split(filepath.FromSlash(path)[len(real)-1:], sep), func(p string) bool { return p == "" || p == "." })
	for i, part := range parts {
		if existing != "" {
			if part == ".." {
				return "", "", false, fmt.Errorf("%s 还不存在，后面不能接 ..", real)
			}
			real = filepath.Join(real, part)
			continue
		}
		next := real + sep + part
		info, err := os.Lstat(next)
		if errors.Is(err, fs.ErrNotExist) {
			existing, real = real, filepath.Join(real, part)
			continue
		}
		if err != nil {
			return "", "", false, err
		}
		link = i == len(parts)-1 && info.Mode()&fs.ModeSymlink != 0
		if real, err = filepath.EvalSymlinks(next); err != nil {
			return "", "", link, err
		}
	}
	if existing == "" {
		existing = real
	}
	return real, existing, link, nil
}

// within 判断真实路径 dir 是否就是 root 或在其之下。逐级比较文件身份而不是路径文字，大小写不敏感的磁盘上换个写法也绕不过去。
func within(dir string, root fs.FileInfo) bool {
	for {
		info, err := os.Stat(dir)
		if err != nil || os.SameFile(info, root) { // 无法确认时按最坏情况处理
			return true
		}
		if dir == filepath.Dir(dir) {
			return false
		}
		dir = filepath.Dir(dir)
	}
}

// madeDir 是本次新建的一级上级目录。
type madeDir struct {
	outer *os.Root // 放它的目录
	path  string
	info  fs.FileInfo
}

// makeDirs 从 base（真实路径 existing）起逐级新建到 parent，返回最里层的句柄与建过的目录；有一级抢先出现或认不下来则失败，不去用它。
func (r *release) makeDirs(base *os.Root, existing string) (dir *os.Root, made []madeDir, err error) {
	missing, err := filepath.Rel(existing, r.parent)
	if err != nil {
		return nil, nil, err
	}
	dir, err = base.OpenRoot(".")
	if err != nil || missing == "." {
		return dir, nil, err
	}
	for _, part := range strings.Split(missing, string(filepath.Separator)) {
		outer := dir
		existing = filepath.Join(existing, part)
		var info fs.FileInfo
		if err = outer.Mkdir(part, 0o755); err == nil {
			stage("made")
			if dir, info, err = openDir(outer, part, r.source); err == nil {
				if err = r.steady(dir, existing); err != nil {
					dir.Close()
				}
			}
			if err != nil {
				err = fmt.Errorf("上级目录 %s 刚建好就无法确认，未做删除，请核实: %w", existing, err)
			}
		}
		if err != nil {
			outer.Close()
			return nil, made, err
		}
		made = append(made, madeDir{outer, existing, info})
	}
	return dir, made, nil
}

// reclaim 从里到外收回 made，只删仍是本次所建的空目录。
func reclaim(made []madeDir, source fs.FileInfo) (left error) {
	for _, m := range slices.Backward(made) {
		if err := removeEmpty(m.outer, filepath.Base(m.path), m.info, source); err != nil && left == nil {
			left = fmt.Errorf("新建的上级目录没有收回：%s（%w）", m.path, err)
		}
	}
	return left
}

// openDir 打开 dir 下的目录并返回其身份，不跟随软链。读、写、删都由此进入，所以源仓库 source 挪到哪里都打不开。
func openDir(dir *os.Root, name string, source fs.FileInfo) (*os.Root, fs.FileInfo, error) {
	info, err := dir.Lstat(name)
	if err != nil {
		return nil, nil, err
	}
	changed := fmt.Errorf("%s 被换掉了", name)
	if !info.IsDir() {
		return nil, nil, changed
	}
	d, err := dir.OpenRoot(name)
	if err != nil {
		return nil, nil, err
	}
	held, err := d.Stat(".")
	if err != nil || !os.SameFile(held, info) {
		err = changed
	} else if os.SameFile(held, source) {
		err = fmt.Errorf("%s 是源仓库", name)
	}
	if err != nil {
		d.Close()
		return nil, nil, err
	}
	return d, info, nil
}

// claimed 是获准替换的目录：空目录，或带标记的目录。nil 表示该处原本没有东西。
type claimed struct {
	info  fs.FileInfo
	empty bool
}

func (c *claimed) same(other *claimed) bool {
	if c == nil || other == nil {
		return c == other
	}
	return c.empty == other.empty && os.SameFile(c.info, other.info)
}

func claim(dir *os.Root, name string, source fs.FileInfo) (*claimed, error) {
	info, err := dir.Lstat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, err
	case !info.IsDir(): // 软链也不算
		return nil, refuse("它不是目录")
	}
	d, info, err := openDir(dir, name, source)
	if err != nil {
		return nil, err
	}
	defer d.Close()
	entries, err := fs.ReadDir(d.FS(), ".")
	if err != nil || len(entries) == 0 {
		return &claimed{info, true}, err
	}
	if !marked(entries) {
		return nil, refuse("目录非空，且没有 %s 标记，可能不是本命令生成的", marker)
	}
	return &claimed{info, false}, nil
}

// marked 判断目录项里有没有标记文件。认的是名字本身：不区分大小写的磁盘上，换个大小写按路径也打得开。
func marked(entries []fs.DirEntry) bool {
	return slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == marker && e.Type().IsRegular() })
}

// staged 是写好的新站：目录与其中标记文件的身份。
type staged struct{ dir, mark fs.FileInfo }

// at 判断 dir 下的 name 是否就是它，且标记仍在。
func (s staged) at(dir *os.Root, name string, source fs.FileInfo) bool {
	d, info, err := openDir(dir, name, source)
	if err != nil {
		return false
	}
	defer d.Close()
	entries, err := fs.ReadDir(d.FS(), ".")
	if err != nil || !marked(entries) {
		return false
	}
	mark, err := d.Lstat(marker)
	return err == nil && os.SameFile(info, s.dir) && os.SameFile(mark, s.mark)
}

// writeSite 在 dir 下新建 name 并写入整站。标记最先写，中途失败也认得出是自己的；每个文件都须是新建的，重名即失败。
func writeSite(ctx context.Context, dir *os.Root, name string, source fs.FileInfo, pages map[string][]byte) (s staged, err error) {
	if err := dir.Mkdir(name, 0o755); err != nil {
		return s, err
	}
	stage("made")
	site, info, err := openDir(dir, name, source)
	if err != nil {
		return s, err
	}
	defer site.Close()
	s.dir = info
	made := map[string]bool{".": true}
	var mkdir func(string) error
	mkdir = func(p string) error {
		if made[p] {
			return nil
		}
		if err := mkdir(path.Dir(p)); err != nil {
			return err
		}
		made[p] = true
		return site.Mkdir(p, 0o755)
	}
	put := func(name string, body []byte) (info fs.FileInfo, err error) {
		if err = mkdir(path.Dir(name)); err == nil {
			var f *os.File
			if f, err = site.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644); err == nil {
				info, err = f.Stat()
				_, e := f.Write(body)
				err = errors.Join(err, e, f.Close())
			}
		}
		if errors.Is(err, fs.ErrExist) {
			err = fmt.Errorf("%s 与另一个文件重名，此磁盘不区分大小写或字符写法", name)
		}
		return info, err
	}
	if s.mark, err = put(marker, []byte("本目录由 context-infra build 生成，再次导出时会整个替换，请勿在此存放其他文件。\n")); err != nil {
		return s, err
	}
	for _, name := range slices.Sorted(maps.Keys(pages)) {
		if err := ctx.Err(); err != nil {
			return s, err
		}
		if _, err := put(name, pages[name]); err != nil {
			return s, err
		}
	}
	return s, nil
}

// discard 删除 dir 下仍是 want 的目录。先整棵看过一遍，确认源仓库 source 不在里面，才开始删。
func discard(dir *os.Root, name string, want, source fs.FileInfo) error {
	d, info, err := openDir(dir, name, source)
	if err != nil {
		return err
	}
	defer d.Close()
	if !os.SameFile(info, want) {
		return errors.New("它已不是原来的目录")
	}
	for _, empty := range []bool{false, true} {
		if err := sweep(d, source, empty); err != nil {
			return err
		}
	}
	return removeEmpty(dir, name, want, source)
}

// sweep 逐层走遍 d，empty 为真时把它清空。不跟随软链；碰到源仓库或看不清的地方立即停下。
func sweep(d *os.Root, source fs.FileInfo, empty bool) error {
	entries, err := fs.ReadDir(d.FS(), ".")
	if err != nil {
		return err
	}
	last := func(e fs.DirEntry) int { // 标记最后删，中途停下时残留仍认得出来历
		if e.Name() == marker {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(entries, func(a, b fs.DirEntry) int { return last(a) - last(b) })
	for _, e := range entries {
		if !e.IsDir() {
			if empty {
				err = remove(d, e.Name())
			}
		} else if sub, info, e2 := openDir(d, e.Name(), source); e2 != nil {
			err = e2
		} else {
			err = sweep(sub, source, empty)
			sub.Close()
			if err == nil && empty {
				err = removeEmpty(d, e.Name(), info, source)
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// removeEmpty 删除 dir 下仍是 want 的空目录。
func removeEmpty(dir *os.Root, name string, want, source fs.FileInfo) error {
	d, info, err := openDir(dir, name, source)
	if err != nil {
		return err
	}
	d.Close()
	if !os.SameFile(info, want) {
		return errors.New("它已不是原来的目录")
	}
	return removeDir(dir, name)
}
